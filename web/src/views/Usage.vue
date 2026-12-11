<template>
  <div class="stack">
    <div class="tile-row">
      <stat-card icon="containers" tint="blue" :label="tt('usage.colContainers')" :value="totalContainers" />
      <stat-card icon="memory" tint="green" :label="tt('usage.colMemory')" :value="fmtMB(totalMemMb)" />
      <stat-card icon="disks" tint="orange" :label="tt('usage.colDisk')" :value="fmtMB(totalDiskMb)" />
      <stat-card icon="hardware" tint="purple" :label="tt('usage.last24h')" :value="trends.length" />
    </div>

    <div class="card">
      <div class="card-head"><h2>{{ tt("usage.resourceUsage") }}</h2></div>
      <el-table :data="rows" size="small" :empty-text="tt('usage.noUsage')">
        <el-table-column :label="tt('common.user')">
          <template #default="{ row }"><span class="primary-line" :title="displayName(row) || row.username">{{ displayName(row) }}</span></template>
        </el-table-column>
        <el-table-column :label="tt('usage.colContainers')" width="100">
          <template #default="{ row }"><span class="tabular">{{ row.containers }}</span></template>
        </el-table-column>
        <el-table-column :label="tt('usage.colMemory')" width="115">
          <template #default="{ row }"><span class="tabular">{{ fmtMB(row.memoryMb) }}</span></template>
        </el-table-column>
        <el-table-column :label="tt('usage.colDisk')" width="115">
          <template #default="{ row }"><span class="tabular">{{ fmtMB(row.diskMb) }}</span></template>
        </el-table-column>
        <el-table-column :label="tt('usage.colGpu')" min-width="110">
          <template #default="{ row }"><span class="secondary-line" :title="row.gpu">{{ row.gpu && row.gpu !== 'none' ? row.gpu : "—" }}</span></template>
        </el-table-column>
        <el-table-column :label="tt('usage.colGpuUsage')" width="105">
          <template #default="{ row }">
            <span v-if="!row.gpu || row.gpu === 'none'" class="hint">—</span>
            <span v-else class="tabular">{{ (row.gpuPct || 0).toFixed(1) }}%</span>
          </template>
        </el-table-column>
        <el-table-column :label="tt('usage.colGpuMemory')" width="150">
          <template #default="{ row }">
            <template v-if="row.gpu && row.gpu !== 'none' && row.gpuMemTotalMb">
              <div class="tabular">{{ fmtMB(row.gpuMemMb) }} / {{ fmtMB(row.gpuMemTotalMb) }}</div>
              <div class="secondary-line tabular">{{ ((row.gpuMemPct || ((row.gpuMemMb / row.gpuMemTotalMb) * 100)) || 0).toFixed(1) }}%</div>
            </template>
            <span v-else class="hint">—</span>
          </template>
        </el-table-column>
      </el-table>
    </div>

    <div class="card">
      <div class="card-head"><h2>{{ tt("usage.last24h") }}</h2></div>
      <div v-if="!trends.length" class="empty-state">{{ tt("usage.noHistory") }}</div>
      <div v-else class="stats-grid">
        <div v-for="tr in trends" :key="tr.user" class="stat-card">
          <div class="stat-card-head ellipsis" :title="displayNameForUsername(tr.user)">{{ displayNameForUsername(tr.user) }}</div>
          <div class="stat-card-value tabular">{{ tr.maxCpu }}% {{ tt("hardware.cpu") }}</div>
          <div class="stat-card-sub tabular">{{ tt("usage.peakGpu", { mem: tr.maxMem, gpu: tr.maxGpu }) }}</div>
          <spark :series="tr.cpu" height="36px" />
        </div>
      </div>
    </div>

    <div v-if="isAdmin()" class="card">
      <div class="card-head"><h2>{{ tt("usage.topProcesses") }}</h2></div>
      <el-table :data="processes" size="small" :empty-text="tt('usage.noProcess')">
        <el-table-column :label="tt('common.user')" width="130">
          <template #default="{ row }"><span class="ellipsis" :title="displayNameForUsername(row.user || '')">{{ displayNameForUsername(row.user || "") }}</span></template>
        </el-table-column>
        <el-table-column :label="tt('usage.colContainer')" min-width="130">
          <template #default="{ row }"><span class="ellipsis" :title="row.container">{{ row.container || "" }}</span></template>
        </el-table-column>
        <el-table-column :label="tt('usage.colPid')" width="90">
          <template #default="{ row }"><span class="mono tabular">{{ row.pid || "" }}</span></template>
        </el-table-column>
        <el-table-column :label="tt('usage.colCpu')" width="90">
          <template #default="{ row }"><span class="tabular">{{ (row.cpuPct || 0).toFixed(1) }}%</span></template>
        </el-table-column>
        <el-table-column :label="tt('usage.colCommand')" min-width="220">
          <template #default="{ row }"><span class="secondary-line mono" :title="row.command">{{ row.command || "" }}</span></template>
        </el-table-column>
      </el-table>
    </div>
  </div>
