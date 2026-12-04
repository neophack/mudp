<template>
  <el-dialog :model-value="visible" :title="tt('logs.title', { name: title })" width="900px" top="4vh" append-to-body @update:model-value="onVisible">
    <div class="logs-toolbar">
      <el-input v-model="grep" :placeholder="tt('logs.filterPlaceholder')" prefix-icon="Search" clearable style="width: 190px" size="small" />
      <div class="filter-pills">
        <button
          v-for="lv in levels"
          :key="lv"
          type="button"
          class="filter-pill"
          :class="{ active: level === lv }"
          @click="level = lv"
        >{{ lv }}</button>
      </div>
      <el-select v-model="tail" size="small" style="width: 110px" @change="fetchLogs">
        <el-option v-for="n in [100, 300, 1000, 5000]" :key="n" :value="n" :label="tt('logs.lastN', { n })" />
      </el-select>
      <el-checkbox v-model="follow" :title="tt('logs.followTitle')">{{ tt("logs.follow") }}</el-checkbox>
      <el-checkbox v-model="wrap" :title="tt('logs.wrapTitle')">{{ tt("logs.wrap") }}</el-checkbox>
      <div class="spacer"></div>
      <span v-if="follow" class="stream-badge" :class="streamState">
        <span class="dot"></span>
        {{ streamState === "live" ? "LIVE" : tt("terminal.disconnected") }}
      </span>
      <span v-if="grepApplied || level !== 'ALL'" class="hint tabular">{{ matchStats }}</span>
      <el-button size="small" icon="CopyDocument" :title="tt('common.copy')" @click="copyLogs" />
      <el-button size="small" icon="Delete" :title="tt('terminal.clear')" @click="clearLogs" />
      <el-button size="small" icon="Download" :title="tt('netdisk.download')" @click="download" />
      <el-button size="small" icon="Refresh" @click="follow ? startFollow() : fetchLogs()">{{ tt("action.refresh") }}</el-button>
    </div>
    <pre ref="out" class="log-output mono" :class="{ nowrap: !wrap }">{{ filtered }}</pre>
  </el-dialog>
</template>

<script>
import { ElMessage } from "element-plus";
import { api, copyText } from "@/api";
import { tt, errText } from "@/i18n";

export default {
  name: "LogsDialog",
  props: {
    visible: { type: Boolean, default: false },
    id: { type: String, default: "" },
    title: { type: String, default: "" },
  },
  data() {
    return {
      content: tt("common.loadingDots"),
      tail: 300,
      follow: false,
      grep: "",
      grepApplied: "",
      level: "ALL",
      levels: ["ALL", "ERROR", "WARN", "INFO"],
      wrap: true,
      streamState: "idle",
      es: null,
    };
  },
  computed: {
    allLines() {
      return (this.content || "").split("\n");
    },
    filteredLines() {
      const needle = this.grepApplied.toLowerCase();
      const lv = this.level;
      if (!needle && lv === "ALL") return this.allLines;
      return this.allLines.filter((line) => {
        const lower = line.toLowerCase();
        if (lv === "ERROR" && !(/\b(error|err|fatal|panic|exception|traceback)\b/.test(lower))) return false;
        if (lv === "WARN" && !(/\b(warn|warning)\b/.test(lower))) return false;
        if (lv === "INFO" && !(/\b(info|notice)\b/.test(lower))) return false;
        if (needle && !lower.includes(needle)) return false;
        return true;
      });
    },
    filtered() {
      return this.filteredLines.join("\n");
    },
    matchStats() {
      return `${this.filteredLines.length} / ${this.allLines.length}`;
    },
  },
  watch: {
    grep() {
      clearTimeout(this._grepTimer);
      this._grepTimer = setTimeout(() => {
        this.grepApplied = this.grep;
      }, 180);
    },
    visible(v) {
      if (v) {
        this.content = tt("common.loadingDots");
        this.level = "ALL";
        this.grep = "";
        this.grepApplied = "";
        this.fetchLogs();
      } else {
        this.stopFollow();
        this.follow = false;
      }
    },
    follow(v) {
      if (v) this.startFollow();
      else this.stopFollow();
    },
    tail() {
      if (this.follow) this.startFollow();
    },
  },
  beforeUnmount() {
    clearTimeout(this._grepTimer);
    this.stopFollow();
  },
  methods: {
    tt,
    onVisible(v) {
      this.$emit("update:visible", v);
      if (!v) this.stopFollow();
    },
    async fetchLogs() {
      if (!this.visible) return;
      try {
        const data = await api("/api/containers/action", {
          method: "POST",
          body: JSON.stringify({ id: this.id, action: "logs", tail: this.tail }),
        });
        this.content = data.logs || tt("logs.noLogs");
        this.scrollDown();
      } catch (err) {
        ElMessage.error(errText(err));
      }
    },
    startFollow() {
      this.stopFollow();
      this.streamState = "live";
      const url = `/api/containers/logs/stream?id=${encodeURIComponent(this.id)}&tail=${this.tail}`;
      this.es = new EventSource(url);
      this.es.onopen = () => {
        this.streamState = "live";
      };
      this.es.addEventListener("log", (ev) => {
        try {
          const data = JSON.parse(ev.data);
          if (data.line) {
            const loading = tt("common.loadingDots");
            this.content = (this.content === loading || this.content === "Loading…" ? "" : this.content) + data.line;
            const lines = this.content.split("\n");
            if (lines.length > 6000) this.content = lines.slice(-5000).join("\n");
            this.scrollDown();
          }
        } catch { /* malformed frame */ }
      });
      this.es.onerror = () => {
        this.streamState = "ended";
      };
    },
    stopFollow() {
      this.streamState = "idle";
      if (this.es) {
        this.es.close();
        this.es = null;
      }
    },
    clearLogs() {
      this.content = "";
    },
    async copyLogs() {
      try {
        await copyText(this.filtered || "");
        ElMessage.success(tt("common.copied"));
      } catch {
        ElMessage.error(tt("common.copyFailed"));
      }
    },
    scrollDown() {
      this.$nextTick(() => {
        if (this.$refs.out) this.$refs.out.scrollTop = this.$refs.out.scrollHeight;
      });
    },
    download() {
      const blob = new Blob([this.filtered || ""], { type: "text/plain" });
      const url = URL.createObjectURL(blob);
      const a = document.createElement("a");
      a.href = url;
      a.download = `${this.title}-logs.txt`;
      a.click();
      URL.revokeObjectURL(url);
    },
  },
};
</script>

<style scoped>
.logs-toolbar { display: flex; align-items: center; gap: 8px; margin-bottom: 10px; flex-wrap: wrap; }
.stream-badge {
  display: inline-flex;
  align-items: center;
  gap: 5px;
  font-size: 11px;
  font-weight: 700;
  padding: 2px 8px;
  border-radius: 999px;
  background: var(--ok-tint);
  color: var(--ok);
}
.stream-badge .dot {
  width: 6px;
  height: 6px;
  border-radius: 50%;
  background: currentColor;
}
.stream-badge.ended {
  background: var(--danger-tint);
  color: var(--danger);
}
.log-output {
  background: var(--code-bg);
  color: var(--code-ink);
  border: 1px solid var(--code-border);
  border-radius: var(--radius-ctrl);
  padding: 12px 14px;
  font-size: 12px;
  line-height: 1.55;
  height: 55vh;
  overflow: auto;
  white-space: pre-wrap;
  word-break: break-word;
  margin: 0;
}
.log-output.nowrap { white-space: pre; word-break: normal; }
</style>
