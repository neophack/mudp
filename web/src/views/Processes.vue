<template>
  <div class="stack">
    <div class="tile-row">
      <stat-card icon="processes" tint="blue" :label="tt('processes.title')" :value="processes.length" />
      <stat-card icon="bell" tint="green" :label="tt('processes.watchedTitle')" :value="watches.length" clickable @click="activeTab = 'watched'" />
      <stat-card
        icon="activity"
        :tint="feishuEnabled ? 'indigo' : 'muted'"
        :label="tt('processes.historyTitle')"
        :value="feishuEnabled ? history.length : tt('processes.historyUnavailableTag')"
        clickable
        @click="activeTab = 'history'"
      />
    </div>

    <div class="card">
      <el-tabs v-model="activeTab" class="page-tabs">
        <el-tab-pane :label="`${tt('processes.title')} (${processes.length})`" name="all">
          <div v-if="failed" class="error-box" style="margin-bottom: 12px">
            <span>✗ {{ tt("processes.loadFailed") }}</span>
            <el-button size="small" @click="refresh">{{ tt("common.retry") }}</el-button>
          </div>
          <div class="toolbar">
            <el-input
              v-model="filter"
              clearable
              style="width: 320px"
              :placeholder="tt('processes.filterPlaceholder')"
              prefix-icon="Search"
            />
            <span class="hint">{{ tt("processes.sub") }}</span>
          </div>
          <el-table
            :data="filteredProcesses"
            size="small"
            :empty-text="filter ? tt('processes.noMatch') : tt('processes.noProcesses')"
            :default-sort="{ prop: 'cpu', order: 'descending' }"
          >
            <el-table-column v-if="admin && !s.isMobile" :label="tt('common.user')" width="120">
              <template #default="{ row }"><span class="ellipsis" :title="displayNameForUsername(row.user || '')">{{ displayNameForUsername(row.user || "") }}</span></template>
            </el-table-column>
            <el-table-column prop="name" :label="tt('processes.colName')" min-width="140" sortable :sort-method="byName">
              <template #default="{ row }">
                <div class="primary-line" :title="row.command">{{ procName(row.command) || tt("processes.unknownName") }}</div>
                <div v-if="row.container" class="secondary-line" :title="row.container">{{ row.container }}</div>
              </template>
            </el-table-column>
            <el-table-column :label="tt('processes.colPid')" width="80" sortable :sort-method="(a, b) => Number(a.pid) - Number(b.pid)">
              <template #default="{ row }"><span class="mono tabular">{{ row.pid }}</span></template>
            </el-table-column>
            <el-table-column prop="cpu" :label="tt('processes.colCpu')" width="100" sortable :sort-method="(a, b) => a.cpuPct - b.cpuPct">
              <template #default="{ row }"><span class="tabular">{{ (row.cpuPct || 0).toFixed(1) }}%</span></template>
            </el-table-column>
            <el-table-column prop="mem" :label="tt('processes.colMem')" width="115" sortable :sort-method="(a, b) => a.memMb - b.memMb">
              <template #default="{ row }"><span class="tabular">{{ fmtMem(row.memMb) }}</span></template>
            </el-table-column>
            <el-table-column v-if="!s.isMobile" :label="tt('processes.colCommand')" min-width="240">
              <template #default="{ row }"><span class="secondary-line mono cmd-line" :title="row.command">{{ row.command || "" }}</span></template>
            </el-table-column>
            <el-table-column :label="tt('common.actions')" width="110" :fixed="s.isMobile ? false : 'right'">
              <template #default="{ row }">
                <el-tag v-if="isWatched(row)" size="small" type="success">
                  <span class="tag-dot"></span>{{ tt("processes.watching") }}
                </el-tag>
                <el-button v-else link size="small" @click="watch(row)">{{ tt("processes.watch") }}</el-button>
              </template>
            </el-table-column>
          </el-table>
        </el-tab-pane>

        <el-tab-pane :label="`${tt('processes.watchedTitle')} (${watches.length})`" name="watched">
          <p class="hint" style="margin-top: 0">{{ tt("processes.watchedSub") }}</p>
          <el-table :data="watches" size="small" :empty-text="tt('processes.noWatches')">
            <el-table-column :label="tt('processes.colName')" min-width="150">
              <template #default="{ row }">
                <div class="primary-line" :title="row.command">{{ procName(row.command) || tt("processes.unknownName") }}</div>
                <div class="secondary-line mono cmd-line" :title="row.command">{{ row.command || "" }}</div>
              </template>
            </el-table-column>
            <el-table-column :label="tt('processes.colContainer')" min-width="120">
              <template #default="{ row }">
                <div class="ellipsis" :title="row.containerName">{{ row.containerName || row.containerId.slice(0, 12) }}</div>
                <div class="secondary-line mono">{{ tt("processes.colPid") }} {{ row.pid }}</div>
              </template>
            </el-table-column>
            <el-table-column v-if="!s.isMobile" :label="tt('processes.colSince')" width="170">
              <template #default="{ row }"><span class="mono">{{ row.createdAt || "" }}</span></template>
            </el-table-column>
            <el-table-column :label="tt('common.actions')" width="100">
              <template #default="{ row }">
                <el-button link size="small" class="danger-text" @click="unwatch(row)">{{ tt("processes.unwatch") }}</el-button>
              </template>
            </el-table-column>
          </el-table>
        </el-tab-pane>

        <el-tab-pane :label="tt('processes.historyTitle')" name="history">
          <div class="toolbar">
            <span v-if="feishuEnabled" class="hint">{{ tt("processes.historySub") }}</span>
            <div class="spacer"></div>
            <el-button v-if="feishuEnabled && history.length" size="small" type="danger" plain @click="clearHistory">{{ tt("processes.clearHistory") }}</el-button>
          </div>
          <el-alert v-if="!feishuEnabled" type="info" :closable="false" show-icon :title="tt('processes.historyUnavailable')" />
          <el-table v-else :data="history" size="small" :empty-text="tt('processes.noHistory')">
            <el-table-column :label="tt('processes.colTime')" :width="s.isMobile ? 120 : 170">
              <template #default="{ row }"><span class="mono">{{ fmtTime(row.createdAt) }}</span></template>
            </el-table-column>
            <el-table-column v-if="!s.isMobile" :label="tt('processes.colType')" width="120">
              <template #default="{ row }">{{ kindLabel(row.kind) }}</template>
            </el-table-column>
            <el-table-column :label="tt('processes.colContent')" min-width="200">
              <template #default="{ row }">
                <div class="cmd-line" :title="row.message">{{ row.message }}</div>
                <div v-if="s.isMobile" class="secondary-line">{{ kindLabel(row.kind) }}</div>
                <div v-if="row.status === 'failed' && row.error" class="error-line" :title="row.error">{{ row.error }}</div>
              </template>
            </el-table-column>
            <el-table-column :label="tt('processes.colStatus')" width="100">
              <template #default="{ row }">
                <el-tag v-if="row.status === 'sent'" size="small" type="success">{{ tt("processes.statusSent") }}</el-tag>
                <el-tag v-else size="small" type="danger">{{ tt("processes.statusFailed") }}</el-tag>
              </template>
            </el-table-column>
          </el-table>
        </el-tab-pane>
      </el-tabs>
    </div>
  </div>
