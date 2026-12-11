<template>
  <div class="stack">
    <div class="toolbar">
      <el-input v-model="actor" :placeholder="tt('audit.filterActor')" prefix-icon="Search" clearable style="width: 190px" @input="debouncedReload" />
      <el-select v-model="action" :placeholder="tt('audit.filterAction')" clearable filterable allow-create style="width: 210px" @change="reload">
        <el-option value="container." label="container.*" />
        <el-option value="image." label="image.*" />
        <el-option value="user." label="user.*" />
        <el-option value="netdisk." label="netdisk.*" />
        <el-option value="settings." label="settings.*" />
        <el-option value="stack." label="stack.*" />
      </el-select>
      <div class="spacer"></div>
      <el-button @click="exportCsv">{{ tt("audit.exportCsv") }}</el-button>
    </div>

    <div class="card">
      <el-table :data="s.audit" size="small" :empty-text="tt('audit.noActivity')" row-class-name="row-tappable" @row-click="openDetail">
        <el-table-column :label="tt('audit.colTime')" :width="s.isMobile ? 120 : 185">
          <template #default="{ row }"><span class="secondary-line tabular">{{ fmtTime(row.createdAt) }}</span></template>
        </el-table-column>
        <el-table-column v-if="!s.isMobile" :label="tt('audit.colActor')" width="150">
          <template #default="{ row }"><span class="primary-line" :title="displayNameForUsername(row.actor)">{{ displayNameForUsername(row.actor) }}</span></template>
        </el-table-column>
        <el-table-column :label="tt('audit.colAction')" :width="s.isMobile ? 130 : 190">
          <template #default="{ row }">
            <el-tag size="small" :type="actionTagType(row.action)" :title="row.action">{{ row.action }}</el-tag>
          </template>
        </el-table-column>
        <el-table-column :label="tt('audit.colTarget')">
          <template #default="{ row }"><span class="secondary-line mono" :title="row.target">{{ row.target }}</span></template>
        </el-table-column>
      </el-table>
    </div>

    <el-dialog v-model="detail.visible" :title="tt('audit.title')" width="520px" append-to-body>
      <el-descriptions v-if="detail.row" :column="1" border size="small">
        <el-descriptions-item :label="tt('audit.colTime')">{{ fmtTime(detail.row.createdAt) }}</el-descriptions-item>
        <el-descriptions-item :label="tt('audit.colActor')">{{ displayNameForUsername(detail.row.actor) }} ({{ detail.row.actor }})</el-descriptions-item>
        <el-descriptions-item :label="tt('audit.colAction')">
          <el-tag size="small" :type="actionTagType(detail.row.action)">{{ detail.row.action }}</el-tag>
        </el-descriptions-item>
        <el-descriptions-item :label="tt('audit.colTarget')">
          <div style="display: flex; align-items: center; gap: 8px; justify-content: space-between">
            <span class="mono" style="word-break: break-all">{{ detail.row.target || "—" }}</span>
            <el-button v-if="detail.row.target" link size="small" icon="CopyDocument" @click="copyTarget(detail.row.target)" />
          </div>
        </el-descriptions-item>
      </el-descriptions>
    </el-dialog>
  </div>
</template>

<script>
import { ElMessage } from "element-plus";
import { api, copyText } from "@/api";
import { store, displayNameForUsername } from "@/store";
import { tt, errText } from "@/i18n";
import { csvCell } from "@/utils/format";

export default {
  name: "Audit",
  data() {
    return { s: store, actor: "", action: "", detail: { visible: false, row: null } };
  },
  beforeUnmount() {
    clearTimeout(this._reloadTimer);
    store.auditSearch = {};
  },
  methods: {
    tt,
    displayNameForUsername,
    actionTagType(action) {
      const a = String(action || "").toLowerCase();
      if (/(delete|remove|deactivate|clear|prune|revoke|unmount)/.test(a)) return "danger";
      if (/(create|approve|start|register|mount|pull|build|import|deploy)/.test(a)) return "success";
      if (/(update|edit|stop|restart|rotate|pause|down|reset)/.test(a)) return "warning";
      return "info";
    },
    openDetail(row) {
      this.detail = { visible: true, row };
    },
    async copyTarget(text) {
      try {
        await copyText(text);
        ElMessage.success(tt("common.copied"));
      } catch {
        ElMessage.error(tt("common.copyFailed"));
      }
    },
    debouncedReload() {
      clearTimeout(this._reloadTimer);
      this._reloadTimer = setTimeout(() => this.reload(), 300);
    },
    async reload() {
      const seq = (this._reloadSeq = (this._reloadSeq || 0) + 1);
      store.auditSearch = { actor: this.actor, action: this.action };
      const params = new URLSearchParams();
      if (this.actor) params.set("actor", this.actor);
      if (this.action) params.set("action", this.action);
      try {
        const audit = await api("/api/admin/audit?" + params.toString());
        if (seq !== this._reloadSeq) return;
        store.audit = audit;
      } catch (err) {
        if (seq !== this._reloadSeq) return;
        ElMessage.error(errText(err));
      }
    },
    exportCsv() {
      const rows = store.audit || [];
      const lines = ["time,actor,action,target"];
      for (const e of rows) {
        lines.push([e.createdAt, e.actor, e.action, e.target].map(csvCell).join(","));
      }
      const blob = new Blob([lines.join("\n")], { type: "text/csv" });
      const url = URL.createObjectURL(blob);
      const a = document.createElement("a");
      a.href = url;
      a.download = `mudp-audit-${new Date().toISOString().slice(0, 10)}.csv`;
      a.click();
      URL.revokeObjectURL(url);
    },
    fmtTime(iso) {
      if (!iso) return "—";
      const t = new Date(iso);
      return isNaN(t) ? iso : t.toLocaleString();
    },
  },
};
</script>
