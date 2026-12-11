<template>
  <div class="stack">
    <div class="card help-hero">
      <div class="help-hero-main">
        <h2>{{ tt("help.gettingStarted") }}</h2>
        <p>{{ tt("help.intro") }}</p>
      </div>
      <div class="help-hero-meta">
        <el-tag v-if="admin" size="small" type="info" class="mono">v{{ version }}</el-tag>
        <button type="button" class="shortcut-badge" @click="openCmd"><kbd>⌘</kbd> / <kbd>Ctrl</kbd> + <kbd>K</kbd></button>
      </div>
    </div>

    <div class="help-grid">
      <section class="card help-card">
        <div class="card-head">
          <span class="stat-icon-badge tint-blue"><v-icon name="dashboard" :size="16" /></span>
          <h2>{{ tt("help.forAllUsers") }}</h2>
        </div>
        <ol class="help-list">
          <li v-for="(x, i) in userBasics" :key="i">{{ x }}</li>
        </ol>
      </section>

      <section class="card help-card">
        <div class="card-head">
          <span class="stat-icon-badge tint-orange"><v-icon name="errors" :size="16" /></span>
          <h2>{{ tt("help.troubleshooting") }}</h2>
        </div>
        <ul class="help-list">
          <li v-for="(x, i) in troubleshooting" :key="i">{{ x }}</li>
        </ul>
      </section>

      <section class="card help-card">
        <div class="card-head">
          <span class="stat-icon-badge tint-green"><v-icon name="check-circle" :size="16" /></span>
          <h2>{{ tt("help.tipsAccount") }}</h2>
        </div>
        <ul class="help-list">
          <li v-for="(x, i) in tips" :key="i">{{ x }}</li>
        </ul>
      </section>

      <section class="card help-card">
        <div class="card-head">
          <span class="stat-icon-badge tint-purple"><v-icon name="shield" :size="16" /></span>
          <h2>{{ admin ? tt("help.adminGuide") : tt("help.needAdminHelp") }}</h2>
        </div>
        <ol v-if="admin" class="help-list">
          <li v-for="(x, i) in adminBasics" :key="i">{{ x }}</li>
        </ol>
        <p v-else class="hint" style="margin: 0">{{ tt("help.needAdminHint") }}</p>
      </section>
    </div>
  </div>
</template>

<script>
import { store, isAdmin, canMutate } from "@/store";
import { tt } from "@/i18n";
import VIcon from "@/components/VIcon.vue";

export default {
  name: "Help",
  components: { VIcon },
  computed: {
    admin() { return isAdmin(); },
    version() { return store.me?.version || "dev"; },
    userBasics() {
      return [tt("help.b1"), tt("help.b2"), tt("help.b3"), tt("help.b4"), tt("help.b5"), tt("help.b6")];
    },
    adminBasics() {
      return [tt("help.a1"), tt("help.a2"), tt("help.a3"), tt("help.a4")];
    },
    troubleshooting() {
      return [tt("help.t1"), tt("help.t2"), tt("help.t3"), tt("help.t4")];
    },
    tips() {
      return [
        canMutate() ? tt("help.tipMutable") : tt("help.tipReadonly"),
        this.admin ? tt("help.tipAdmin") : tt("help.tipNonAdmin"),
      ];
    },
  },
  methods: {
    tt,
    openCmd() {
      window.dispatchEvent(new CustomEvent("mudp:open-cmd"));
    },
  },
};
</script>

<style scoped>
.help-hero {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 16px;
  flex-wrap: wrap;
}
.help-hero-main h2 { margin: 0 0 4px; font-size: 16px; }
.help-hero-main p { margin: 0; color: var(--muted); font-size: 13px; }
.help-hero-meta { display: flex; align-items: center; gap: 10px; }
.shortcut-badge {
  font-size: 12px;
  color: var(--muted);
  background: var(--surface-subtle);
  border: 1px solid var(--line);
  border-radius: var(--radius-ctrl);
  padding: 5px 10px;
  cursor: pointer;
  font-family: inherit;
  transition: border-color var(--dur-1) var(--ease-out), color var(--dur-1) var(--ease-out), background-color var(--dur-1) var(--ease-out);
}
.shortcut-badge:hover {
  border-color: var(--brand-tint-line);
  color: var(--ink);
  background: var(--card);
}
.shortcut-badge kbd {
  font-family: ui-monospace, SFMono-Regular, Menlo, monospace;
  font-size: 11px;
  color: var(--ink);
  font-weight: 600;
}
.help-grid { display: grid; grid-template-columns: repeat(2, minmax(0, 1fr)); gap: var(--gap); }
@media (max-width: 860px) { .help-grid { grid-template-columns: minmax(0, 1fr); } }
.help-card .card-head { margin-bottom: 12px; }
.help-card .stat-icon-badge { width: 30px; height: 30px; border-radius: 8px; }
.help-list { margin: 0; padding-left: 18px; color: var(--muted); font-size: 13px; line-height: 1.85; }
.help-list li + li { margin-top: 4px; }
</style>
