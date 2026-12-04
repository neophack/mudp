<template>
  <div class="stack">
    <div v-if="loadFailed" class="card"><div class="error-box">✗ {{ tt("errors.loadFailed") }} {{ loadFailed }}</div></div>

    <div class="tile-row">
      <stat-card icon="errors" tint="warn" :label="tt('errors.statIssues')" :value="stats.events ?? 0" />
      <stat-card icon="flame" tint="danger" :label="tt('errors.statPanics')" :value="stats.panics ?? 0" />
      <stat-card icon="repeat" tint="indigo" :label="tt('errors.statOccurrences')" :value="stats.occurrences ?? 0" />
    </div>

    <div class="card">
      <div class="card-head">
        <h2>{{ tt("errors.title") }}</h2>
        <div class="head-actions">
          <el-input v-model="searchQuery" size="small" :placeholder="tt('common.search')" prefix-icon="Search" clearable style="width: 180px" />
          <div class="filter-pills">
            <button
              v-for="f in kindFilters"
              :key="f.key"
              type="button"
              class="filter-pill"
              :class="{ active: kindFilter === f.key }"
              @click="kindFilter = f.key"
            >{{ f.label }} <span class="pill-count">{{ f.n }}</span></button>
          </div>
          <el-button size="small">
            <a href="/api/admin/errors/export" download style="color: inherit; text-decoration: none">{{ tt("errors.export") }}</a>
          </el-button>
          <el-button size="small" type="danger" plain @click="clearAll">{{ tt("errors.clearAll") }}</el-button>
        </div>
      </div>
      <el-table :data="filteredEvents" size="small" :empty-text="tt('errors.noErrors')">
        <el-table-column :label="tt('errors.colKind')" :width="s.isMobile ? 80 : 100">
          <template #default="{ row }">
            <el-tag size="small" :type="row.kind === 'panic' ? 'danger' : 'warning'">{{ row.kind }}</el-tag>
          </template>
        </el-table-column>
        <el-table-column v-if="!s.isMobile" :label="tt('errors.colWhere')" min-width="170">
          <template #default="{ row }"><span class="mono ellipsis" :title="`${row.method || ''} ${row.path || ''}`.trim()">{{ `${row.method || ""} ${row.path || ""}`.trim() || "—" }}</span></template>
        </el-table-column>
        <el-table-column :label="tt('errors.colMessage')" min-width="160">
          <template #default="{ row }">
            <div class="primary-line mono" :title="row.message">{{ row.message }}</div>
            <div v-if="s.isMobile" class="secondary-line mono" :title="`${row.method || ''} ${row.path || ''}`.trim()">{{ `${row.method || ""} ${row.path || ""}`.trim() }}</div>
            <el-button v-if="row.stack" link size="small" @click="viewStack(row)">{{ tt("errors.viewStack") }}</el-button>
          </template>
        </el-table-column>
        <el-table-column v-if="!s.isMobile" :label="tt('errors.colCount')" width="90">
          <template #default="{ row }"><span class="tabular">{{ row.count || 1 }}</span></template>
        </el-table-column>
        <el-table-column v-if="!s.isMobile" :label="tt('errors.colSeen')" min-width="220">
          <template #default="{ row }">
            <div class="secondary-line tabular" :title="`${tt('errors.first')}: ${row.firstSeen || '—'} · ${tt('errors.last')}: ${row.lastSeen || '—'}`">
              {{ tt("errors.first") }}: {{ row.firstSeen || "—" }} · {{ tt("errors.last") }}: {{ row.lastSeen || "—" }}
            </div>
          </template>
        </el-table-column>
        <el-table-column :label="tt('common.actions')" :width="s.isMobile ? 90 : 110" :fixed="s.isMobile ? false : 'right'">
          <template #default="{ row }">
            <el-button link size="small" @click="resolve(row)">{{ tt("errors.resolve") }}</el-button>
          </template>
        </el-table-column>
      </el-table>
    </div>

    <el-dialog v-model="stack.visible" :title="tt('errors.viewStack')" width="760px" append-to-body>
      <el-descriptions v-if="stack.row" :column="2" border size="small" style="margin-bottom: 12px">
        <el-descriptions-item :label="tt('errors.colKind')">
          <el-tag size="small" :type="stack.row.kind === 'panic' ? 'danger' : 'warning'">{{ stack.row.kind }}</el-tag>
        </el-descriptions-item>
        <el-descriptions-item :label="tt('errors.colCount')">{{ stack.row.count || 1 }}</el-descriptions-item>
        <el-descriptions-item :label="tt('errors.colWhere')" :span="2">
          <span class="mono">{{ `${stack.row.method || ""} ${stack.row.path || ""}`.trim() || "—" }}</span>
        </el-descriptions-item>
        <el-descriptions-item :label="tt('errors.first')">{{ stack.row.firstSeen || "—" }}</el-descriptions-item>
        <el-descriptions-item :label="tt('errors.last')">{{ stack.row.lastSeen || "—" }}</el-descriptions-item>
        <el-descriptions-item :label="tt('errors.colMessage')" :span="2">
          <span class="mono" style="word-break: break-word">{{ stack.row.message }}</span>
        </el-descriptions-item>
      </el-descriptions>
      <code-block :code="stack.text" title="Stack Trace" max-height="50vh" />
    </el-dialog>
  </div>
