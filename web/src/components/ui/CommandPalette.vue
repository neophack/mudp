<template>
  <el-dialog
    :model-value="visible"
    :show-close="false"
    width="560px"
    top="12vh"
    append-to-body
    class="cmd-dialog"
    @update:model-value="$emit('update:visible', $event)"
    @opened="focusInput"
  >
    <div class="cmd-wrap">
      <div class="cmd-search">
        <el-icon class="cmd-search-ico"><Search /></el-icon>
        <input
          ref="input"
          v-model="query"
          type="text"
          class="cmd-input"
          :placeholder="isZh ? '搜索页面、容器、镜像或快捷操作…' : 'Jump to page, container, image, or action…'"
          @keydown.down.prevent="move(1)"
          @keydown.up.prevent="move(-1)"
          @keydown.enter.prevent="runSelected"
        />
        <kbd class="cmd-kbd">ESC</kbd>
      </div>
      <div ref="list" class="cmd-list" role="listbox">
        <div v-if="!flatResults.length" class="cmd-empty">
          {{ isZh ? "没有匹配的结果" : "No matching commands" }}
        </div>
        <template v-for="(group, gi) in groupedResults" :key="group.title">
          <div class="cmd-group-title" :class="{ 'mt-2': gi > 0 }">{{ group.title }}</div>
          <button
            v-for="item in group.items"
            :key="item.id"
            type="button"
            class="cmd-item"
            :class="{ active: flatResults[activeIndex]?.id === item.id }"
            @mouseenter="activeIndex = flatResults.findIndex((x) => x.id === item.id)"
            @click="execute(item)"
          >
            <span class="cmd-item-ico"><v-icon :name="item.icon" :size="16" /></span>
            <span class="cmd-item-main">
              <span class="cmd-item-title">{{ item.title }}</span>
              <span v-if="item.subtitle" class="cmd-item-sub">{{ item.subtitle }}</span>
            </span>
            <span v-if="item.badge" class="cmd-item-badge">{{ item.badge }}</span>
          </button>
        </template>
      </div>
      <div class="cmd-foot">
        <span><kbd>↑↓</kbd> {{ isZh ? "选择" : "Navigate" }}</span>
        <span><kbd>↵</kbd> {{ isZh ? "打开" : "Open" }}</span>
        <span><kbd>ESC</kbd> {{ isZh ? "关闭" : "Close" }}</span>
      </div>
    </div>
  </el-dialog>
</template>

<script>
import { store, isAdmin, setTheme } from "@/store";
import { tt } from "@/i18n";
import { getCurrentLanguage, LANG_CHINESE } from "@/lib/i18n.js";
import VIcon from "@/components/VIcon.vue";

export default {
  name: "CommandPalette",
  components: { VIcon },
  props: {
    visible: { type: Boolean, default: false },
    navItems: { type: Array, default: () => [] },
  },
  emits: ["update:visible", "refresh"],
  data() {
    return { query: "", activeIndex: 0 };
  },
  computed: {
    isZh() {
      void store.lang;
      return getCurrentLanguage() === LANG_CHINESE;
    },
    groupedResults() {
      const q = this.query.trim().toLowerCase();
      const groups = [];

      const navMatches = (this.navItems || [])
        .map((item) => ({
          id: "nav:" + item.name,
          icon: item.key,
          title: tt("nav." + item.name),
          subtitle: tt("subtitle." + item.name),
          badge: this.isZh ? "页面" : "Page",
          run: () => this.$router.push({ name: item.name }),
        }))
        .filter((x) => !q || x.title.toLowerCase().includes(q) || x.subtitle.toLowerCase().includes(q) || x.id.toLowerCase().includes(q));
      if (navMatches.length) groups.push({ title: this.isZh ? "导航" : "Navigation", items: navMatches.slice(0, 8) });

      const containers = (store.containers || [])
        .filter((c) => !q || (c.name || c.fullName || "").toLowerCase().includes(q) || (c.image || "").toLowerCase().includes(q))
        .slice(0, 5)
        .map((c) => ({
          id: "ctr:" + c.id,
          icon: "containers",
          title: c.name || c.fullName,
          subtitle: `${c.image || ""} · ${c.state || ""}`,
          badge: c.state === "running" ? tt("containers.up") : tt("containers.stopped"),
          run: () => {
            store.search = c.name || c.fullName || "";
            this.$router.push({ name: "containers" });
          },
        }));
      if (containers.length) groups.push({ title: tt("nav.containers"), items: containers });

      const images = (store.images || [])
        .filter((img) => !q || (img.name || "").toLowerCase().includes(q) || (img.dockerRef || "").toLowerCase().includes(q))
        .slice(0, 4)
        .map((img) => ({
          id: "img:" + img.id,
          icon: "images",
          title: img.name,
          subtitle: img.dockerRef || "",
          badge: tt("nav.images"),
          run: () => this.$router.push({ name: "images" }),
        }));
      if (images.length && q) groups.push({ title: tt("nav.images"), items: images });

      const actions = [
        {
          id: "act:theme",
          icon: store.isDark ? "sun" : "moon",
          title: tt("shell.themeToggle", { next: tt("theme." + (store.isDark ? "light" : "dark")) }),
          subtitle: this.isZh ? "立即切换明暗外观" : "Toggle light / dark appearance",
          badge: this.isZh ? "操作" : "Action",
          run: () => setTheme(store.isDark ? "light" : "dark"),
        },
        {
          id: "act:refresh",
          icon: "repeat",
          title: tt("action.refresh"),
          subtitle: this.isZh ? "刷新当前页面与全局状态" : "Refresh current view and workspace data",
          badge: this.isZh ? "操作" : "Action",
          run: () => this.$emit("refresh"),
        },
      ];
      if (isAdmin()) {
        actions.push({
          id: "act:settings",
          icon: "settings",
          title: tt("nav.settings"),
          subtitle: tt("subtitle.settings"),
          badge: this.isZh ? "系统" : "Admin",
          run: () => this.$router.push({ name: "settings" }),
        });
      }
      const actMatches = actions.filter((a) => !q || a.title.toLowerCase().includes(q) || a.subtitle.toLowerCase().includes(q));
      if (actMatches.length) groups.push({ title: this.isZh ? "快捷操作" : "Quick Actions", items: actMatches });

      return groups;
    },
    flatResults() {
      return this.groupedResults.flatMap((g) => g.items);
    },
  },
  watch: {
    visible(v) {
      if (v) {
        this.query = "";
        this.activeIndex = 0;
      }
    },
    query() {
      this.activeIndex = 0;
    },
  },
  methods: {
    focusInput() {
      this.$nextTick(() => this.$refs.input?.focus());
    },
    move(delta) {
      const len = this.flatResults.length;
      if (!len) return;
      this.activeIndex = (this.activeIndex + delta + len) % len;
      this.$nextTick(() => {
        this.$refs.list?.querySelector(".cmd-item.active")?.scrollIntoView({ block: "nearest" });
      });
    },
    runSelected() {
      const item = this.flatResults[this.activeIndex];
      if (item) this.execute(item);
    },
    execute(item) {
      this.$emit("update:visible", false);
      item.run();
    },
  },
};
</script>

