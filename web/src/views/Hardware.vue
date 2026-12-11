<template>
  <div v-if="snap" class="stack">
    <div class="tile-row">
      <stat-card
        icon="cpu"
        tint="blue"
        :label="tt('hardware.cpu')"
        :value="`${(host.cpuPct ?? 0).toFixed(1)}%`"
        :progress="clamp(host.cpuPct)"
        :progress-status="pctStatus(host.cpuPct)"
        :sub="tt('hardware.cores', { n: sys.cpus ?? '?' })"
      />
      <stat-card
        icon="memory"
        tint="green"
        :label="tt('hardware.memory')"
        :value="`${(host.memPct ?? 0).toFixed(1)}%`"
        :progress="clamp(host.memPct)"
        :progress-status="pctStatus(host.memPct)"
        :sub="`${fmtMB(host.memUsedMb)} / ${fmtMB(host.memTotalMb)}`"
      />
      <stat-card
        icon="activity"
        tint="purple"
        :label="tt('hardware.load1m')"
        :value="(host.load1 ?? 0).toFixed(2)"
        :sub="`${tt('hardware.cpu')}: ${sys.cpus ?? '?'}`"
      />
      <stat-card
        icon="thermometer"
        tint="orange"
        :label="tt('hardware.gpuTemp')"
        :value="avgTemp"
        :sub="`${gpus.length} GPU${gpus.length === 1 ? '' : 's'}`"
      />
    </div>

    <div class="hist-row">
      <div class="card hist-card">
        <div class="card-head">
          <h2>{{ tt("hardware.cpuUsage") }}</h2>
          <span class="hist-current tabular" style="color: var(--brand)">{{ last(history.cpu).toFixed(1) }}%</span>
        </div>
        <e-chart v-if="history.cpu.length > 1" :option="cpuOption" height="150px" />
        <p v-else class="hint">{{ tt("common.collectingData") }}</p>
      </div>
      <div class="card hist-card">
        <div class="card-head">
          <h2>{{ tt("hardware.memUsage") }}</h2>
          <span class="hist-current tabular" style="color: var(--ok)">{{ last(history.mem).toFixed(1) }}%</span>
        </div>
        <e-chart v-if="history.mem.length > 1" :option="memOption" height="150px" />
        <p v-else class="hint">{{ tt("common.collectingData") }}</p>
      </div>
    </div>

    <section class="stack gpu-section">
      <div class="dash-section-head">
        <h2>{{ tt("hardware.gpus") }}</h2>
        <el-tag size="small" type="info">{{ tt("hardware.nDetected", { n: gpus.length }) }}</el-tag>
      </div>
      <div v-if="gpus.length" class="gpu-grid">
        <section v-for="g in gpus" :key="g.index" class="card gpu-card">
          <div class="card-head">
            <h3 class="ellipsis" :title="g.name || `GPU ${g.index}`">{{ g.name || "GPU " + g.index }}</h3>
            <el-tag size="small" :type="tempTag(g.tempC)">{{ (g.tempC ?? 0).toFixed(0) }}°C</el-tag>
          </div>
          <div class="metric-row">
            <div class="metric-top"><span class="metric-label">{{ tt("hardware.gpuUtil") }}</span><span class="metric-value tabular">{{ (g.utilPct ?? 0).toFixed(0) }}%</span></div>
            <el-progress :percentage="clamp(g.utilPct)" :stroke-width="6" :show-text="false" />
          </div>
          <div class="metric-row">
            <div class="metric-top"><span class="metric-label">{{ tt("hardware.memory") }}</span><span class="metric-value tabular">{{ fmtMB(g.memUsedMb) }} / {{ fmtMB(g.memTotalMb) }}</span></div>
            <el-progress :percentage="clamp(g.memPct)" :stroke-width="6" :show-text="false" />
          </div>
          <div v-if="g.powerW > 0" class="metric-row">
            <div class="metric-top"><span class="metric-label">{{ tt("hardware.power") }}</span><span class="metric-value tabular">{{ g.powerW.toFixed(1) }} W</span></div>
          </div>
          <div v-if="g.memUtilPct > 0" class="metric-row">
            <div class="metric-top"><span class="metric-label">{{ tt("hardware.memController") }}</span><span class="metric-value tabular">{{ g.memUtilPct.toFixed(0) }}%</span></div>
            <el-progress :percentage="clamp(g.memUtilPct)" :stroke-width="6" :show-text="false" />
          </div>
          <div class="gpu-trends">
            <div class="trend-row">
              <span class="trend-label">{{ tt("hardware.utilTrend") }}</span>
              <spark :series="gpuHistory(g.index).util" />
            </div>
            <div class="trend-row">
              <span class="trend-label">{{ tt("hardware.tempTrend") }}</span>
              <spark :series="gpuHistory(g.index).temp" :color="trendColor(g.tempC)" />
            </div>
          </div>
        </section>
      </div>
      <div v-else class="card"><p class="hint" style="margin: 0">{{ tt("hardware.noGpus") }}</p></div>
    </section>

    <div class="dash-row-2">
      <div class="card">
        <div class="card-head"><h2>{{ tt("hardware.host") }}</h2></div>
        <div class="host-kv-grid">
          <div v-for="(row, i) in hostRows" :key="i" class="kv">
            <span>{{ row[0] }}</span><strong class="ellipsis" :title="String(row[1])">{{ row[1] }}</strong>
          </div>
        </div>
      </div>
      <div class="card">
        <div class="card-head"><h2>{{ tt("hardware.temperatures") }}</h2></div>
        <div v-if="!(host.temp || []).length" class="empty-state">{{ tt("hardware.noTempSensors") }}</div>
        <div v-for="tp in host.temp || []" :key="tp.name" class="sensor-row">
          <div class="kv">
            <span>{{ tp.name }}</span>
            <strong class="tabular" :style="{ color: trendColor(tp.tempC) }">{{ (tp.tempC ?? 0).toFixed(1) }}°C</strong>
          </div>
          <spark :series="sensorHistory(tp.name)" :color="trendColor(tp.tempC)" autoscale />
        </div>
      </div>
    </div>

    <p class="hint" style="margin: 0">{{ tt("hardware.updated", { time: updatedTime, sec: POLL_MS / 1000 }) }}</p>
  </div>
  <div v-else-if="error" class="card"><div class="error-box">✗ {{ error }}</div></div>
  <div v-else class="card"><el-skeleton :rows="5" animated /></div>
