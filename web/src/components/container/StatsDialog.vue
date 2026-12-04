<template>
  <el-dialog :model-value="visible" :title="tt('stats.title', { name: title })" width="780px" top="5vh" append-to-body @update:model-value="onVisible">
    <div class="stats-toolbar">
      <el-select v-model="interval" size="small" style="width: 90px" @change="reconnect">
        <el-option v-for="s in [1, 2, 5]" :key="s" :value="s" :label="`${s}s`" />
      </el-select>
      <el-button size="small" :icon="paused ? 'VideoPlay' : 'VideoPause'" @click="togglePause">
        {{ paused ? tt("video.play") : tt("video.pause") }}
      </el-button>
      <el-button size="small" icon="Refresh" @click="reconnect">{{ tt("action.refresh") }}</el-button>
      <div class="spacer"></div>
      <span class="stream-pill" :class="streamClass">
        <span class="dot"></span>
        {{ streamLabel }}
      </span>
    </div>
    <div v-if="error && !sample" class="error-box">
      <span>✗ {{ error }}</span>
      <el-button size="small" @click="reconnect">{{ tt("common.retry") }}</el-button>
    </div>
    <div v-else-if="!sample" class="empty-state">{{ tt("stats.connecting") }}</div>
    <div v-else class="stats-grid">
      <div class="stat-card">
        <div class="stat-card-head"><span>{{ tt("hardware.cpu") }}</span></div>
        <div class="stat-card-value tabular" :class="toneClass(sample.cpuPct)">{{ (sample.cpuPct || 0).toFixed(1) }}%</div>
        <div class="stat-card-sub"><spark :series="history.cpu" /></div>
      </div>
      <div class="stat-card">
        <div class="stat-card-head"><span>{{ tt("common.memory") }}</span></div>
        <div class="stat-card-value tabular" :class="toneClass(sample.memPct)">{{ (sample.memMb || 0).toFixed(0) }} MB</div>
        <div class="stat-card-sub">{{ (sample.memPct || 0).toFixed(1) }}% / {{ (sample.memLimitMb || 0).toFixed(0) }} MB</div>
        <div class="bar"><div class="bar-fill" :class="toneClass(sample.memPct)" :style="{ width: clamp(sample.memPct || 0) + '%' }"></div></div>
      </div>
      <div class="stat-card">
        <div class="stat-card-head"><span>{{ tt("stats.networkRx") }}</span></div>
        <div class="stat-card-value tabular">{{ fmtRate(rates.netRx) }}</div>
        <div class="stat-card-sub"><spark :series="history.netRx" color="#10b981" /></div>
        <div class="stat-card-foot hint tabular">{{ fmtSizeKb(sample.netRxKb) }}</div>
      </div>
      <div class="stat-card">
        <div class="stat-card-head"><span>{{ tt("stats.networkTx") }}</span></div>
        <div class="stat-card-value tabular">{{ fmtRate(rates.netTx) }}</div>
        <div class="stat-card-sub"><spark :series="history.netTx" color="#f59e0b" /></div>
        <div class="stat-card-foot hint tabular">{{ fmtSizeKb(sample.netTxKb) }}</div>
      </div>
      <div class="stat-card">
        <div class="stat-card-head"><span>{{ tt("stats.blockRead") }}</span></div>
        <div class="stat-card-value tabular">{{ fmtRate(rates.blockRead) }}</div>
        <div class="stat-card-sub"><spark :series="history.blockRead" color="#6366f1" /></div>
        <div class="stat-card-foot hint tabular">{{ fmtSizeKb(sample.blockReadKb) }}</div>
      </div>
      <div class="stat-card">
        <div class="stat-card-head"><span>{{ tt("stats.blockWrite") }}</span></div>
        <div class="stat-card-value tabular">{{ fmtRate(rates.blockWrite) }}</div>
        <div class="stat-card-sub"><spark :series="history.blockWrite" color="#ec4899" /></div>
        <div class="stat-card-foot hint tabular">{{ fmtSizeKb(sample.blockWriteKb) }}</div>
      </div>
      <div class="stat-card">
        <div class="stat-card-head"><span>{{ tt("stats.processes") }}</span></div>
        <div class="stat-card-value tabular">{{ sample.pids ?? 0 }}</div>
        <div class="stat-card-sub hint">{{ tt("stats.pids") }}</div>
      </div>
      <template v-if="sawGPU">
        <div class="stat-card">
          <div class="stat-card-head"><span>{{ tt("common.gpu") }}</span></div>
          <div class="stat-card-value tabular" :class="toneClass(sample.gpuPct)">{{ (sample.gpuPct || 0).toFixed(1) }}%</div>
          <div class="stat-card-sub"><spark :series="history.gpu" /></div>
        </div>
        <div class="stat-card">
          <div class="stat-card-head"><span>{{ tt("stats.gpuMemory") }}</span></div>
          <div class="stat-card-value tabular" :class="toneClass(sample.gpuMemPct)">{{ (sample.gpuMemMb || 0).toFixed(0) }} MB</div>
          <div class="stat-card-sub">{{ (sample.gpuMemPct || 0).toFixed(1) }}% / {{ (sample.gpuMemLimitMb || 0).toFixed(0) }} MB</div>
          <div class="bar"><div class="bar-fill" :class="toneClass(sample.gpuMemPct)" :style="{ width: clamp(sample.gpuMemPct || 0) + '%' }"></div></div>
        </div>
      </template>
    </div>
  </el-dialog>