</template>

<script>
import { ElMessage, ElMessageBox } from "element-plus";
import { api } from "@/api";
import { store } from "@/store";
import { tt, errText } from "@/i18n";
import StatCard from "@/components/ui/StatCard.vue";
import CodeBlock from "@/components/ui/CodeBlock.vue";

export default {
  name: "Errors",
  components: { StatCard, CodeBlock },
  data() {
    return { s: store, stats: {}, events: [], loadFailed: "", kindFilter: "all", searchQuery: "", stack: { visible: false, text: "", row: null } };
  },
  computed: {
    kindFilters() {
      const list = this.events || [];
      return [
        { key: "all", label: tt("containers.filterAll"), n: list.length },
        { key: "panic", label: "panic", n: list.filter((e) => e.kind === "panic").length },
        { key: "5xx", label: "5xx", n: list.filter((e) => e.kind !== "panic").length },
      ];
    },
    filteredEvents() {
      const q = (this.searchQuery || "").trim().toLowerCase();
      return (this.events || []).filter((e) => {
        if (this.kindFilter === "panic" && e.kind !== "panic") return false;
        if (this.kindFilter === "5xx" && e.kind === "panic") return false;
        if (!q) return true;
        return [e.kind, e.method, e.path, e.message].filter(Boolean).join(" ").toLowerCase().includes(q);
      });
    },
  },
  async mounted() {
    await this.refresh();
  },
  methods: {
    tt,
    async refresh() {
      const data = await api("/api/admin/errors").catch((err) => {
        this.loadFailed = err.message;
        return null;
      });
      if (!data) return;
      this.loadFailed = "";
      this.stats = data.stats || {};
      this.events = data.events || [];
    },
    viewStack(e) {
      if (!e.stack) {
        ElMessage.info(tt("errors.noStack"));
        return;
      }
      this.stack = { visible: true, text: e.stack, row: e };
    },
    async resolve(e) {
      try {
        await api(`/api/admin/errors/${e.id}`, { method: "DELETE" });
        ElMessage.success(tt("errors.resolved"));
        this.refresh();
      } catch (err) {
        ElMessage.error(errText(err));
      }
    },
    async clearAll() {
      try {
        await ElMessageBox.confirm(tt("errors.clearConfirm"), tt("errors.clearAll"), {
          type: "warning",
          confirmButtonText: tt("common.confirm"),
          cancelButtonText: tt("common.cancel"),
        });
      } catch {
        return;
      }
      try {
        await api("/api/admin/errors/clear", { method: "POST" });
        ElMessage.success(tt("errors.cleared"));
        this.refresh();
      } catch (err) {
        ElMessage.error(errText(err));
      }
    },
  },
};
</script>

<style scoped>
.card-head h2 { flex: 1; }
.head-actions { display: flex; flex-wrap: wrap; gap: 8px; }
</style>
