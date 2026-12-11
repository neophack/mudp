<template>
  <div class="stack">
    <div v-if="loadFailed" class="card"><div class="error-box">✗ {{ loadFailed }}</div></div>

    <div class="card">
      <el-tabs v-model="activeTab" class="page-tabs">
        <el-tab-pane :label="`${tt('disks.disks')} (${(s.disks || []).length})`" name="disks">
          <div class="toolbar">
            <span class="hint" style="flex: 1">{{ tt("subtitle.disks") }}</span>
            <el-button @click="refreshDisks">{{ tt("action.refresh") }}</el-button>
          </div>
          <el-table :data="s.disks" size="small" :empty-text="tt('disks.noDiskData')">
            <el-table-column :label="tt('common.name')" width="140">
              <template #default="{ row }"><span class="primary-line" :title="row.name">{{ row.name || "-" }}</span></template>
            </el-table-column>
            <el-table-column :label="tt('users.colPath')" min-width="200">
              <template #default="{ row }"><span class="mono ellipsis" :title="row.path">{{ row.path }}</span></template>
            </el-table-column>
            <el-table-column :label="tt('disks.colTotal')" width="110">
              <template #default="{ row }"><span class="tabular">{{ fmtBytes(row.totalBytes) }}</span></template>
            </el-table-column>
            <el-table-column :label="tt('disks.colFree')" width="110">
              <template #default="{ row }"><span class="tabular">{{ fmtBytes(row.freeBytes) }}</span></template>
            </el-table-column>
            <el-table-column :label="tt('disks.colUsed')" min-width="160">
              <template #default="{ row }">
                <el-progress
                  :percentage="diskUsedPct(row.usedPct)"
                  :status="diskUsedPct(row.usedPct) >= 90 ? 'exception' : diskUsedPct(row.usedPct) >= 80 ? 'warning' : undefined"
                  :stroke-width="7"
                />
              </template>
            </el-table-column>
            <el-table-column :label="tt('common.actions')" width="110" fixed="right">
              <template #default="{ row }">
                <el-button link size="small" class="danger-text" @click="unmount(row)">{{ tt("disks.unmount") }}</el-button>
              </template>
            </el-table-column>
          </el-table>
        </el-tab-pane>

        <el-tab-pane :label="tt('disks.mountDisk') + ' & ' + tt('disks.backup')" name="tools">
          <div class="disks-duo">
            <div class="sub-panel">
              <div class="card-head"><h2>{{ tt("disks.mountDisk") }}</h2></div>
              <el-form label-position="top">
                <el-form-item :label="tt('disks.sourcePlaceholder')">
                  <el-input v-model="mountForm.source" :placeholder="tt('disks.sourcePlaceholder')" />
                </el-form-item>
                <el-form-item :label="tt('disks.targetPlaceholder')">
                  <el-input v-model="mountForm.target" :placeholder="tt('disks.targetPlaceholder')" />
                </el-form-item>
                <el-form-item :label="tt('disks.fsTypePlaceholder')">
                  <el-input v-model="mountForm.fsType" :placeholder="tt('disks.fsTypePlaceholder')" />
                </el-form-item>
                <div class="page-actions">
                  <el-button @click="saveMountConfig">{{ tt("disks.saveConfig") }}</el-button>
                  <el-button type="primary" @click="mountNow">{{ tt("disks.mountNow") }}</el-button>
                </div>
                <p class="hint" style="margin: 10px 0 0">{{ tt("disks.mountHint") }}</p>
              </el-form>
            </div>

            <div class="sub-panel">
              <div class="card-head"><h2>{{ tt("disks.backup") }}</h2></div>
              <el-form label-position="top">
                <el-form-item :label="tt('disks.backupDirPlaceholder')">
                  <el-input v-model="backupForm.targetDir" :placeholder="tt('disks.backupDirPlaceholder')" />
                </el-form-item>
                <el-button type="primary" @click="backupDb">{{ tt("disks.backupDb") }}</el-button>
                <p class="hint" style="margin: 10px 0 0">{{ tt("disks.backupHint") }}</p>
              </el-form>
            </div>
          </div>
        </el-tab-pane>

        <el-tab-pane :label="tt('disks.netdiskBackupSchedule')" name="schedule">
          <div class="sub-panel" style="max-width: 560px">
            <p class="hint" style="margin-top: 0">{{ tt("disks.scheduleHint") }}</p>
            <el-form label-position="top">
              <el-form-item>
                <el-checkbox v-model="schedule.enabled">{{ tt("disks.enabled") }}</el-checkbox>
              </el-form-item>
              <el-form-item :label="tt('disks.dailyAt')">
                <div class="bk-sched-time">
                  <el-input-number v-model="scheduleHourNum" :min="0" :max="23" controls-position="right" style="width: 110px" />
                  <span class="time-colon">:</span>
                  <el-input-number v-model="scheduleMinNum" :min="0" :max="59" controls-position="right" style="width: 110px" />
                </div>
              </el-form-item>
              <div class="page-actions">
                <el-button type="primary" @click="saveSchedule">{{ tt("disks.saveSchedule") }}</el-button>
                <el-button @click="runNow">{{ tt("disks.backupAllNow") }}</el-button>
              </div>
              <p class="hint" style="margin: 10px 0 0">{{ scheduleStatus }}</p>
            </el-form>
          </div>
        </el-tab-pane>
      </el-tabs>
    </div>
  </div>