</template>

<script>
import { ElMessage, ElMessageBox } from "element-plus";
import { api } from "@/api";
import { store, isAdmin, displayNameForUsername } from "@/store";
import { tt, errText } from "@/i18n";
import { fmtMB } from "@/utils/format";
import StatCard from "@/components/ui/StatCard.vue";

const POLL_MS = 5000;

export default {
  name: "Processes",
  components: { StatCard },
  data() {
    return { s: store, activeTab: "all", processes: [], watches: [], history: [], filter: "", feishuEnabled: false, failed: false };
  },
  computed: {
    admin() { return isAdmin(); },
    filteredProcesses() {
      const q = this.filter.trim().toLowerCase();
      if (!q) return this.processes;
      return this.processes.filter((p) =>
        `${p.command || ""} ${p.container || ""} ${p.pid || ""} ${this.procName(p.command)}`
          .toLowerCase()
          .includes(q)
      );
    },
  },
  mounted() {
    api("/api/feishu/config")
      .then((cfg) => { this.feishuEnabled = !!cfg.enabled; })
      .catch(() => { this.feishuEnabled = false; });
    this.refresh();
    this.timer = setInterval(this.refresh, POLL_MS);
  },
  beforeUnmount() {
    clearInterval(this.timer);
  },
  methods: {
    tt,
    displayNameForUsername,
    async refresh() {
      if (document.hidden || this._refreshing) return;
      this._refreshing = true;
      try {
        const data = await api("/api/processes").catch(() => null);
        if (!data) {
          this.failed = true;
          return;
        }
        this.failed = false;
        this.processes = data.processes || [];
        this.watches = data.watches || [];
        if (this.feishuEnabled) {
          this.history = await api("/api/me/feishu_messages").catch(() => this.history);
        }
      } finally {
        this._refreshing = false;
      }
    },
    procName(cmd) {
      if (!cmd) return "";
      const first = cmd.trim().split(/\s+/)[0];
      const base = first.split("/").pop();
      return base || first;
    },
    byName(a, b) {
      return this.procName(a.command).localeCompare(this.procName(b.command));
    },
    kindLabel(kind) {
      return kind === "admin_test" ? tt("processes.kindAdminTest") : tt("processes.kindProcessWatch");
    },
    async clearHistory() {
      try {
        await ElMessageBox.confirm(tt("processes.clearHistoryConfirm"), tt("processes.historyTitle"), {
          type: "warning",
          confirmButtonText: tt("processes.clearHistory"),
          cancelButtonText: tt("common.cancel"),
        });
      } catch { return; }
      try {
        await api("/api/me/feishu_messages/clear", { method: "POST" });
        this.history = [];
        ElMessage.success(tt("processes.historyCleared"));
      } catch (err) {
        ElMessage.error(errText(err));
      }
    },
    fmtTime(iso) {
      const d = new Date(iso);
      return isNaN(d) ? iso || "" : d.toLocaleString();
    },
    isWatched(p) {
      return this.watches.some((w) => `${w.containerId}:${w.pid}` === `${p.containerId}:${p.pid}`);
    },
    async watch(p) {
      try {
        await api("/api/containers/processes/watch", {
          method: "POST",
          body: JSON.stringify({ containerId: p.containerId, pid: String(p.pid) }),
        });
        ElMessage.success(tt("processes.watched"));
        this.refresh();
      } catch (err) {
        ElMessage.error(errText(err));
      }
    },
    async unwatch(w) {
      try {
        await api("/api/containers/processes/unwatch", {
          method: "POST",
          body: JSON.stringify({ id: Number(w.id) }),
        });
        ElMessage.success(tt("processes.unwatched"));
        this.refresh();
      } catch (err) {
        ElMessage.error(errText(err));
      }
    },
    fmtMem: fmtMB,
  },
};
</script>

<style scoped>
.error-line { color: var(--danger-text); font-size: 12px; margin-top: 2px; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.cmd-line { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.tag-dot { display: inline-block; width: 6px; height: 6px; border-radius: 50%; background: currentColor; margin-right: 4px; }
</style>
