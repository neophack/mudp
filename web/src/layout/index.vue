<template>
  <section class="shell" :class="{ 'sidebar-collapsed': collapsed }">
    <aside class="shell-aside" :class="{ collapsed }">
      <div class="brand">
        <div class="brand-logo" aria-hidden="true">
          <img src="/mudp.png" alt="" draggable="false" />
        </div>
        <span v-show="!collapsed" class="brand-text">{{ siteName || "MUDP" }}</span>
        <button class="sidebar-toggle" :title="collapsed ? tt('shell.expandSidebar') : tt('shell.collapseSidebar')" aria-label="Toggle sidebar" @click="toggleCollapse">
          <v-icon :name="collapsed ? 'expand' : 'collapse'" :size="16" />
        </button>
      </div>
      <nav class="shell-nav">
        <template v-for="(group, gi) in menuGroups" :key="group.key">
          <div v-if="!collapsed" class="nav-group-label">{{ tt("nav." + group.key) }}</div>
          <div v-else-if="gi > 0" class="nav-group-divider" aria-hidden="true"></div>
          <button
            v-for="item in group.items"
            :key="item.name"
            class="nav-item"
            :class="{ active: $route.name === item.name }"
            :data-tab="item.key"
            :title="tt('nav.' + item.name)"
            @click="navigate(item)"
          >
            <span class="ico"><v-icon :name="item.key" :size="17" /></span>
            <span v-show="!collapsed" class="nav-label">{{ tt("nav." + item.name) }}</span>
          </button>
        </template>
      </nav>
      <div class="profile">
        <span class="profile-avatar" :title="roleLine ? userName + ' (' + roleLine + ')' : userName">{{ userInitial }}</span>
        <div v-if="!collapsed" class="profile-info">
          <strong :title="userName">{{ userName }}</strong>
          <span v-if="roleLine" :title="roleLine">{{ roleLine }}</span>
        </div>
        <button class="profile-logout" :title="tt('user.logout')" :aria-label="tt('user.logout')" @click="logout">
          <v-icon name="logout" :size="16" />
        </button>
      </div>
    </aside>

    <section class="work">
      <header class="work-header">
        <button class="mobile-nav-toggle" :aria-label="tt('nav.toggleMenu')" @click="drawer = true">
          <v-icon name="menu" />
        </button>
        <div class="titles">
          <h1>{{ pageTitle }}</h1>
          <p>{{ pageSubtitle }}</p>
        </div>
        <div class="head-actions">
          <button type="button" class="cmd-trigger" :title="isZh ? '快速跳转 (⌘K)' : 'Quick jump (⌘K)'" @click="cmdVisible = true">
            <el-icon><Search /></el-icon>
            <span class="cmd-trigger-label">{{ tt("common.search") }}</span>
            <kbd>{{ shortcutLabel }}</kbd>
          </button>
          <button type="button" class="lang-pill-btn" :title="tt('settings.language')" @click="quickToggleLang">
            {{ isZh ? "EN" : "中" }}
          </button>
          <el-button class="icon-btn" :title="themeTitle" @click="toggleTheme">
            <v-icon :name="s.isDark ? 'sun' : 'moon'" :size="17" />
          </el-button>
          <el-badge :value="jobsCount" :hidden="!jobsCount" class="head-badge">
            <el-button class="icon-btn" :title="jobsTitle" @click="jobsVisible = true">
              <v-icon name="jobs" :size="17" />
            </el-button>
          </el-badge>
          <el-badge :value="bellCount" :hidden="!bellCount" class="head-badge">
            <el-button class="icon-btn" :title="tt('notif.title')" @click="bellVisible = true">
              <v-icon name="bell" :size="17" />
            </el-button>
          </el-badge>
          <el-button class="ghost-btn" size="small" :loading="refreshing" @click="refresh">
            <el-icon v-if="!refreshing" style="margin-right: 4px"><Refresh /></el-icon>{{ tt("action.refresh") }}
          </el-button>
        </div>
      </header>
      <div class="app-main">
        <router-view v-slot="{ Component }">
          <transition name="page" mode="out-in">
            <component :is="Component" :key="$route.fullPath" />
          </transition>
        </router-view>
      </div>
    </section>

    <el-drawer v-model="drawer" direction="ltr" size="280px" :with-header="false" class="mobile-nav-drawer">
      <div class="drawer-shell">
        <div class="drawer-head">
          <span class="drawer-avatar" aria-hidden="true">{{ userInitial }}</span>
          <div class="drawer-user">
            <strong :title="userName">{{ userName }}</strong>
            <span>{{ roleLine }}</span>
          </div>
        </div>
        <nav class="drawer-nav">
          <template v-for="group in menuGroups" :key="group.key">
            <div class="nav-group-label">{{ tt("nav." + group.key) }}</div>
            <button
              v-for="item in group.items"
              :key="item.name"
              class="nav-item"
              :class="{ active: $route.name === item.name }"
              :data-tab="item.key"
              @click="navigate(item)"
            >
              <span class="ico"><v-icon :name="item.key" :size="17" /></span>
              <span class="nav-label">{{ tt("nav." + item.name) }}</span>
            </button>
          </template>
        </nav>
        <div class="drawer-foot">
          <button class="drawer-logout" :title="tt('user.logout')" @click="logout">
            <v-icon name="logout" :size="16" /><span>{{ tt("user.logout") }}</span>
          </button>
        </div>
      </div>
    </el-drawer>

    <command-palette v-model:visible="cmdVisible" :nav-items="menuItems" @refresh="refresh" />
    <jobs-panel v-model:visible="jobsVisible" />
    <notifications-panel v-model:visible="bellVisible" />
  </section>