<style scoped>
.cmd-wrap {
  display: flex;
  flex-direction: column;
}
.cmd-search {
  display: flex;
  align-items: center;
  gap: 10px;
  padding: 12px 16px;
  border-bottom: 1px solid var(--line);
}
.cmd-search-ico {
  color: var(--muted);
  font-size: 16px;
}
.cmd-input {
  flex: 1;
  border: none;
  outline: none;
  background: transparent;
  color: var(--ink);
  font-size: 14px;
  font-family: inherit;
}
.cmd-input::placeholder {
  color: var(--muted);
}
.cmd-kbd {
  font-size: 11px;
  font-family: ui-monospace, SFMono-Regular, Menlo, monospace;
  padding: 2px 6px;
  border-radius: 5px;
  background: var(--surface-subtle);
  border: 1px solid var(--line);
  color: var(--muted);
}
.cmd-list {
  max-height: 360px;
  overflow-y: auto;
  padding: 8px;
}
.cmd-empty {
  padding: 28px 16px;
  text-align: center;
  color: var(--muted);
  font-size: 13px;
}
.cmd-group-title {
  font-size: 11px;
  font-weight: 600;
  color: var(--muted);
  padding: 4px 10px 4px;
  text-transform: uppercase;
  letter-spacing: 0.04em;
}
.cmd-group-title.mt-2 { margin-top: 6px; }
.cmd-item {
  width: 100%;
  display: flex;
  align-items: center;
  gap: 10px;
  padding: 8px 10px;
  border: none;
  border-radius: var(--radius-ctrl);
  background: transparent;
  color: var(--ink);
  cursor: pointer;
  text-align: left;
  font: inherit;
  transition: background-color var(--dur-1) var(--ease-out);
}
.cmd-item.active {
  background: var(--brand-tint);
  color: var(--brand);
}
.cmd-item-ico {
  display: flex;
  color: var(--muted);
  flex-shrink: 0;
}
.cmd-item.active .cmd-item-ico {
  color: var(--brand);
}
.cmd-item-main {
  flex: 1;
  min-width: 0;
  display: flex;
  flex-direction: column;
}
.cmd-item-title {
  font-size: 13.5px;
  font-weight: 600;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.cmd-item-sub {
  font-size: 12px;
  color: var(--muted);
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.cmd-item-badge {
  font-size: 11px;
  color: var(--muted);
  background: var(--surface-subtle);
  padding: 2px 7px;
  border-radius: 999px;
  flex-shrink: 0;
}
.cmd-foot {
  display: flex;
  gap: 16px;
  padding: 8px 16px;
  border-top: 1px solid var(--line);
  background: var(--surface-subtle);
  font-size: 11.5px;
  color: var(--muted);
}
.cmd-foot kbd {
  font-family: ui-monospace, SFMono-Regular, Menlo, monospace;
  font-size: 10.5px;
  padding: 1px 5px;
  border-radius: 4px;
  background: var(--card);
  border: 1px solid var(--line);
  margin-right: 4px;
}
</style>
<style>
.cmd-dialog .el-dialog__header { display: none; }
.cmd-dialog .el-dialog__body { padding: 0; overflow: hidden; }
</style>