</template>

<script>
import SparkE from "@/components/SparkE.vue";
import { tt } from "@/i18n";

export default {
  name: "StatsDialog",
  components: { Spark: SparkE },
  props: {
    visible: { type: Boolean, default: false },
    id: { type: String, default: "" },
    title: { type: String, default: "" },
  },
  data() {
    return {
      interval: 2,
      sample: null,
      error: "",
      paused: false,
      sawGPU: false,
      prevTotals: null,
      rates: { netRx: 0, netTx: 0, blockRead: 0, blockWrite: 0 },
      history: { cpu: [], mem: [], netRx: [], netTx: [], blockRead: [], blockWrite: [], gpu: [], gpuMem: [] },
      es: null,
    };
  },
  computed: {
    streamClass() {
      if (this.error) return "ended";
      if (this.paused) return "paused";
      if (this.sample) return "live";
      return "connecting";
    },
    streamLabel() {
      if (this.error) return this.error;
      if (this.paused) return tt("containers.paused");
      if (this.sample) return "LIVE";
      return tt("stats.connecting");
    },
  },
  watch: {
    visible(v) {
      if (v) this.reconnect();
      else this.closeStream();
    },
  },
  beforeUnmount() {
    this.closeStream();
  },
  methods: {
    tt,
    onVisible(v) {
      this.$emit("update:visible", v);
    },
    clamp(pct) {
      return Math.min(100, Math.max(0, pct));
    },
    toneClass(pct) {
      const v = Number(pct) || 0;
      if (v >= 90) return "tone-danger";
      if (v >= 70) return "tone-warn";
      return "";
    },
    fmtRate(kbPerSec) {
      const v = Math.max(0, Number(kbPerSec) || 0);
      if (v >= 1024) return `${(v / 1024).toFixed(2)} MB/s`;
      return `${v.toFixed(1)} KB/s`;
    },
    fmtSizeKb(kb) {
      const v = Math.max(0, Number(kb) || 0);
      if (v >= 1024 * 1024) return `${(v / 1024 / 1024).toFixed(2)} GB`;
      if (v >= 1024) return `${(v / 1024).toFixed(1)} MB`;
      return `${v.toFixed(1)} KB`;
    },
    push(arr, v) {
      arr.push(Number(v) || 0);
      if (arr.length > 30) arr.shift();
    },
    togglePause() {
      this.paused = !this.paused;
    },
    onSample(s) {
      this.error = s.error ? String(s.error) : "";
      if (s.error || this.paused) return;
      const now = Date.now();
      if (this.prevTotals) {
        const dt = Math.max(0.5, (now - this.prevTotals.ts) / 1000);
        this.rates = {
          netRx: Math.max(0, ((s.netRxKb || 0) - this.prevTotals.netRxKb) / dt),
          netTx: Math.max(0, ((s.netTxKb || 0) - this.prevTotals.netTxKb) / dt),
          blockRead: Math.max(0, ((s.blockReadKb || 0) - this.prevTotals.blockReadKb) / dt),
          blockWrite: Math.max(0, ((s.blockWriteKb || 0) - this.prevTotals.blockWriteKb) / dt),
        };
      }
      this.prevTotals = {
        ts: now,
        netRxKb: s.netRxKb || 0,
        netTxKb: s.netTxKb || 0,
        blockReadKb: s.blockReadKb || 0,
        blockWriteKb: s.blockWriteKb || 0,
      };
      this.sample = s;
      this.push(this.history.cpu, s.cpuPct);
      this.push(this.history.mem, s.memMb);
      this.push(this.history.netRx, this.rates.netRx);
      this.push(this.history.netTx, this.rates.netTx);
      this.push(this.history.blockRead, this.rates.blockRead);
      this.push(this.history.blockWrite, this.rates.blockWrite);
      const hasGPU = (s.gpuPct || s.gpuMemMb || s.gpuMemLimitMb) !== undefined && ((s.gpuMemLimitMb || 0) > 0 || (s.gpuPct || 0) > 0);
      if (hasGPU) {
        this.sawGPU = true;
        this.push(this.history.gpu, s.gpuPct);
        this.push(this.history.gpuMem, s.gpuMemMb);
      }
    },
    reconnect() {
      this.closeStream();
      this.paused = false;
      this.sample = null;
      this.error = "";
      this.sawGPU = false;
      this.prevTotals = null;
      this.rates = { netRx: 0, netTx: 0, blockRead: 0, blockWrite: 0 };
      this.history = { cpu: [], mem: [], netRx: [], netTx: [], blockRead: [], blockWrite: [], gpu: [], gpuMem: [] };
      const url = `/api/containers/stats/stream?id=${encodeURIComponent(this.id)}&interval=${this.interval}`;
      this.es = new EventSource(url);
      this.es.addEventListener("sample", (ev) => {
        try { this.onSample(JSON.parse(ev.data)); } catch { /* malformed frame */ }
      });
      this.es.onerror = () => {
        this.error = this.error || tt("stats.streamEnded");
        if (this.es) this.es.close();
        this.es = null;
      };
    },
    closeStream() {
      if (this.es) {
        this.es.close();
        this.es = null;
      }
    },
  },
};
</script>