</template>

<script>
import { ElMessage } from "element-plus";
import { api } from "@/api";
import { store, refreshAll, isAdmin, setTheme, resetSession } from "@/store";
import { tt, errText, setLanguage } from "@/i18n";
import { getCurrentLanguage, LANG_CHINESE, LANG_ENGLISH } from "@/lib/i18n.js";
import { activeJobCount, stopJobsPolling } from "@/jobs";
import { refreshActiveRoute, forceRouteRefresh } from "@/refresh";
import VIcon from "@/components/VIcon.vue";
import CommandPalette from "@/components/ui/CommandPalette.vue";
import JobsPanel from "@/layout/JobsPanel.vue";
import NotificationsPanel from "@/layout/NotificationsPanel.vue";

const MENU_GROUPS = ["groupWorkspace", "groupResources", "groupSystem"];
const MENU = [
  { key: "dashboard", name: "dashboard", group: "groupWorkspace" },
  { key: "netdisk", name: "netdisk", group: "groupWorkspace" },
  { key: "containers", name: "containers", group: "groupWorkspace" },
  { key: "mcp", name: "mcp", group: "groupWorkspace" },
  { key: "processes", name: "processes", group: "groupWorkspace" },
  { key: "usage", name: "usage", group: "groupWorkspace" },
  { key: "images", name: "images", group: "groupResources" },
  { key: "volumes", name: "volumes", group: "groupResources" },
  { key: "networks", name: "networks", group: "groupResources" },
  { key: "forwards", name: "forwards", admin: true, group: "groupResources" },
  { key: "stacks", name: "stacks", flag: "stacksEnabled", group: "groupResources" },
  { key: "hardware", name: "hardware", group: "groupResources" },
  { key: "users", name: "users", admin: true, group: "groupSystem" },
  { key: "audit", name: "audit", admin: true, group: "groupSystem" },
  { key: "security", name: "security", admin: true, group: "groupSystem" },
  { key: "errors", name: "errors", admin: true, group: "groupSystem" },
  { key: "disks", name: "disks", admin: true, group: "groupSystem" },
  { key: "database", name: "database", admin: true, group: "groupSystem" },
  { key: "settings", name: "settings", group: "groupSystem" },
  { key: "help", name: "help", group: "groupSystem" },
];