</template>

<script>
import { api } from "@/api";
import { tt } from "@/i18n";
import { store } from "@/store";
import { fmtMB } from "@/utils/format";
import EChart from "@/components/EChart.vue";
import SparkE from "@/components/SparkE.vue";
import StatCard from "@/components/ui/StatCard.vue";

const POLL_MS = 5000;
const HISTORY_LEN = 120;

function lineOption(values, times, color, dark) {
  const labelColor = dark ? "#8b93a7" : "#94a3b8";
  const gridColor = dark ? "#252a37" : "#eef2f7";
  return {
    grid: { left: 36, right: 8, top: 8, bottom: 20 },
    xAxis: {
      type: "category",
      data: times.map((t) => new Date(t).toLocaleTimeString()),
      axisLabel: { fontSize: 10, color: labelColor },
      axisLine: { show: false },
      axisTick: { show: false },
    },
    yAxis: {
      type: "value",
      min: 0,
      max: 100,
      axisLabel: { fontSize: 10, color: labelColor, formatter: "{value}%" },
      splitLine: { lineStyle: { color: gridColor } },
    },
    tooltip: {
      trigger: "axis",
      formatter: (params) => {
        const p = params[0];
        return `${p.axisValue}<br><b>${Number(p.value).toFixed(1)}%</b>`;
      },
    },
    series: [{
      type: "line",
      data: values.map((v) => Number(v.toFixed(1))),
      showSymbol: false,
      smooth: true,
      lineStyle: { color, width: 2 },
      areaStyle: { color, opacity: 0.12 },
    }],
  };
}

