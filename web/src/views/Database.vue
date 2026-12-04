<template>
  <div class="stack">
    <div v-if="error" class="card"><div class="error-box">✗ {{ error }}</div></div>
    <div v-if="!data && !error" class="card"><div class="empty-state">{{ tt("common.loadingDots") }}</div></div>
    <template v-if="data">
      <div class="tile-row">
        <stat-card icon="database" tint="blue" :label="tt('database.dbFile')" :value="fmtBytes(report.fileBytes)" />
        <stat-card icon="document" tint="purple" :label="tt('database.walFile')" :value="fmtBytes(report.walBytes)" />
        <stat-card icon="hash" tint="green" :label="tt('database.freePages')" :value="report.freePages ?? 0" />
      </div>

      <div class="card">
        <div class="card-head">
          <div class="card-head-title">
            <h2>{{ tt("database.tables") }}</h2>
            <p>{{ report.byteSizes ? tt("database.tableHint") : tt("database.rowOnlyHint") }}</p>
          </div>
          <el-button size="small" @click="refresh">{{ tt("action.refresh") }}</el-button>
        </div>
        <el-table :data="tables" size="small" :empty-text="tt('database.noTables')">
          <el-table-column :label="tt('database.colTable')" min-width="170">
            <template #default="{ row }"><span class="primary-line mono" :title="row.name">{{ row.name }}</span></template>
          </el-table-column>
          <el-table-column :label="tt('database.colPurpose')" min-width="200">
            <template #default="{ row }"><span class="secondary-line" :title="row.description">{{ row.description || "—" }}</span></template>
          </el-table-column>
          <el-table-column :label="tt('database.colSize')" min-width="160">
            <template #default="{ row }">
              <div class="secondary-line mono tabular">{{ row.bytes > 0 ? fmtBytes(row.bytes) : "—" }}</div>
              <el-progress v-if="row.bytes > 0" :percentage="pctOf(row)" :stroke-width="6" :show-text="false" />
            </template>
          </el-table-column>
          <el-table-column :label="tt('database.colRows')" width="110">
            <template #default="{ row }"><span class="secondary-line tabular">{{ row.rows ?? 0 }}</span></template>
          </el-table-column>
          <el-table-column :label="tt('common.actions')" width="120" fixed="right">
            <template #default="{ row }">
              <el-button v-if="prunable.has(row.name)" link size="small" class="danger-text" @click="openPrune(row)">{{ tt("database.clean") }}</el-button>
              <el-tag v-else size="small" type="info">{{ tt("database.protected") }}</el-tag>
            </template>
          </el-table-column>
        </el-table>
      </div>

      <el-dialog v-model="prune.visible" :title="tt('database.cleanTitle', { table: prune.table })" width="440px" append-to-body>
        <p class="hint" style="margin-top: 0">{{ tt("database.cleanHint", { table: prune.table }) }}</p>
        <el-form label-position="top">
          <el-form-item :label="tt('database.cleanRange')">
            <el-select v-model="prune.days" style="width: 100%">
              <el-option :value="7" :label="tt('database.olderThan', { n: 7 })" />
              <el-option :value="30" :label="tt('database.olderThan', { n: 30 })" />
              <el-option :value="90" :label="tt('database.olderThan', { n: 90 })" />
              <el-option :value="0" :label="tt('database.allRows')" />
            </el-select>
          </el-form-item>
        </el-form>
        <template #footer>
          <el-button @click="prune.visible = false">{{ tt("common.cancel") }}</el-button>
          <el-button type="danger" :loading="prune.busy" @click="confirmPrune">{{ tt("database.cleanNow") }}</el-button>
        </template>
      </el-dialog>
    </template>
  </div>
</template>

<script>
import { ElMessage } from "element-plus";
import { api } from "@/api";
import { tt, errText } from "@/i18n";
import { fmtBytes } from "@/lib/common.js";
import StatCard from "@/components/ui/StatCard.vue";

export default {
  name: "Database",
  components: { StatCard },
  data() {
    return {
      data: null,
      error: "",
      prune: { visible: false, table: "", days: 30, busy: false },
    };
  },
  computed: {
    report() { return this.data?.report || {}; },
    tables() { return this.report.tables || []; },
    prunable() { return new Set(this.data?.prunable || []); },
    maxBytes() { return Math.max(1, ...this.tables.map((tb) => tb.bytes || 0)); },
  },
  mounted() {
    this.refresh();
  },
  methods: {
    tt,
    fmtBytes,
    async refresh() {
      try {
        this.data = await api("/api/admin/db/usage");
        this.error = "";
      } catch (err) {
        this.error = err.message;
      }
    },
    pctOf(tb) {
      return this.maxBytes > 0 ? Math.round(((tb.bytes || 0) / this.maxBytes) * 100) : 0;
    },
    openPrune(tb) {
      this.prune = { visible: true, table: tb.name, days: 30, busy: false };
    },
    async confirmPrune() {
      if (this.prune.busy) return;
      this.prune.busy = true;
      try {
        const res = await api("/api/admin/db/prune", {
          method: "POST",
          body: JSON.stringify({ tables: [this.prune.table], olderThanDays: Number(this.prune.days) }),
        });
        const removed = res.deleted?.[this.prune.table] ?? 0;
        ElMessage.success(tt("database.cleaned", { n: removed }));
        this.prune.visible = false;
        this.refresh();
      } catch (err) {
        ElMessage.error(errText(err));
      } finally {
        this.prune.busy = false;
      }
    },
  },
};
</script>