export default {
  name: "Layout",
  components: { VIcon, CommandPalette, JobsPanel, NotificationsPanel },
  data() {
    return {
      s: store,
      drawer: false,
      cmdVisible: false,
      jobsVisible: false,
      bellVisible: false,
      refreshing: false,
    };
  },
  computed: {
    isZh() {
      void this.s.lang;
      return getCurrentLanguage() === LANG_CHINESE;
    },
    shortcutLabel() {
      return /Mac|iPhone|iPad/i.test(navigator.platform || "") ? "⌘K" : "Ctrl+K";
    },
    collapsed() {
      return this.s.sidebarCollapsed;
    },
    siteName() {
      return this.s.siteName;
    },
    menuItems() {
      const admin = isAdmin();
      return MENU.filter((item) => (admin || !item.admin) && (!item.flag || this.s.me?.[item.flag]));
    },
    menuGroups() {
      return MENU_GROUPS.map((group) => ({
        key: group,
        items: this.menuItems.filter((item) => item.group === group),
      })).filter((g) => g.items.length);
    },
    userName() {
      return this.s.me?.displayName || this.s.me?.username || "";
    },
    userInitial() {
      const name = this.userName.trim();
      return name ? name[0].toUpperCase() : "?";
    },
    roleLine() {
      const me = this.s.me;
      if (!me?.role) return "";
      return me.role + (me.group ? " · " + me.group : "");
    },
    pageTitle() {
      return tt("nav." + (this.$route.name || ""));
    },
    pageSubtitle() {
      return tt("subtitle." + (this.$route.name || ""));
    },
    jobsCount() {
      const n = activeJobCount();
      return n > 99 ? "99+" : n;
    },
    jobsTitle() {
      const n = activeJobCount();
      return n > 0 ? tt("jobs.nJobs", { n }) : tt("jobs.title");
    },
    bellCount() {
      const n = this.s.unreadCount || 0;
      return n > 99 ? "99+" : n;
    },
    themeTitle() {
      return tt("shell.themeToggle", { next: tt("theme." + (this.s.isDark ? "light" : "dark")) });
    },
  },
  mounted() {
    this._onKeyDown = (e) => {
      if ((e.metaKey || e.ctrlKey) && e.key.toLowerCase() === "k") {
        e.preventDefault();
        this.cmdVisible = !this.cmdVisible;
      }
    };
    this._onOpenCmd = () => { this.cmdVisible = true; };
    window.addEventListener("keydown", this._onKeyDown);
    window.addEventListener("mudp:open-cmd", this._onOpenCmd);
  },
  beforeUnmount() {
    window.removeEventListener("keydown", this._onKeyDown);
    window.removeEventListener("mudp:open-cmd", this._onOpenCmd);
  },
  methods: {
    tt,
    toggleTheme() {
      setTheme(this.s.isDark ? "light" : "dark");
    },
    async quickToggleLang() {
      const next = this.isZh ? LANG_ENGLISH : LANG_CHINESE;
      await setLanguage(next);
      ElMessage.success(tt("settings.languageChanged"));
    },
    async navigate(item) {
      this.drawer = false;
      if (this.$route.name !== item.name) {
        await this.$router.push({ name: item.name });
        refreshActiveRoute();
      }
    },
    toggleCollapse() {
      store.sidebarCollapsed = !store.sidebarCollapsed;
      localStorage.setItem("mudp:sidebar", store.sidebarCollapsed ? "collapsed" : "expanded");
    },
    async logout() {
      await api("/api/logout", { method: "POST" }).catch(() => {});
      stopJobsPolling();
      resetSession();
      this.$router.push("/login");
    },
    async refresh() {
      if (this.refreshing) return;
      this.refreshing = true;
      try {
        await Promise.all([refreshAll(), forceRouteRefresh()]);
        ElMessage.success(tt("toast.refreshed"));
      } catch (err) {
        ElMessage.error(errText(err));
      } finally {
        this.refreshing = false;
      }
    },
  },
};
</script>
