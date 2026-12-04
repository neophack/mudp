<template>
  <div class="stack">
    <div v-if="data.warning" class="card">
      <div class="error-box">{{ tt("forwards.someNotRunning", { warn: data.warning }) }}</div>
    </div>

    <div class="card">
      <el-tabs v-model="activeTab" class="page-tabs">
        <el-tab-pane :label="`${tt('forwards.activeForwards')} (${rules.length})`" name="rules">
          <div class="toolbar">
            <span class="hint" style="flex: 1">{{ tt("forwards.hint") }}</span>
            <el-button type="primary" @click="openAdd">{{ tt("forwards.addForward") }}</el-button>
          </div>
          <el-table
            :data="rules"
            size="small"
            :empty-text="tt('forwards.noRules')"
            :row-class-name="s.isMobile ? 'row-tappable' : ''"
            @row-click="onRowClick"
          >
            <el-table-column :label="tt('forwards.colHostPort')" :width="s.isMobile ? 96 : 115">
              <template #default="{ row }"><span class="primary-line mono tabular">{{ row.hostPort }}/{{ row.proto }}</span></template>
            </el-table-column>
            <el-table-column v-if="!s.isMobile" :label="tt('common.user')" width="110">
              <template #default="{ row }"><span class="secondary-line" :title="row.owner">{{ row.owner || "—" }}</span></template>
            </el-table-column>
            <el-table-column :label="tt('containers.colContainer')" :min-width="s.isMobile ? 130 : 150">
              <template #default="{ row }">
                <div class="secondary-line" :title="row.name">{{ row.name || "—" }}</div>
                <div v-if="row.note && row.note !== row.name" class="secondary-line hint" :title="row.note">{{ row.note }}</div>
              </template>
            </el-table-column>
            <el-table-column v-if="!s.isMobile" :label="tt('forwards.colTarget')" width="155">
              <template #default="{ row }"><span class="secondary-line mono tabular" :title="`${row.targetIp || '?'}:${row.targetPort}`">{{ row.targetIp || "?" }}:{{ row.targetPort }}</span></template>
            </el-table-column>
            <el-table-column v-if="!s.isMobile" :label="tt('forwards.colSource')" width="160">
              <template #default="{ row }">
                <el-tag size="small" :type="row.source === 'manual' ? 'warning' : 'info'">{{ row.source === "manual" ? tt("forwards.manual") : tt("forwards.container") }}</el-tag>
                <el-tag v-if="row.requireLogin" size="small" type="success" style="margin-left: 4px" :title="tt('forwards.requireLoginHint')">{{ tt("forwards.requireLogin") }}</el-tag>
              </template>
            </el-table-column>
            <el-table-column v-if="!s.isMobile" :label="tt('forwards.colConnections')" width="120">
              <template #default="{ row }"><span class="secondary-line tabular">{{ tt("forwards.connNow", { now: row.active ?? 0, total: row.total ?? 0 }) }}</span></template>
            </el-table-column>
            <el-table-column v-if="!s.isMobile" :label="tt('common.actions')" width="110" fixed="right">
              <template #default="{ row }">
                <el-button v-if="row.source === 'manual' && row.manualId" link icon="Delete" class="danger-text" :title="tt('common.delete')" @click="remove(row)" />
                <span v-else class="hint">{{ tt("forwards.fromContainer") }}</span>
              </template>
            </el-table-column>
          </el-table>
        </el-tab-pane>

        <el-tab-pane :label="tt('forwards.forwardingNetworks')" name="networks">
          <div class="card-head">
            <h2>{{ tt("forwards.forwardingNetworks") }}</h2>
            <el-tag size="small" :type="networks.length ? 'success' : 'info'">
              {{ networks.length ? tt("forwards.nSelected", { n: networks.length }) : tt("forwards.none") }}
            </el-tag>
          </div>
          <p class="hint" style="margin-top: 0">{{ tt("forwards.netHint") }}</p>
          <el-checkbox-group v-if="attachableNetworks.length" v-model="selectedNetworks" class="check-grid">
            <el-checkbox v-for="n in attachableNetworks" :key="n.fullName || n.name" :value="n.fullName || n.name">
              {{ n.name }} <span class="hint">{{ n.subnet || n.driver || "" }}</span>
            </el-checkbox>
          </el-checkbox-group>
          <p v-else class="hint">{{ tt("forwards.noAttachable") }}</p>
          <el-form label-position="top" style="margin-top: 14px">
            <el-form-item :label="tt('forwards.otherNames')">
              <el-input v-model="networksRaw" type="textarea" :rows="3" class="mono" placeholder="e.g. openwrt-lan" />
            </el-form-item>
          </el-form>
          <el-button type="primary" :loading="savingNets" @click="saveNetworks">{{ tt("forwards.saveNetworks") }}</el-button>
        </el-tab-pane>

        <el-tab-pane :label="tt('forwardAuth.title')" name="auth">
          <div class="card-head">
            <h2>{{ tt("forwardAuth.title") }}</h2>
            <el-tag size="small" :type="auth.enabled ? 'success' : 'info'">{{ auth.enabled ? tt("forwardAuth.enabled") : tt("forwardAuth.disabled") }}</el-tag>
          </div>
          <p class="hint" style="margin-top: 0">{{ tt("forwardAuth.hint") }}</p>
          <el-form label-position="top" style="max-width: 520px">
            <el-form-item>
              <el-checkbox v-model="authForm.enabled">{{ tt("forwardAuth.enable") }}</el-checkbox>
            </el-form-item>
            <el-form-item :label="tt('forwardAuth.consoleUrl')">
              <el-input v-model="authForm.consoleUrl" :placeholder="tt('forwardAuth.consoleUrlPlaceholder')" />
              <p class="hint" style="margin: 4px 0 0">{{ tt("forwardAuth.consoleUrlHint") }}</p>
            </el-form-item>
            <el-button type="primary" :loading="savingAuth" @click="saveAuth">{{ tt("common.save") }}</el-button>
          </el-form>
        </el-tab-pane>
      </el-tabs>

      <action-sheet
        v-model:visible="sheet.visible"
        :title="sheet.row ? sheet.row.hostPort + '/' + sheet.row.proto : ''"
        :subtitle="sheetSubtitle"
        :items="[{ key: 'delete', label: tt('common.delete'), icon: 'Delete', danger: true, disabled: !(sheet.row?.source === 'manual' && sheet.row?.manualId) }]"
        :columns="4"
        @select="onSheetSelect"
      />
    </div>

    <el-dialog v-model="add.visible" :title="tt('forwards.addTitle')" width="500px" append-to-body>
      <p class="hint" style="margin-top: 0">{{ tt("forwards.addHint") }}</p>
      <el-form label-position="top">
        <div class="row2">
          <el-form-item :label="tt('forwards.colHostPort')" required style="flex: 1">
            <el-input v-model="add.form.hostPort" type="number" :placeholder="tt('forwards.hostPortPlaceholder')" />
          </el-form-item>
          <el-form-item label="Protocol" style="width: 120px">
            <el-select v-model="add.form.proto">
              <el-option value="tcp" label="TCP" />
              <el-option value="udp" label="UDP" />
            </el-select>
          </el-form-item>
        </div>
        <el-form-item :label="tt('forwards.targetContainer')">
          <el-select v-model="add.form.containerId" style="width: 100%">
            <el-option value="" :label="tt('forwards.fixedInstead')" />
            <el-option v-for="tg in targets" :key="tg.id" :value="tg.id" :label="targetLabel(tg)" />
          </el-select>
        </el-form-item>
        <div class="row2">
          <el-form-item :label="tt('forwards.colTarget')" style="flex: 1">
            <el-input v-model="add.form.targetIp" :placeholder="tt('forwards.targetIpPlaceholder')" />
          </el-form-item>
          <el-form-item :label="tt('forwards.targetPortPlaceholder')" style="flex: 1">
            <el-input v-model="add.form.targetPort" type="number" :placeholder="tt('forwards.targetPortPlaceholder')" />
          </el-form-item>
        </div>
        <el-form-item :label="tt('forwards.notePlaceholder')">
          <el-input v-model="add.form.note" :placeholder="tt('forwards.notePlaceholder')" />
        </el-form-item>
        <el-checkbox v-model="add.form.requireLogin" :disabled="add.form.proto === 'udp'">
          {{ tt("forwards.requireLogin") }} <span class="hint">{{ tt("forwards.requireLoginHint") }}</span>
        </el-checkbox>
      </el-form>
      <template #footer>
        <el-button @click="add.visible = false">{{ tt("common.cancel") }}</el-button>
        <el-button type="primary" @click="submitAdd">{{ tt("forwards.addBtn") }}</el-button>
      </template>
    </el-dialog>
  </div>
