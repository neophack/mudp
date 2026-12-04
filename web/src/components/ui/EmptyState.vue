<template>
  <div class="empty-panel">
    <div class="empty-icon-wrap">
      <v-icon :name="icon" :size="24" />
    </div>
    <div class="empty-title">{{ title }}</div>
    <p v-if="description" class="empty-desc">{{ description }}</p>
    <div v-if="$slots.default" class="empty-actions">
      <slot />
    </div>
  </div>
</template>

<script>
import VIcon from "@/components/VIcon.vue";

export default {
  name: "EmptyState",
  components: { VIcon },
  props: {
    icon: { type: String, default: "dashboard" },
    title: { type: String, required: true },
    description: { type: String, default: "" },
  },
};
</script>

<style scoped>
.empty-panel {
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  text-align: center;
  padding: 40px 20px;
  gap: 8px;
}
.empty-icon-wrap {
  width: 48px;
  height: 48px;
  border-radius: 14px;
  background: var(--surface-subtle);
  border: 1px solid var(--line);
  color: var(--muted);
  display: flex;
  align-items: center;
  justify-content: center;
  margin-bottom: 4px;
}
.empty-title {
  font-size: 14px;
  font-weight: 600;
  color: var(--ink);
}
.empty-desc {
  margin: 0;
  max-width: 380px;
  font-size: 12.5px;
  color: var(--muted);
  line-height: 1.55;
}
.empty-actions {
  margin-top: 8px;
  display: flex;
  gap: 8px;
  flex-wrap: wrap;
  justify-content: center;
}
</style>