export default {
  name: "Hardware",
  components: { EChart, Spark: SparkE, StatCard },
  data() {
    return {
      POLL_MS,
      snap: null,
      error: "",
      history: { t: [], cpu: [], mem: [], gpu: {}, sensor: {} },
    };
  },
  computed: {
    sys() { return this.snap?.system || {}; },
    host() { return this.snap?.host || {}; },
    gpus() { return this.snap?.gpus || []; },
    avgTemp() {
      const temps = this.gpus.map((g) => Number(g.tempC)).filter((t) => t > 0);
      if (!temps.length) return "—";
      return (temps.reduce((a, b) => a + b, 0) / temps.length).toFixed(0) + "°C";
    },
    updatedTime() {
      return new Date(this.snap?.updated ?? Date.now()).toLocaleTimeString();
    },
    hostRows() {
      const sys = this.sys;
      const host = this.host;
      return [
        [tt("hardware.host"), sys.name],
        ["OS", `${sys.osType || ""} ${sys.osVersion || ""}`.trim()],
        ["Kernel", sys.kernel],
        [tt("dash.arch"), sys.arch],
        [tt("hardware.colCpuCores"), sys.cpus],
        [tt("hardware.colTotalMemory"), this.fmtMB(host.memTotalMb)],
        ["Docker", sys.dockerVersion],
        [tt("hardware.colStorageDriver"), sys.storageDriver],
      ].filter(([, v]) => v !== undefined && v !== null && v !== "");
    },
    cpuOption() { return lineOption(this.history.cpu, this.history.t, store.accentColor, store.isDark); },
    memOption() { return lineOption(this.history.mem, this.history.t, "#10b981", store.isDark); },
  },
  mounted() {
    this.refresh();
    this.timer = setInterval(this.refresh, POLL_MS);
  },
  beforeUnmount() {
    clearInterval(this.timer);
  },
  methods: {
    tt,
    clamp(pct) { return Math.max(0, Math.min(100, Number(pct) || 0)); },
    last(arr) { return arr.length ? arr[arr.length - 1] : 0; },
    fmtMB,
    pctStatus(pct) {
      const v = Number(pct) || 0;
      if (v >= 90) return "exception";
      if (v >= 75) return "warning";
      return undefined;
    },
    tempTag(tempC) {
      const t = Number(tempC) || 0;
      if (t >= 85) return "danger";
      if (t >= 70) return "warning";
      return "success";
    },
    trendColor(tempC) {
      const t = Number(tempC) || 0;
      if (t >= 85) return "#ef4444";
      if (t >= 70) return "#f59e0b";
      return "#10b981";
    },
    gpuHistory(index) { return this.history.gpu[index] || { util: [], temp: [] }; },
    sensorHistory(name) { return this.history.sensor[name] || []; },
    pushSeries(arr, value) {
      arr.push(value);
      if (arr.length > HISTORY_LEN) arr.shift();
    },
    pushHistory(snap) {
      const host = snap.host || {};
      const now = snap.updated ?? Date.now();
      const h = this.history;
      this.pushSeries(h.t, now);
      this.pushSeries(h.cpu, Number(host.cpuPct) || 0);
      this.pushSeries(h.mem, Number(host.memPct) || 0);
      const seenGpu = new Set();
      for (const g of snap.gpus || []) {
        seenGpu.add(g.index);
        if (!h.gpu[g.index]) h.gpu[g.index] = { util: [], temp: [] };
        const gh = h.gpu[g.index];
        this.pushSeries(gh.util, Number(g.utilPct) || 0);
        this.pushSeries(gh.temp, Number(g.tempC) || 0);
      }
      for (const key of Object.keys(h.gpu)) if (!seenGpu.has(key)) delete h.gpu[key];
      const seenSensor = new Set();
      for (const tp of host.temp || []) {
        seenSensor.add(tp.name);
        if (!h.sensor[tp.name]) h.sensor[tp.name] = [];
        this.pushSeries(h.sensor[tp.name], Number(tp.tempC) || 0);
      }
      for (const key of Object.keys(h.sensor)) if (!seenSensor.has(key)) delete h.sensor[key];
    },
    async refresh() {
      if (document.hidden || this._refreshing) return;
      this._refreshing = true;
      try {
        const snap = await api("/api/hardware");
        this.snap = snap;
        this.error = "";
        this.pushHistory(snap);
      } catch (err) {
        this.error = err.message;
      } finally {
        this._refreshing = false;
      }
    },
  },
};
</script>

<style scoped>
.hist-row { display: grid; grid-template-columns: minmax(0, 1fr) minmax(0, 1fr); gap: var(--gap); }
.hist-card .card-head h2 { flex: 1; }
.hist-current { font-size: 16px; font-weight: 700; }
.gpu-section { gap: 10px; }
.dash-section-head { display: flex; align-items: center; gap: 10px; }
.dash-section-head h2 { margin: 0; font-size: 15px; font-weight: 650; }
.gpu-grid { display: grid; grid-template-columns: repeat(auto-fill, minmax(300px, 1fr)); gap: var(--gap); }
.gpu-card h3 { margin: 0; font-size: 13.5px; flex: 1; }
.metric-row { margin-bottom: 10px; }
.metric-top { display: flex; justify-content: space-between; align-items: baseline; margin-bottom: 4px; }
.metric-label { color: var(--muted); font-size: 12px; }
.metric-value { font-size: 13px; font-weight: 600; }
.gpu-trends { border-top: 1px dashed var(--line); padding-top: 8px; }
.trend-row { display: flex; align-items: center; gap: 10px; margin-top: 4px; }
.trend-label { font-size: 11.5px; color: var(--muted); width: 70px; }
.trend-row .spark-box { flex: 1; min-width: 90px; }
.host-kv-grid { display: flex; flex-direction: column; gap: 6px; }
.kv { display: flex; justify-content: space-between; gap: 12px; font-size: 13px; padding: 4px 0; }
.kv span { color: var(--muted); flex-shrink: 0; }
.kv strong { text-align: right; }
.sensor-row { padding: 6px 0; border-bottom: 1px dashed var(--line); }
.dash-row-2 { display: grid; grid-template-columns: minmax(0, 1.4fr) minmax(0, 1fr); gap: var(--gap); }
@media (max-width: 1000px) { .hist-row, .dash-row-2 { grid-template-columns: minmax(0, 1fr); } }
</style>