</template>

<script>
import { ElMessage, ElMessageBox } from "element-plus";
import { api } from "@/api";
import { store } from "@/store";
import { tt, errText } from "@/i18n";
import ActionSheet from "@/components/ActionSheet.vue";

export default {
  name: "Forwards",
  components: { ActionSheet },
  data() {
    return {
      s: store,
      activeTab: "rules",
      loaded: false,
      error: "",
      auth: { enabled: false, consoleUrl: "" },
      authForm: { enabled: false, consoleUrl: "" },
      selectedNetworks: [],
      networksRaw: "",
      savingNets: false,
      savingAuth: false,
      sheet: { visible: false, row: null },
      add: {
        visible: false,
        form: { hostPort: "", proto: "tcp", containerId: "", targetIp: "", targetPort: "", note: "", requireLogin: false },
      },
    };
  },
  computed: {
    data() { return store.forwards || { rules: [], networks: [], targets: [] }; },
    rules() { return this.data.rules || []; },
    sheetSubtitle() {
      const r = this.sheet.row;
      if (!r) return "";
      return `${r.name || "—"} → ${r.targetIp || "?"}:${r.targetPort}`;
    },
    networks() { return this.data.networks || []; },
    targets() { return (this.data.targets || []).slice().sort((a, b) => (a.name || "").localeCompare(b.name || "")); },
    attachableNetworks() { return (store.networks || []).filter((n) => n.attachable); },
  },
  async mounted() {
    await this.reload();
    try {
      this.auth = await api("/api/admin/forward/auth");
    } catch {
      this.auth = { enabled: false, consoleUrl: "" };
    }
    this.authForm = { ...this.auth };
    this.syncNetworkForm();
  },
  methods: {
    tt,
    onRowClick(row) {
      if (!store.isMobile) return;
      this.sheet = { visible: true, row };
    },
    onSheetSelect(item) {
      const row = this.sheet.row;
      this.sheet.visible = false;
      if (!row || item.key !== "delete") return;
      if (row.source === "manual" && row.manualId) this.remove(row);
      else ElMessage.info(tt("forwards.fromContainer"));
    },
    async reload() {
      try {
        store.forwards = await api("/api/admin/forwards");
        this.loaded = true;
      } catch (err) {
        this.error = err.message;
        store.forwards = store.forwards || { rules: [], networks: [], targets: [] };
      }
      return store.forwards;
    },
    syncNetworkForm() {
      const selected = store.forwards?.networks || [];
      this.selectedNetworks = this.attachableNetworks
        .filter((n) => selected.some((sel) => sel === n.fullName || sel === n.name))
        .map((n) => n.fullName || n.name);
      const known = (store.networks || []).flatMap((n) => [n.fullName, n.name]);
      this.networksRaw = selected.filter((sel) => !known.includes(sel)).join("\n");
    },
    targetLabel(tg) {
      const where = tg.ip ? tg.ip : `${tg.state || "stopped"}, no address yet`;
      const ports = (tg.ports || []).length ? ` — ${tg.ports.join(", ")}` : "";
      return `${tg.name} (${tg.owner || "—"}, ${where})${ports}`;
    },
    openAdd() {
      this.add = {
        visible: true,
        form: { hostPort: "", proto: "tcp", containerId: "", targetIp: "", targetPort: "", note: "", requireLogin: false },
      };
    },
    async submitAdd() {
      const f = this.add.form;
      const payload = {
        hostPort: Number(f.hostPort) || 0,
        proto: f.proto || "tcp",
        containerId: f.containerId || "",
        targetIp: (f.targetIp || "").trim(),
        targetPort: Number(f.targetPort) || 0,
        note: (f.note || "").trim(),
        requireLogin: f.proto === "udp" ? false : !!f.requireLogin,
      };
      try {
        const res = await api("/api/admin/forwards", { method: "POST", body: JSON.stringify(payload) });
        await this.reload();
        this.add.visible = false;
        if (res.warning) ElMessage.warning(tt("forwards.addedWithWarn", { warn: res.warning }));
        else ElMessage.success(tt("forwards.forwardAdded"));
      } catch (err) {
        ElMessage.error(errText(err));
      }
    },
    async remove(rule) {
      const label = `${rule.hostPort}/${rule.proto}`;
      try {
        await ElMessageBox.confirm(tt("forwards.deleteConfirm", { label }), tt("common.delete"), {
          confirmButtonText: tt("common.confirm"),
          cancelButtonText: tt("common.cancel"),
          type: "warning",
        });
      } catch { return; }
      try {
        await api("/api/admin/forwards/delete", { method: "POST", body: JSON.stringify({ id: rule.manualId }) });
        await this.reload();
        ElMessage.success(tt("forwards.forwardDeleted"));
      } catch (err) {
        ElMessage.error(errText(err));
      }
    },
    async saveNetworks() {
      this.savingNets = true;
      try {
        const res = await api("/api/admin/network/forward", {
          method: "POST",
          body: JSON.stringify({ networks: this.selectedNetworks, networksRaw: this.networksRaw }),
        });
        await this.reload();
        this.syncNetworkForm();
        if (res.warning) ElMessage.warning(tt("forwards.savedWithWarn", { warn: res.warning }));
        else ElMessage.success(tt("forwards.networksSaved"));
      } catch (err) {
        ElMessage.error(errText(err));
      } finally {
        this.savingNets = false;
      }
    },
    async saveAuth() {
      this.savingAuth = true;
      try {
        await api("/api/admin/forward/auth", {
          method: "POST",
          body: JSON.stringify({ enabled: !!this.authForm.enabled, consoleUrl: (this.authForm.consoleUrl || "").trim() }),
        });
        this.auth = { enabled: !!this.authForm.enabled, consoleUrl: (this.authForm.consoleUrl || "").trim() };
        ElMessage.success(tt("forwardAuth.saved"));
      } catch (err) {
        ElMessage.error(errText(err));
      } finally {
        this.savingAuth = false;
      }
    },
  },
};
</script>

<style scoped>
.card-head h2 { flex: 1; }
.row2 { display: flex; gap: 10px; }
.check-grid { display: grid; grid-template-columns: repeat(auto-fill, minmax(220px, 1fr)); gap: 8px; margin-bottom: 10px; }
</style>
