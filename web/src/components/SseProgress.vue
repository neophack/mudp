<template>
  <div class="sse-progress">
    <div v-if="state.error" class="error-box">✗ {{ state.error }}</div>
    <div v-else class="step active">
      <el-icon class="is-loading"><Loading /></el-icon>
      <span class="step-label ellipsis" :title="state.label">{{ state.label }}</span>
    </div>
    <pre ref="log" class="log-output">{{ state.logs }}</pre>
    <div class="foot-actions">
      <el-button v-if="state.error" type="primary" size="small" @click="$emit('retry')">{{ tt("common.retry") }}</el-button>
      <el-button size="small" @click="$emit('hide')">{{ state.error ? tt("common.close") : tt("common.hide") }}</el-button>
    </div>
  </div>
</template>

<script>
import { tt } from "@/i18n";

// Shared SSE-job progress panel: running label, streaming log, error box with
// retry. The parent owns the { active, label, logs, error } state object and
// the streaming logic.
export default {
  name: "SseProgress",
  props: {
    state: { type: Object, required: true },
  },
  watch: {
    "state.logs"() {
      const el = this.$refs.log;
      if (!el) return;
      const atBottom = el.scrollHeight - el.scrollTop - el.clientHeight < 40;
      if (atBottom) {
        this.$nextTick(() => {
          if (this.$refs.log) this.$refs.log.scrollTop = this.$refs.log.scrollHeight;
        });
      }
    },
  },
  methods: {
    tt,
  },
};
</script>

<style scoped>
.step { display: flex; gap: 10px; align-items: center; font-size: 13px; margin-bottom: 10px; }
.log-output {
  background: var(--code-bg);
  color: var(--code-ink);
  border: 1px solid var(--code-border);
  border-radius: var(--radius-ctrl);
  padding: 12px 14px;
  font-family: ui-monospace, SFMono-Regular, Menlo, Consolas, monospace;
  font-size: 12px;
  line-height: 1.55;
  height: 260px;
  overflow: auto;
  white-space: pre-wrap;
  word-break: break-word;
  margin: 0 0 12px;
}
.foot-actions { display: flex; gap: 8px; justify-content: flex-end; }
</style>
