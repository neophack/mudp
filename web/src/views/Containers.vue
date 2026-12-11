<template>
  <div class="stack">
    <div class="toolbar">
      <el-input
        v-model="s.search"
        :placeholder="tt('action.searchContainers')"
        prefix-icon="Search"
        clearable
        style="width: 220px"
      />
      <el-select v-if="isAdmin() && ownerOptions.length > 1" v-model="ownerFilter" clearable :placeholder="tt('containers.colOwner')" style="width: 130px">
        <el-option v-for="o in ownerOptions" :key="o" :value="o" :label="displayNameForUsername(o) || o" />
      </el-select>
      <el-select v-model="gpuFilter" style="width: 120px">
        <el-option value="all" :label="tt('common.gpu') + ': ' + tt('containers.filterAll')" />
        <el-option value="yes" :label="tt('common.gpu') + ': ' + tt('common.yes')" />
        <el-option value="no" :label="tt('common.gpu') + ': ' + tt('common.no')" />
      </el-select>
      <div class="filter-pills">
        <button
          v-for="f in filters"
          :key="f.key"
          class="filter-pill"
          :class="{ active: s.containerFilter === f.key }"
          @click="s.containerFilter = f.key"
        >{{ f.label }} <span class="pill-count">{{ f.n }}</span></button>
      </div>
      <div class="spacer"></div>
      <el-button v-if="canMutate()" type="primary" @click="createVisible = true">
        <el-icon style="margin-right: 4px"><Plus /></el-icon>{{ tt("action.newContainer").replace(/^\+\s*/, "") }}
      </el-button>
    </div>

    <div v-if="selected.size > 0" class="batch-bar">
      <span class="batch-count">{{ tt("containers.selectedN", { n: selected.size }) }}</span>
      <div v-if="canMutate()" class="batch-actions">
        <el-button size="small" @click="runBatch('start')">{{ tt("containers.batchStart") }}</el-button>
        <el-button size="small" @click="runBatch('stop')">{{ tt("containers.batchStop") }}</el-button>
        <el-button size="small" @click="runBatch('restart')">{{ tt("containers.batchRestart") }}</el-button>
        <el-button size="small" @click="runBatch('unpause')">{{ tt("containers.batchUnpause") }}</el-button>
        <el-button size="small" type="danger" plain @click="runBatch('remove')">{{ tt("containers.batchRemove") }}</el-button>
      </div>
    </div>

    <div v-if="s.sectionErrors.containers" class="card">
      <div class="error-box">
        <span>✗ {{ tt("containers.loadFailed") }}</span>
        <el-button size="small" @click="retryLoad">{{ tt("common.retry") }}</el-button>
      </div>
    </div>

    <div class="card">
      <el-table
        ref="table"
        :data="filtered"
        size="small"
        row-key="id"
        :empty-text="tt('containers.noMatch')"
        :row-class-name="s.isMobile ? 'row-tappable' : ''"
        @selection-change="onSelectionChange"
        @row-click="onRowClick"
      >
        <el-table-column v-if="canMutate() && !s.isMobile" type="selection" width="38" :selectable="() => true" reserve-selection />
        <el-table-column :label="tt('containers.colContainer')" :min-width="s.isMobile ? 150 : 220">
          <template #default="{ row }">
            <div class="ctr-name-row">
              <button type="button" class="ctr-name-btn ellipsis" :title="row.name || row.fullName" @click.stop="open('inspect', row)">
                {{ row.name || row.fullName }}
              </button>
              <el-tag v-if="row.forwarded" size="small" type="info" :title="tt('containers.forwardBadgeTitle')">{{ tt("containers.forwardBadge") }}</el-tag>
            </div>
            <div class="secondary-line port-line" :title="portsTitle(row)">
              <template v-for="(l, i) in portLinks(row)" :key="i">
                <span v-if="i" class="sep">·</span>
                <a class="port-link" :href="l.url" target="_blank" rel="noopener" @click.stop>{{ l.text }}</a>
              </template>
              <span v-if="portText(row)">
                <span v-if="portLinks(row).length" class="sep">·</span>{{ portText(row) }}
              </span>
              <span v-else-if="!portLinks(row).length">—</span>
            </div>
          </template>
        </el-table-column>
        <el-table-column v-if="isAdmin() && !s.isMobile" :label="tt('containers.colOwner')" width="115">
          <template #default="{ row }">
            <span class="primary-line" :title="displayNameForUsername(row.owner)">{{ displayNameForUsername(row.owner) || "—" }}</span>
          </template>
        </el-table-column>
        <el-table-column :label="tt('containers.colStatus')" :width="s.isMobile ? 96 : 185">
          <template #default="{ row }">
            <el-tag size="small" :type="stateTag(row)" :title="row.status || stateLabel(row)">
              <span class="tag-dot"></span>{{ s.isMobile ? stateLabel(row) : (row.status || stateLabel(row)) }}
            </el-tag>
          </template>
        </el-table-column>
        <el-table-column v-if="!s.isMobile" :label="tt('containers.colImage')" min-width="150">
          <template #default="{ row }"><span class="secondary-line mono" :title="row.image || row.Image">{{ row.image || row.Image || "—" }}</span></template>
        </el-table-column>
        <el-table-column v-if="!s.isMobile" :label="tt('containers.colResources')" width="175">
          <template #default="{ row }">
            <div class="secondary-line tabular">{{ tt("containers.memDisk", { mem: num(row.memoryMb).toFixed(0), disk: num(row.diskMb).toFixed(0) }) }}</div>
            <div v-if="row.gpu && row.gpu !== 'none'" class="secondary-line">{{ tt("containers.gpuLine", { gpu: row.gpu }) }}</div>
          </template>
        </el-table-column>
        <el-table-column v-if="!s.isMobile" :label="tt('common.actions')" width="230" fixed="right" class-name="actions-col">
          <template #default="{ row }">
            <div class="ctr-actions">
              <el-button
                v-if="canMutate() && row.state !== 'running'"
                size="small"
                type="success"
                plain
                :disabled="pending(row, 'start')"
                @click.stop="action(row, 'start')"
              >{{ tt("containers.actStart") }}</el-button>
              <el-button
                v-else-if="canMutate()"
                size="small"
                type="warning"
                plain
                :disabled="pending(row, 'stop')"
                @click.stop="action(row, 'stop')"
              >{{ tt("containers.actStop") }}</el-button>

              <el-button
                v-if="row.state === 'running' && canMutate()"
                size="small"
                @click.stop="open('terminal', row)"
              >{{ tt("containers.actConsole") }}</el-button>
              <el-button
                v-else
                size="small"
                @click.stop="open('logs', row)"
              >{{ tt("containers.actLogs") }}</el-button>

              <el-dropdown trigger="click" @command="(cmd) => runDropdown(cmd, row)">
                <el-button size="small" class="more-btn" :title="tt('common.actions')" @click.stop>
                  <el-icon><MoreFilled /></el-icon>
                </el-button>
                <template #dropdown>
                  <el-dropdown-menu>
                    <el-dropdown-item v-for="item in overflowActions(row)" :key="item.key" :command="item.key" :disabled="item.disabled" :divided="item.danger">
                      <span :class="{ 'danger-text': item.danger }">{{ item.label }}</span>
                    </el-dropdown-item>
                  </el-dropdown-menu>
                </template>
              </el-dropdown>
            </div>
          </template>
        </el-table-column>
      </el-table>
    </div>

    <action-sheet
      v-model:visible="sheet.visible"
      :title="sheet.row?.name || sheet.row?.fullName || ''"
      :subtitle="sheetSubtitle"
      :items="sheetItems"
      :columns="4"
      @select="onSheetSelect"
    >
      <template #meta>
        <div class="sheet-meta">
          <div v-if="isAdmin() && sheet.row?.owner" class="sheet-meta-line">{{ tt("containers.colOwner") }}: {{ displayNameForUsername(sheet.row.owner) }}</div>
          <div v-if="sheet.row?.image || sheet.row?.Image" class="sheet-meta-line">{{ tt("containers.colImage") }}: <span class="mono">{{ sheet.row.image || sheet.row.Image }}</span></div>
          <div v-if="sheet.row" class="sheet-meta-line">{{ tt("containers.memDisk", { mem: num(sheet.row.memoryMb).toFixed(0), disk: num(sheet.row.diskMb).toFixed(0) }) }} · {{ tt("containers.gpuLine", { gpu: sheet.row.gpu || "none" }) }}</div>
        </div>
      </template>
    </action-sheet>

    <create-dialog v-model:visible="createVisible" />
    <logs-dialog v-model:visible="logs.visible" :id="logs.id" :title="logs.title" />
    <terminal-dialog v-model:visible="term.visible" :id="term.id" :title="term.title" />
    <stats-dialog v-model:visible="stats.visible" :id="stats.id" :title="stats.title" />
    <details-dialog v-model:visible="det.visible" :id="det.id" :title="det.title" @open-tool="openToolFromDetails" />
    <files-dialog v-model:visible="files.visible" :id="files.id" :title="files.title" />
  </div>