</template>

<script>
import { ElMessage, ElMessageBox } from "element-plus";
import { api } from "@/api";
import { store } from "@/store";
import { tt, errText } from "@/i18n";

export default {
  name: "Disks",
  data() {
    return {
      s: store,
      activeTab: "disks",
      loadFailed: "",
      mountForm: { source: "", target: "", fsType: "" },
      backupForm: { targetDir: "" },
      schedule: { enabled: false, hour: "02", minute: "00", lastRunAt: "" },
    };
  },
  computed: {
    scheduleHourNum: {
      get() { return parseInt(this.schedule.hour, 10) || 0; },
      set(v) { this.schedule.hour = String(Math.max(0, Math.min(23, Number(v) || 0))).padStart(2, "0"); },
    },
    scheduleMinNum: {
      get() { return parseInt(this.schedule.minute, 10) || 0; },
      set(v) { this.schedule.minute = String(Math.max(0, Math.min(59, Number(v) || 0))).padStart(2, "0"); },
    },
    scheduleStatus() {
      const s = this.schedule;
      const pad = (n) => String(n).padStart(2, "0");
      const time = `${pad(s.hour)}:${pad(s.minute)}`;
      const parts = [];
      parts.push(s.enabled ? tt("disks.schedEnabled", { time }) : tt("disks.schedDisabled"));
      if (s.lastRunAt) {
        const d = new Date(s.lastRunAt);
        if (!Number.isNaN(d.getTime())) parts.push(tt("disks.lastRan", { when: d.toLocaleString() }));
      }
      return parts.join(" · ");
    },
  },
  watch: {
    "s.disks"(disks) {
      if (disks) this.loadFailed = "";
    },
  },
  async mounted() {
    if (!store.disks) {
      store.disks = await api("/api/admin/disks").catch((err) => {
        this.loadFailed = err.message;
        return null;
      });
    }
    try {
      this.schedule = this.paddedSchedule((await api("/api/backup/schedule")) || { enabled: false, hour: 2, minute: 0 });
    } catch {
      this.schedule = this.paddedSchedule({ enabled: false, hour: 2, minute: 0, lastRunAt: "" });
    }
    try {
      const cfg = await api("/api/admin/disks/config");
      this.mountForm = { source: cfg.source || "", target: cfg.target || "", fsType: cfg.fsType || "" };
      this.backupForm = { targetDir: cfg.backupTargetDir || "" };
    } catch { /* defaults */ }
  },
  methods: {
    tt,
    diskUsedPct(v) {
      const n = Number(v);
      if (!Number.isFinite(n)) return 0;
      return Math.round(Math.max(0, Math.min(100, n)) * 10) / 10;
    },
    fmtBytes(n) {
      if (!n) return "-";
      if (n < 1024 * 1024 * 1024) return `${(n / 1024 / 1024).toFixed(0)} MB`;
      return `${(n / 1024 / 1024 / 1024).toFixed(1)} GB`;
    },
    async refreshDisks() {
      store.disks = await api("/api/admin/disks").catch(() => []);
    },
    async saveMountConfig() {
      const payload = {
        source: this.mountForm.source || "",
        target: this.mountForm.target || "",
        fsType: this.mountForm.fsType || "",
        backupTargetDir: this.backupForm.targetDir || "",
      };
      try {
        await api("/api/admin/disks/config", { method: "POST", body: JSON.stringify(payload) });
        ElMessage.success(tt("disks.mountConfigSaved"));
      } catch (err) {
        ElMessage.error(errText(err));
      }
    },
    async mountNow() {
      try {
        await api("/api/admin/disks/mount", { method: "POST", body: JSON.stringify({ ...this.mountForm }) });
        ElMessage.success(tt("disks.mountDone"));
        await this.saveMountConfig().catch(() => {});
        await this.refreshDisks();
      } catch (err) {
        ElMessage.error(errText(err));
      }
    },
    async backupDb() {
      try {
        const out = await api("/api/admin/backup", { method: "POST", body: JSON.stringify({ targetDir: this.backupForm.targetDir || "" }) });
        ElMessage.success(tt("disks.backupCreated", { path: out.path }));
        await api("/api/admin/disks/config", {
          method: "POST",
          body: JSON.stringify({
            source: this.mountForm.source || "",
            target: this.mountForm.target || "",
            fsType: this.mountForm.fsType || "",
            backupTargetDir: this.backupForm.targetDir || "",
          }),
        }).catch(() => {});
      } catch (err) {
        ElMessage.error(errText(err));
      }
    },
    paddedSchedule(sched) {
      return { ...sched, hour: String(sched.hour ?? 2).padStart(2, "0"), minute: String(sched.minute ?? 0).padStart(2, "0") };
    },
    async saveSchedule() {
      const enabled = !!this.schedule.enabled;
      const hour = Math.max(0, Math.min(23, parseInt(this.schedule.hour, 10) || 0));
      const minute = Math.max(0, Math.min(59, parseInt(this.schedule.minute, 10) || 0));
      try {
        await api("/api/backup/schedule", { method: "POST", body: JSON.stringify({ hour, minute, enabled }) });
        this.schedule = this.paddedSchedule({ ...this.schedule, hour, minute, enabled });
        ElMessage.success(tt("disks.scheduleSaved"));
      } catch (err) {
        ElMessage.error(errText(err));
      }
    },
    async runNow() {
      try {
        const out = await api("/api/netdisk/backup/all", { method: "POST" });
        ElMessage.success(tt("disks.backupStarted", { n: out.started || 0 }));
      } catch (err) {
        ElMessage.error(errText(err));
      }
    },
    async unmount(d) {
      try {
        await ElMessageBox.confirm(tt("disks.unmountConfirm", { target: d.path }), tt("disks.unmount"), {
          confirmButtonText: tt("common.confirm"),
          cancelButtonText: tt("common.cancel"),
          type: "warning",
        });
      } catch { return; }
      try {
        await api("/api/admin/disks/unmount", { method: "POST", body: JSON.stringify({ target: d.path }) });
        ElMessage.success(tt("disks.unmountDone"));
        await this.refreshDisks();
      } catch (err) {
        ElMessage.error(errText(err));
      }
    },
  },
};
</script>

<style scoped>
.disks-duo { display: grid; grid-template-columns: repeat(2, minmax(0, 1fr)); gap: var(--gap); }
@media (max-width: 900px) { .disks-duo { grid-template-columns: 1fr; } }
.sub-panel { background: var(--surface-subtle); border: 1px solid var(--line); border-radius: var(--radius-ctrl); padding: 16px 18px; }
.bk-sched-time { display: flex; align-items: center; gap: 8px; }
.time-colon { font-weight: 700; font-size: 16px; color: var(--muted); }
</style>
