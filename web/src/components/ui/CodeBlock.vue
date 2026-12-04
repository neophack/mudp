<template>
  <div class="code-block">
    <div v-if="title || copyable" class="code-block-head">
      <span class="code-block-title">{{ title || "Code" }}</span>
      <el-button v-if="copyable" size="small" text class="code-copy-btn" @click="doCopy">
        <el-icon style="margin-right: 4px"><component :is="copied ? 'Check' : 'CopyDocument'" /></el-icon>
        {{ copied ? tt("common.copied") : tt("common.copy") }}
      </el-button>
    </div>
    <pre class="code-block-pre mono" :style="{ maxHeight }">{{ code }}</pre>
  </div>
</template>

<script>
import { ElMessage } from "element-plus";
import { copyText } from "@/api";
import { tt } from "@/i18n";

export default {
  name: "CodeBlock",
  props: {
    code: { type: String, default: "" },
    title: { type: String, default: "" },
    copyable: { type: Boolean, default: true },
    maxHeight: { type: String, default: "340px" },
  },
  data() {
    return { copied: false };
  },
  methods: {
    tt,
    async doCopy() {
      try {
        await copyText(this.code || "");
        this.copied = true;
        setTimeout(() => { this.copied = false; }, 1600);
      } catch {
        ElMessage.error(tt("common.copyFailed"));
      }
    },
  },
};
</script>

<style scoped>
.code-block {
  border: 1px solid var(--code-border);
  border-radius: var(--radius-ctrl);
  background: var(--code-bg);
  overflow: hidden;
}
.code-block-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  padding: 6px 12px;
  border-bottom: 1px solid var(--code-border);
  background: var(--code-head);
}
.code-block-title {
  font-size: 11.5px;
  font-weight: 600;
  color: var(--code-muted);
  letter-spacing: 0.02em;
}
.code-copy-btn {
  color: var(--code-muted) !important;
  height: 24px;
  padding: 0 8px;
}
.code-copy-btn:hover {
  color: var(--code-ink) !important;
}
.code-block-pre {
  margin: 0;
  padding: 12px 14px;
  color: var(--code-ink);
  font-size: 12px;
  line-height: 1.6;
  overflow: auto;
  white-space: pre-wrap;
  word-break: break-all;
}
</style>