<style scoped>
.stats-toolbar { display: flex; align-items: center; gap: 8px; margin-bottom: 12px; flex-wrap: wrap; }
.stream-pill {
  display: inline-flex;
  align-items: center;
  gap: 5px;
  font-size: 11px;
  font-weight: 700;
  padding: 3px 9px;
  border-radius: 999px;
  background: var(--surface-subtle);
  color: var(--muted);
}
.stream-pill .dot { width: 6px; height: 6px; border-radius: 50%; background: currentColor; }
.stream-pill.live { background: var(--ok-tint); color: var(--ok); }
.stream-pill.paused { background: var(--warn-tint); color: var(--warn); }
.stream-pill.ended { background: var(--danger-tint); color: var(--danger); }
.stats-grid { display: grid; grid-template-columns: repeat(auto-fill, minmax(215px, 1fr)); gap: 12px; }
.stat-card { border: 1px solid var(--line); background: var(--card); border-radius: var(--radius-ctrl); padding: 12px 14px; }
.stat-card-head { color: var(--muted); font-size: 12px; font-weight: 600; }
.stat-card-value { font-size: 21px; font-weight: 700; margin-top: 4px; color: var(--ink); }
.stat-card-value.tone-warn { color: var(--warn); }
.stat-card-value.tone-danger { color: var(--danger); }
.stat-card-sub { margin-top: 6px; font-size: 12px; color: var(--muted); }
.stat-card-sub .spark-box { height: 28px; }
.stat-card-foot { margin-top: 4px; font-size: 11px; }
.bar { height: 5px; background: var(--line); border-radius: 3px; overflow: hidden; margin-top: 6px; }
.bar-fill { height: 100%; background: var(--brand); transition: width 0.25s ease; }
.bar-fill.tone-warn { background: var(--warn); }
.bar-fill.tone-danger { background: var(--danger); }
</style>