</template>

<script>
import { ElMessage, ElMessageBox } from "element-plus";
import { api } from "@/api";
import { store, refreshSection, isAdmin, canMutate, displayNameForUsername } from "@/store";
import { tt, errText } from "@/i18n";
import ActionSheet from "@/components/ActionSheet.vue";
import CreateDialog from "@/components/container/CreateDialog.vue";
import LogsDialog from "@/components/container/LogsDialog.vue";
import TerminalDialog from "@/components/container/TerminalDialog.vue";
import StatsDialog from "@/components/container/StatsDialog.vue";
import DetailsDialog from "@/components/container/DetailsDialog.vue";
import FilesDialog from "@/components/container/FilesDialog.vue";

function matchesAnyId(fullId, prefixes) {
  return prefixes.some((p) => fullId === p || (fullId && fullId.startsWith(p)));
}

export default {
  name: "Containers",
  components: { ActionSheet, CreateDialog, LogsDialog, TerminalDialog, StatsDialog, DetailsDialog, FilesDialog },
  data() {
    return {
      s: store,
      ownerFilter: "",
      gpuFilter: "all",
      selected: new Set(),
      createVisible: false,
      logs: { visible: false, id: "", title: "" },
      term: { visible: false, id: "", title: "" },
      stats: { visible: false, id: "", title: "" },
      det: { visible: false, id: "", title: "" },
      files: { visible: false, id: "", title: "" },
      sheet: { visible: false, row: null },
      pendingActions: new Set(),
    };
  },
  mounted() {
    if (this.$route.query.new === "1" && canMutate()) {
      this.createVisible = true;
      this.$router.replace({ name: "containers" });
    }
  },
  computed: {
    ownerOptions() {
      const set = new Set((store.containers || []).map((c) => c.owner).filter(Boolean));
      return [...set].sort();
    },
    byState() {
      const f = store.containerFilter || "all";
      const list = store.containers || [];
      if (f === "all") return list;
      return list.filter((c) => {
        const s = (c.state || "").toLowerCase();
        if (f === "running") return s === "running";
        if (f === "paused") return s === "paused";
        if (f === "stopped") return s !== "running" && s !== "paused";
        return true;
      });
    },
    sheetSubtitle() {
      const r = this.sheet.row;
      if (!r) return "";
      return r.status || this.stateLabel(r);
    },
    sheetItems() {
      return this.rowActions(this.sheet.row);
    },
    filtered() {
      let list = this.byState;
      if (this.ownerFilter) {
        list = list.filter((c) => c.owner === this.ownerFilter);
      }
      if (this.gpuFilter === "yes") {
        list = list.filter((c) => c.gpu && c.gpu !== "none");
      } else if (this.gpuFilter === "no") {
        list = list.filter((c) => !c.gpu || c.gpu === "none");
      }
      const q = (store.search || "").trim().toLowerCase();
      if (!q) return list;
      return list.filter(
        (c) =>
          (c.name || c.fullName || "").toLowerCase().includes(q) ||
          (c.image || "").toLowerCase().includes(q)
      );
    },
    filters() {
      const all = store.containers || [];
      const count = (pred) => all.filter(pred).length;
      return [
        { key: "all", label: tt("containers.filterAll"), n: all.length },
        { key: "running", label: tt("containers.filterRunning"), n: count((c) => c.state === "running") },
        { key: "stopped", label: tt("containers.filterStopped"), n: count((c) => c.state !== "running" && c.state !== "paused") },
        { key: "paused", label: tt("containers.filterPaused"), n: count((c) => c.state === "paused") },
      ];
    },
  },
  methods: {
    tt,
    isAdmin,
    canMutate,
    displayNameForUsername,
    async retryLoad() {
      delete store.sectionErrors.containers;
      await refreshSection("containers");
    },
    num(v) {
      return typeof v === "number" && isFinite(v) ? v : 0;
    },
    pending(row, act) {
      return this.pendingActions.has(row.id + ":" + act);
    },
    stateTag(c) {
      return c.state === "running" ? "success" : c.state === "paused" ? "warning" : "info";
    },
    stateLabel(c) {
      if (c.state === "running") return tt("containers.up");
      if (c.state === "paused") return tt("containers.paused");
      return tt("containers.stopped");
    },
    portLinks(c) {
      const fixUrl = (url) => url ? url.replace(/^(https?:\/\/)(127\.0\.0\.1|0\.0\.0\.0|::1|localhost)(:\d+)/, `$1${location.hostname}$3`) : url;
      return (c.portLinks || []).map((l) => ({ url: fixUrl(l.url), text: `${l.port}${l.tls ? " 🔒" : ""} ↗` }));
    },
    portText(c) {
      return (c.ports || []).join(", ");
    },
    portsTitle(c) {
      return [this.portLinks(c).map((l) => l.text).join(", "), this.portText(c)].filter(Boolean).join(" · ");
    },
    onSelectionChange(rows) {
      this.selected = new Set(rows.map((r) => r.id));
    },
    onRowClick(row) {
      if (!store.isMobile) return;
      this.sheet = { visible: true, row };
    },
    overflowActions(r) {
      const shownPrimary = new Set();
      if (r.state === "running" && canMutate()) shownPrimary.add("terminal");
      else shownPrimary.add("logs");
      if (canMutate()) {
        shownPrimary.add(r.state !== "running" ? "start" : "stop");
      }
      return this.rowActions(r).filter((a) => !shownPrimary.has(a.key));
    },
    rowActions(r) {
      if (!r) return [];
      const running = r.state === "running";
      const paused = r.state === "paused";
      const mutable = canMutate();
      const items = [
        { key: "logs", label: tt("containers.actLogs"), icon: "Document" },
      ];
      if (mutable) {
        items.push(
          { key: "start", label: tt("containers.actStart"), icon: "VideoPlay", tone: "ok", disabled: running || this.pending(r, "start") },
          { key: "stop", label: tt("containers.actStop"), icon: "SwitchButton", tone: "warn", disabled: (!running && !paused) || this.pending(r, "stop") },
          { key: "restart", label: tt("containers.actRestart"), icon: "Refresh", disabled: (!running && !paused) || this.pending(r, "restart") },
        );
        if (running) items.push({ key: "pause", label: tt("containers.actPause"), icon: "VideoPause", tone: "warn", disabled: this.pending(r, "pause") });
        if (paused) items.push({ key: "unpause", label: tt("containers.actUnpause"), icon: "VideoPlay", tone: "ok", disabled: this.pending(r, "unpause") });
      }
      items.push({ key: "files", label: tt("containers.actFiles"), icon: "FolderOpened" });
      if (running) {
        if (mutable) items.push({ key: "terminal", label: tt("containers.actConsole"), icon: "Monitor" });
        items.push({ key: "stats", label: tt("containers.actStats"), icon: "DataLine" });
      }
      items.push({ key: "inspect", label: tt("containers.actDetails"), icon: "InfoFilled" });
      if (mutable) {
        items.push({ key: "remove", label: tt("containers.actDelete"), icon: "Delete", danger: true, disabled: this.pending(r, "remove") });
      }
      return items;
    },
    runDropdown(cmd, row) {
      if (["start", "stop", "restart", "pause", "unpause", "remove"].includes(cmd)) {
        this.action(row, cmd);
      } else {
        this.open(cmd, row);
      }
    },
    runRowAction(item, row) {
      if (!row) return;
      this.runDropdown(item.key, row);
    },
    onSheetSelect(item) {
      const row = this.sheet.row;
      this.sheet.visible = false;
      this.runRowAction(item, row);
    },
    openToolFromDetails({ kind, id, title }) {
      if (kind === "logs") this.logs = { visible: true, id, title };
      else if (kind === "terminal") this.term = { visible: true, id, title };
      else if (kind === "stats") this.stats = { visible: true, id, title };
      else if (kind === "files") this.files = { visible: true, id, title };
    },
    open(kind, row) {
      const id = row.id;
      const title = row.name || row.fullName;
      if (kind === "logs") this.logs = { visible: true, id, title };
      else if (kind === "terminal") this.term = { visible: true, id, title };
      else if (kind === "stats") this.stats = { visible: true, id, title };
      else if (kind === "inspect") this.det = { visible: true, id, title };
      else if (kind === "files") this.files = { visible: true, id, title };
    },
    async action(row, action) {
      if (action === "remove") {
        try {
          await ElMessageBox.confirm(tt("containers.confirmDeleteOne", { name: row.name || row.fullName }), tt("common.actions"), {
            confirmButtonText: tt("common.confirm"),
            cancelButtonText: tt("common.cancel"),
            type: "warning",
          });
        } catch { return; }
      }
      const id = row.id;
      const key = id + ":" + action;
      this.pendingActions.add(key);
      try {
        await api("/api/containers/action", { method: "POST", body: JSON.stringify({ id, action }) });
        if (action === "remove") {
          store.containers = (store.containers || []).filter((c) => c.id !== id && !(c.id && c.id.startsWith(id)));
          this.$refs.table && this.$refs.table.clearSelection();
        }
        await refreshSection("containers", "dashboard");
        ElMessage.success(tt("containers.done"));
      } catch (err) {
        ElMessage.error(errText(err));
      } finally {
        this.pendingActions.delete(key);
      }
    },
    async runBatch(action) {
      const ids = [...this.selected];
      if (ids.length === 0) return;
      if (action === "remove") {
        try {
          await ElMessageBox.confirm(tt("containers.confirmRemoveN", { n: ids.length }), tt("common.actions"), {
            confirmButtonText: tt("common.confirm"),
            cancelButtonText: tt("common.cancel"),
            type: "warning",
          });
        } catch { return; }
      }
      try {
        const res = await api("/api/containers/batch", {
          method: "POST",
          body: JSON.stringify({ ids, action }),
        });
        if (action === "remove") {
          store.containers = (store.containers || []).filter((c) => !matchesAnyId(c.id, ids));
        }
        await refreshSection("containers", "dashboard");
        this.$refs.table && this.$refs.table.clearSelection();
        this.selected = new Set();
        const okN = (res.ok || []).length;
        const failN = (res.failed || []).length;
        if (failN === 0) ElMessage.success(tt("containers.batchResult", { ok: okN, action }));
        else ElMessage.warning(tt("containers.batchResultPartial", { ok: okN, fail: failN }));
      } catch (err) {
        ElMessage.error(errText(err));
      }
    },
  },
};
</script>

<style scoped>
.ctr-name-row { display: flex; align-items: center; gap: 6px; min-width: 0; }
.ctr-name-btn {
  background: none;
  border: none;
  padding: 0;
  font: inherit;
  font-weight: 600;
  color: var(--ink);
  cursor: pointer;
  text-align: left;
  min-width: 0;
}
.ctr-name-btn:hover { color: var(--brand); text-decoration: underline; }
.ctr-actions { display: flex; align-items: center; gap: 6px; }
.ctr-actions .el-button { margin-left: 0; }
.more-btn { padding: 0 7px; }
.port-link { color: var(--brand); text-decoration: none; }
.port-link:hover { text-decoration: underline; }
.sep { margin: 0 4px; color: var(--muted); }
.tag-dot { display: inline-block; width: 6px; height: 6px; border-radius: 50%; background: currentColor; margin-right: 4px; }
.sheet-meta { display: flex; flex-direction: column; gap: 3px; margin: 8px 0 12px; }
.sheet-meta-line { color: var(--muted); font-size: 12px; word-break: break-word; }
</style>
