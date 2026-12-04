<template>
  <component
    :is="clickable ? 'button' : 'section'"
    :type="clickable ? 'button' : undefined"
    class="card kpi-card"
    :class="{ 'kpi-clickable': clickable }"
    @click="clickable && $emit('click')"
  >
    <div class="kpi-top">
      <span class="stat-icon-badge" :class="'tint-' + tint">
        <v-icon :name="icon" :size="17" />
      </span>
      <span class="kpi-label ellipsis">{{ label }}</span>
      <el-icon v-if="clickable" class="kpi-arrow"><ArrowRight /></el-icon>
    </div>
    <div class="kpi-value tabular">{{ value }}</div>
    <el-progress
      v-if="progress !== null && progress !== undefined"
      :percentage="Math.max(0, Math.min(100, Number(progress) || 0))"
      :status="progressStatus"
      :stroke-width="5"
      :show-text="false"
      class="kpi-progress"
    />
    <div v-if="sub" class="kpi-sub ellipsis" :title="sub">{{ sub }}</div>
  </component>
</template>

<script>
import VIcon from "@/components/VIcon.vue";

export default {
  name: "StatCard",
  components: { VIcon },
  props: {
    icon: { type: String, required: true },
    tint: { type: String, default: "brand" },
    label: { type: String, required: true },
    value: { type: [String, Number], default: 0 },
    sub: { type: String, default: "" },
    progress: { type: Number, default: null },
    progressStatus: { type: String, default: undefined },
    clickable: { type: Boolean, default: false },
  },
  emits: ["click"],
};
</script>

<style scoped>
.kpi-card {
  display: flex;
  flex-direction: column;
  gap: 8px;
  padding: 16px 18px;
  text-align: left;
  font: inherit;
  color: inherit;
  width: 100%;
  transition: border-color var(--dur-1) var(--ease-out), box-shadow var(--dur-2) var(--ease-out), transform var(--dur-1) var(--ease-out);
}
.kpi-clickable {
  cursor: pointer;
}
.kpi-clickable:hover {
  border-color: var(--brand-tint-line);
  box-shadow: var(--card-hover-shadow);
  transform: translateY(-1px);
}
.kpi-clickable:active {
  transform: translateY(0);
}
.kpi-top {
  display: flex;
  align-items: center;
  gap: 10px;
  min-width: 0;
}
.kpi-top .stat-icon-badge {
  width: 30px;
  height: 30px;
  border-radius: 8px;
}
.kpi-label {
  flex: 1;
  font-size: 12.5px;
  font-weight: 500;
  color: var(--muted);
}
.kpi-arrow {
  color: var(--muted);
  font-size: 13px;
  opacity: 0;
  transform: translateX(-4px);
  transition: opacity var(--dur-1) var(--ease-out), transform var(--dur-1) var(--ease-out);
}
.kpi-clickable:hover .kpi-arrow {
  opacity: 1;
  transform: translateX(0);
  color: var(--brand);
}
.kpi-value {
  font-size: 26px;
  font-weight: 700;
  letter-spacing: -0.02em;
  line-height: 1.15;
  color: var(--ink);
}
.kpi-progress {
  margin-top: 2px;
}
.kpi-sub {
  font-size: 12px;
  color: var(--muted);
  line-height: 1.35;
}
@media (max-width: 640px) {
  .kpi-card { padding: 13px 14px; gap: 6px; }
  .kpi-value { font-size: 21px; }
}
</style>