</template>

<script>
import { api } from "@/api";
import { store, isAdmin, displayName, displayNameForUsername } from "@/store";
import { tt } from "@/i18n";
import { registerRouteRefresh, unregisterRouteRefresh } from "@/refresh";
import { fmtMB } from "@/utils/format";
import SparkE from "@/components/SparkE.vue";
import StatCard from "@/components/ui/StatCard.vue";

function avg(values) {
  if (!values.length) return 0;
  return values.reduce((sum, v) => sum + v, 0) / values.length;
}

export default {
  name: "Usage",
  components: { Spark: SparkE, StatCard },
  data() {
    return { history: [], processes: [] };
  },
  computed: {
    rows() {
      if (isAdmin()) return store.usage || [];
      const cs = store.containers || [];
      return [{
        username: store.me?.username || "me",
        displayName: store.me?.displayName || "",
        containers: cs.length,
        memoryMb: cs.reduce((sum, c) => sum + (c.memoryMb || 0), 0),
        diskMb: cs.reduce((sum, c) => sum + (c.diskMb || 0), 0),
        gpu: [...new Set(cs.map((c) => c.gpu).filter((g) => g && g !== "none"))].join(", "),
        gpuPct: avg(cs.map((c) => c.gpuPct || 0).filter(Boolean)),
        gpuMemMb: cs.reduce((sum, c) => sum + (c.gpuMemMb || 0), 0),
        gpuMemTotalMb: cs.reduce((sum, c) => sum + (c.gpuMemTotalMb || 0), 0),
      }];
    },
    totalContainers() {
      return this.rows.reduce((s, r) => s + (r.containers || 0), 0);
    },
    totalMemMb() {
      return this.rows.reduce((s, r) => s + (r.memoryMb || 0), 0);
    },
    totalDiskMb() {
      return this.rows.reduce((s, r) => s + (r.diskMb || 0), 0);
    },
    trends() {
      const byUser = new Map();
      for (const s of this.history || []) {
        const key = s.username || "unknown";
        const list = byUser.get(key) || [];
        list.push(s);
        byUser.set(key, list);
      }
      return [...byUser.entries()].slice(0, 12).map(([user, list]) => {
        const byTs = new Map();
        for (const x of list) {
          const ts = x.createdAt || "";
          const agg = byTs.get(ts) || { cpu: 0, mem: 0, gpu: 0 };
          agg.cpu += x.cpuPct || 0;
          agg.mem += x.memMb || 0;
          agg.gpu = Math.max(agg.gpu, x.gpuPct || 0);
          byTs.set(ts, agg);
        }
        const series = [...byTs.values()];
        const cpu = series.map((x) => x.cpu);
        return {
          user,
          cpu,
          maxCpu: Math.max(...cpu, 0).toFixed(1),
          maxMem: Math.max(...series.map((x) => x.mem), 0).toFixed(0),
          maxGpu: Math.max(...series.map((x) => x.gpu), 0).toFixed(1),
        };
      });
    },
  },
  async mounted() {
    registerRouteRefresh("usage", () => this.load());
    await this.load();
  },
  beforeUnmount() {
    unregisterRouteRefresh("usage");
  },
  methods: {
    tt,
    isAdmin,
    displayName,
    displayNameForUsername,
    fmtMB,
    async load() {
      const [history, processes, usage] = await Promise.all([
        api("/api/resources/history").catch(() => []),
        isAdmin() ? api("/api/admin/processes").catch(() => []) : Promise.resolve([]),
        isAdmin() ? api("/api/admin/usage").catch(() => null) : Promise.resolve(null),
      ]);
      this.history = history || [];
      this.processes = processes || [];
      if (isAdmin() && usage) store.usage = usage;
    },
  },
};
</script>

<style scoped>
.stats-grid { display: grid; grid-template-columns: repeat(auto-fill, minmax(210px, 1fr)); gap: 12px; }
.stat-card { background: var(--surface-subtle); border: 1px solid var(--line); border-radius: var(--radius-ctrl); padding: 14px; }
.stat-card-head { color: var(--muted); font-size: 12px; font-weight: 600; }
.stat-card-value { font-size: 20px; font-weight: 700; margin-top: 4px; }
.stat-card-sub { margin-top: 4px; font-size: 12px; color: var(--muted); }
.spark-box { margin-top: 8px; }
</style>
