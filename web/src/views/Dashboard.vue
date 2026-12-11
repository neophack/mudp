<template>
  <div v-if="d" class="stack">
    <p v-if="!admin" class="hint dash-scope">{{ tt("dash.scopeMine") }}</p>

    <!-- Pending approval banner + Admin Quick Actions -->
    <section v-if="admin && pendingUsersCount > 0" class="card pending-alert">
      <div class="pending-alert-body">
        <el-tag type="warning" size="small">{{ pendingUsersCount }}</el-tag>
        <span>{{ tt("dash.pendingUsersAlert", { n: pendingUsersCount }) }}</span>
      </div>
      <el-button type="warning" size="small" plain @click="$router.push({ name: 'users' })">{{ tt("users.approve") }} →</el-button>
    </section>

    <section v-if="admin" class="quick-actions-bar">
      <el-button size="small" type="primary" icon="Plus" @click="$router.push({ name: 'containers', query: { new: '1' } })">{{ tt("action.newContainer").replace(/^\+\s*/, "") }}</el-button>
      <el-button size="small" icon="Download" @click="$router.push({ name: 'images', query: { pull: '1' } })">{{ tt("images.pull") }}</el-button>
      <el-button size="small" icon="Avatar" @click="$router.push({ name: 'users' })">{{ tt("nav.usersGroups") }}</el-button>
      <el-button size="small" icon="Warning" @click="$router.push({ name: 'errors' })">{{ tt("nav.errors") }}</el-button>
      <el-button size="small" icon="Monitor" @click="$router.push({ name: 'hardware' })">{{ tt("nav.hardware") }}</el-button>
    </section>

    <!-- Row 1: four interactive KPI StatCards -->
    <div class="tile-row">
      <stat-card
        icon="containers"
        tint="blue"
        :label="tt('nav.containers')"
        :value="sys.containers?.total ?? 0"
        :sub="tt('dash.running', { n: sys.containers?.running ?? 0 })"
        clickable
        @click="$router.push({ name: 'containers' })"
      />
      <stat-card
        icon="images"
        tint="purple"
        :label="tt('nav.images')"
        :value="sys.images?.count ?? 0"
        :sub="admin ? fmtMB(sys.images?.sizeMb) : tt('dash.inUse', { n: sys.images?.count ?? 0 })"
        clickable
        @click="$router.push({ name: 'images' })"
      />
      <stat-card
        icon="volumes"
        tint="orange"
        :label="tt('nav.volumes')"
        :value="sys.volumes?.count ?? 0"
        :sub="fmtMB(sys.volumes?.sizeMb)"
        clickable
        @click="$router.push({ name: 'volumes' })"
      />
      <stat-card
        icon="networks"
        tint="green"
        :label="tt('nav.networks')"
        :value="sys.networks ?? 0"
        :sub="admin ? tt('dash.managedSystem') : tt('dash.mineSystem')"
        clickable
        @click="$router.push({ name: 'networks' })"
      />
    </div>

    <!-- Version banner: platform information, admins only -->
    <section v-if="admin" class="card ver-banner" :class="{ 'ver-has-update': update && update.available }">
      <div class="ver-main">
        <div class="ver-row">
          <span class="mono ver-current">{{ s.me?.version || "dev" }}</span>
          <el-tag v-if="update && !update.error" size="small" :type="update.available ? 'warning' : 'success'">
            {{ update.available ? tt("dash.updateAvailable") : tt("dash.upToDate") }}
          </el-tag>
          <span class="hint">{{ tt("dash.latestVersion") }}: <span class="mono" :class="{ hint: !update || update.error }">{{ latestText }}</span></span>
        </div>
        <div v-if="downloadLinks.length" class="dl-links">
          <template v-for="(dl, idx) in downloadLinks" :key="dl.label">
            <span v-if="idx"> · </span>
            <a :href="dl.url" download>{{ dl.label }}</a>
          </template>
        </div>
      </div>
      <div class="ver-actions">
        <el-button size="small" :loading="rechecking" @click="fillVersion(true)">{{ rechecking ? tt("dash.checking") : tt("dash.recheck") }}</el-button>
        <el-button v-if="update && update.available" type="primary" size="small" :disabled="isUpgrading()" @click="openUpgrade(update)">
          {{ isUpgrading() ? tt("upgrade.busy") : tt("dash.upgrade") }}
        </el-button>
      </div>
    </section>

    <div class="dash-grid">
      <!-- Host environment (admin only) -->
      <section v-if="admin" class="card s8">
        <div class="card-head">
          <h2>{{ tt("dash.environment") }}</h2>
          <el-tag size="small" :type="healthy ? 'success' : 'danger'">
            <span class="tag-dot"></span>{{ healthy ? tt("dash.healthy") : tt("dash.unreachable") }}
          </el-tag>
        </div>
        <div class="env-grid">
          <div class="env-item"><span>{{ tt("hardware.host") }}</span><b>{{ sys.name || "—" }}</b></div>
          <div class="env-item"><span>{{ tt("dash.lanIp") }}</span><b class="mono">{{ (sys.lanIps || []).join(", ") || "—" }}</b></div>
          <div class="env-item"><span>{{ tt("dash.publicIp") }}</span><b class="mono">{{ sys.publicIp || "—" }}</b></div>
          <div class="env-item"><span>OS</span><b>{{ [sys.osType, sys.osVersion].filter(Boolean).join(" ") || "—" }}</b></div>
          <div class="env-item"><span>Kernel</span><b class="mono">{{ sys.kernel || "—" }}</b></div>
          <div class="env-item"><span>{{ tt("dash.arch") }}</span><b>{{ sys.arch || "—" }}</b></div>
          <div class="env-item"><span>CPUs</span><b class="tabular">{{ sys.cpus ?? "—" }}</b></div>
          <div class="env-item"><span>{{ tt("hardware.memory") }}</span><b class="tabular">{{ sys.memoryGb ? `${sys.memoryGb} GB` : "—" }}</b></div>
          <div class="env-item"><span>Docker</span><b class="mono">{{ sys.dockerVersion || "—" }}</b></div>
          <div class="env-item"><span>{{ tt("hardware.colStorageDriver") }}</span><b>{{ sys.storageDriver || "—" }}</b></div>
          <div class="env-item env-item-wide"><span>{{ tt("dash.agent") }}</span><b class="mono">{{ sys.agentGoRuntime || "—" }} · {{ sys.agentCpu ?? "—" }} CPU · {{ fmtMB(sys.agentMemMb) }} mem</b></div>
        </div>
      </section>

      <!-- Containers donut -->
      <section class="card" :class="donutSpan">
        <div class="card-head"><h2>{{ tt("dash.containers") }}</h2></div>
        <div class="card-body chart-row">
          <div class="donut-wrap">
            <e-chart :option="donutOption" height="176px" width="176px" />
            <div class="donut-center">
              <strong class="tabular">{{ sys.containers?.total ?? 0 }}</strong>
              <span>{{ tt("dash.total") }}</span>
            </div>
          </div>
          <ul class="legend">
            <li><span class="swatch" style="background: var(--ok)"></span><span class="leg-lbl">{{ tt("containers.filterRunning") }}</span><strong class="tabular">{{ sys.containers?.running || 0 }}</strong></li>
            <li><span class="swatch" style="background: var(--warn)"></span><span class="leg-lbl">{{ tt("containers.filterPaused") }}</span><strong class="tabular">{{ sys.containers?.paused || 0 }}</strong></li>
            <li><span class="swatch" style="background: var(--muted)"></span><span class="leg-lbl">{{ tt("containers.filterStopped") }}</span><strong class="tabular">{{ sys.containers?.stopped || 0 }}</strong></li>
            <li v-if="(sys.containers?.unhealthy || 0) > 0"><span class="swatch" style="background: var(--danger)"></span><span class="leg-lbl">{{ tt("containers.filterUnhealthy") }}</span><strong class="tabular">{{ sys.containers.unhealthy }}</strong></li>
          </ul>
        </div>
      </section>

      <!-- My Workspace -->
      <section class="card" :class="workspaceSpan">
        <div class="card-head"><h2>{{ tt("dash.myWorkspace") }}</h2></div>
        <div class="card-body">
          <div class="kv"><span>{{ tt("nav.containers") }}</span><strong class="tabular">{{ used }}{{ mine.cap ? ` / ${mine.cap}` : "" }}</strong></div>
          <div v-if="mine.cap > 0" class="bar"><div class="bar-fill" :class="quotaBarTone" :style="{ transform: 'scaleX(' + quotaPct / 100 + ')' }"></div></div>
          <div class="kv-row">
            <div class="kv-well"><span>{{ tt("containers.filterRunning") }}</span><strong class="tabular">{{ mine.running ?? 0 }}</strong></div>
            <div class="kv-well"><span>{{ tt("hardware.memory") }}</span><strong class="tabular">{{ fmtMB(mine.memoryMb) }}</strong></div>
            <div class="kv-well"><span>{{ tt("common.disk") }}</span><strong class="tabular">{{ fmtMB(mine.diskMb) }}</strong></div>
          </div>
          <div class="client-ip-block">
            <div class="kv">
              <span>{{ tt("dash.yourIp") }}</span>
              <span class="client-ip-main">
                <strong class="mono" :class="{ hint: !clientIp }">{{ clientIp || tt("dash.detecting") }}</strong>
                <span v-if="clientGeo" class="client-loc">
                  {{ clientGeo.flag }} {{ clientGeo.place }}<template v-if="clientGeo.isp"> · {{ clientGeo.isp }}</template>
                  <el-tag v-if="clientGeo.isProxy" size="small" type="warning" style="margin-left: 4px">{{ tt("dash.vpnProxy") }}</el-tag>
                </span>
              </span>
            </div>
            <div class="kv"><span>{{ tt("dash.yourLan") }}</span><strong class="mono" :class="{ hint: !clientLan }">{{ clientLan || tt("dash.detecting") }}</strong></div>
          </div>
        </div>
      </section>

      <!-- Feishu SSO Profile -->
      <section v-if="feishuUser" class="card" :class="feishuSpan">
        <div class="card-head">
          <h2>{{ tt("dash.feishuProfile") }}</h2>
          <el-tag size="small" type="success">{{ tt("dash.feishuLoginMethod") }}</el-tag>
        </div>
        <div class="card-body feishu-card-body">
          <div class="feishu-header">
            <div class="feishu-avatar">{{ userInitial }}</div>
            <div class="feishu-title">
              <div class="feishu-name ellipsis" :title="user.displayName || user.username">{{ user.displayName || user.username || "—" }}</div>
              <div class="feishu-handle mono ellipsis" :title="user.feishuOpenId">{{ user.feishuOpenId || "—" }}</div>
            </div>
          </div>
          <dl class="detail feishu-detail">
            <dt>{{ tt("dash.feishuTenant") }}</dt><dd>{{ user.feishuTenantName || user.feishuTenantKey || "—" }}</dd>
            <dt>{{ tt("dash.feishuLastLogin") }}</dt><dd>{{ user.lastLoginAt || "—" }}</dd>
          </dl>
        </div>
      </section>

      <!-- Top Users (Admin) -->
      <section v-if="admin" class="card" :class="feishuUser ? 's12' : 's8'">
        <div class="card-head">
          <h2>{{ tt("dash.topUsers") }}</h2>
          <el-button link size="small" @click="$router.push({ name: 'usage' })">{{ tt("nav.usage") }} →</el-button>
        </div>
        <el-table :data="topUsers" size="small" empty-text="—">
          <el-table-column :label="tt('common.user')">
            <template #default="{ row }"><span class="primary-line" :title="row.displayName || row.username">{{ row.displayName || row.username }}</span></template>
          </el-table-column>
          <el-table-column prop="containers" :label="tt('common.containers')" width="100" />
          <el-table-column :label="tt('hardware.memory')" width="100">
            <template #default="{ row }">{{ fmtMB(row.memoryMb) }}</template>
          </el-table-column>
          <el-table-column :label="tt('common.disk')" width="100">
            <template #default="{ row }">{{ fmtMB(row.diskMb) }}</template>
          </el-table-column>
          <el-table-column :label="tt('common.gpu')">
            <template #default="{ row }"><span class="secondary-line">{{ row.gpu && row.gpu !== 'none' ? row.gpu : "—" }}</span></template>
          </el-table-column>
        </el-table>
      </section>

      <!-- My Containers (Regular User) -->
      <section v-else class="card s12">
        <div class="card-head">
          <h2>{{ tt("dash.myContainers") }}</h2>
          <el-button link size="small" @click="$router.push({ name: 'containers' })">{{ tt("nav.containers") }} →</el-button>
        </div>
        <div class="card-body">
          <ul class="mini-list cols">
            <li v-for="c in myContainers" :key="c.id">
              <el-tag size="small" :type="stateTag(c.state)">{{ stateLabel(c.state) }}</el-tag>
              <span class="primary-line" :title="c.name || c.fullName">{{ c.name || c.fullName }}</span>
              <span class="secondary-line" :title="c.image">{{ c.image || "" }}</span>
            </li>
            <li v-if="!myContainers.length" class="hint">{{ tt("dash.noContainers") }}</li>
          </ul>
        </div>
      </section>

      <!-- Recent Activity (Admin) -->
      <section v-if="admin" class="card s12">
        <div class="card-head">
          <h2>{{ tt("dash.recentActivity") }}</h2>
          <el-button link size="small" @click="$router.push({ name: 'audit' })">{{ tt("nav.audit") }} →</el-button>
        </div>
        <div class="card-body">
          <ul class="mini-list activity">
            <li v-for="(e, i) in recentActivity" :key="i">
              <span class="activity-dot" aria-hidden="true"></span>
              <span class="audit-actor ellipsis" :title="e.actor">{{ e.actor }}</span>
              <el-tag size="small" type="info">{{ e.action }}</el-tag>
              <span class="audit-target mono" :title="e.target">{{ e.target }}</span>
              <span class="audit-time tabular">{{ relTime(e.createdAt) }}</span>
            </li>
            <li v-if="!recentActivity.length" class="hint">{{ tt("dash.noActivity") }}</li>
          </ul>
        </div>
      </section>
    </div>
  </div>
  <div v-else-if="s.sectionErrors.dashboard" class="card">
    <div class="error-box">
      <span>✗ {{ tt("common.loadFailed") }}</span>
      <el-button size="small" @click="retryDashboard">{{ tt("common.retry") }}</el-button>
    </div>
  </div>
  <div v-else class="card"><el-skeleton :rows="5" animated /></div>
</template>

<script>
import { api } from "@/api";
import { store, isAdmin, refreshSection } from "@/store";
import { tt } from "@/i18n";
import { openUpgrade, isUpgrading } from "@/upgrade";
import { tickBlocked } from "@/refresh";
import { fmtMB, countryCodeFlag } from "@/utils/format";
import { detectClientIP, readIPCache, isCacheFresh } from "@/lib/publicip.js";
import EChart from "@/components/EChart.vue";
import StatCard from "@/components/ui/StatCard.vue";

function donutOptionFor(c, dark) {
  const muted = dark ? "#6b7280" : "#9ca3af";
  const borderColor = dark ? "#161922" : "#ffffff";
  const data = [
    { name: tt("containers.filterRunning"), value: c.running || 0, itemStyle: { color: "#10b981" } },
    { name: tt("containers.filterPaused"), value: c.paused || 0, itemStyle: { color: "#f59e0b" } },
    { name: tt("containers.filterStopped"), value: c.stopped || 0, itemStyle: { color: muted } },
  ];
  if ((c.unhealthy || 0) > 0) data.push({ name: tt("containers.filterUnhealthy"), value: c.unhealthy, itemStyle: { color: "#ef4444" } });
  const total = data.reduce((sum, d) => sum + d.value, 0);
  if (total === 0) {
    return {
      tooltip: { show: false },
      series: [{
        type: "pie",
        radius: ["66%", "90%"],
        label: { show: false },
        silent: true,
        data: [{ value: 1, itemStyle: { color: dark ? "#272b36" : "#e5e7eb" } }],
      }],
    };
  }
  return {
    tooltip: { trigger: "item", formatter: "{b}: <b>{c}</b> ({d}%)" },
    series: [{
      type: "pie",
      radius: ["66%", "90%"],
      itemStyle: { borderRadius: 4, borderColor, borderWidth: 2 },
      avoidLabelOverlap: true,
      label: { show: false },
      data,
    }],
  };
}

export default {
  name: "Dashboard",
  components: { EChart, StatCard },
  data() {
    return {
      s: store,
      clientIp: "",
      clientLan: "",
      clientGeo: null,
      update: null,
      rechecking: false,
    };
  },
  computed: {
    d() { return store.dashboard; },
    sys() { return this.d?.system || {}; },
    mine() { return this.d?.mine || {}; },
    user() { return this.d?.user || {}; },
    admin() { return isAdmin(); },
    pendingUsersCount() {
      return (store.users || []).filter((u) => u.group === "pending").length;
    },
    feishuUser() { return !!(this.user.feishuOpenId && this.user.feishuOpenId !== ""); },
    userInitial() {
      const name = (this.user.displayName || this.user.username || "").trim();
      return name ? name[0].toUpperCase() : "?";
    },
    donutSpan() { return this.admin || this.feishuUser ? "s4" : "s6"; },
    workspaceSpan() { return this.admin ? (this.feishuUser ? "s6" : "s4") : this.feishuUser ? "s4" : "s6"; },
    feishuSpan() { return this.admin ? "s6" : "s4"; },
    healthy() { return !!this.sys.healthy; },
    used() { return this.mine.containers || 0; },
    quotaPct() {
      const cap = this.mine.cap || 0;
      return cap > 0 ? Math.min(100, Math.round((this.used / cap) * 100)) : 0;
    },
    quotaBarTone() {
      if (this.quotaPct >= 95) return "is-danger";
      if (this.quotaPct >= 80) return "is-warn";
      return "";
    },
    downloadLinks() {
      const dl = this.update?.downloads;
      if (!dl) return [];
      return [
        ["windows", "mudp-windows-amd64"],
        ["linux", "mudp-linux-amd64"],
        ["windows-arm64", "mudp-windows-arm64"],
        ["linux-arm64", "mudp-linux-arm64"],
      ].filter(([k]) => dl[k]).map(([k, label]) => ({ label, url: dl[k] }));
    },
    donutOption() {
      void store.lang;
      return donutOptionFor(this.sys.containers || {}, store.isDark);
    },
    topUsers() {
      return [...(this.d?.usage || [])]
        .sort((a, b) => (b.containers || 0) - (a.containers || 0))
        .slice(0, 6);
    },
    myContainers() {
      return (store.containers || []).slice(0, 6);
    },
    recentActivity() {
      return (store.audit || []).slice(0, 8);
    },
    latestText() {
      if (!this.update) return tt("dash.checking");
      if (this.update.error) return tt("dash.checkFailed");
      return this.update.latest || "—";
    },
  },
  mounted() {
    const cached = readIPCache();
    if (cached && isCacheFresh(cached)) {
      if (cached.public?.length) this.clientIp = cached.public.join(", ");
      if (cached.lan?.length) this.clientLan = cached.lan.join(", ");
    }
    this.probeClientIP();
    this.fillVersion(false);
    if (isAdmin()) {
      this.auditTimer = setInterval(() => {
        if (!tickBlocked()) refreshSection("audit").catch(() => {});
      }, 30000);
      refreshSection("audit").catch(() => {});
    }
  },
  beforeUnmount() {
    if (this.auditTimer) {
      clearInterval(this.auditTimer);
      this.auditTimer = null;
    }
  },
  methods: {
    tt,
    isUpgrading,
    openUpgrade,
    fmtMB,
    async retryDashboard() {
      delete store.sectionErrors.dashboard;
      await refreshSection("dashboard", "containers");
    },
    stateTag(state) {
      return state === "running" ? "success" : state === "paused" ? "warning" : "info";
    },
    stateLabel(state) {
      return state === "running" ? tt("containers.up") : state === "paused" ? tt("containers.paused") : tt("containers.stopped");
    },
    async probeClientIP() {
      let result;
      try {
        result = await detectClientIP(4000);
      } catch {
        result = { public: [], lan: [], geo: null, background: Promise.resolve(null) };
      }
      this.applyClientIP(result);
      if (result.background) {
        result.background.then((fresh) => {
          if (fresh) this.applyClientIP(fresh);
        }).catch(() => {});
      }
    },
    applyClientIP(result) {
      const pub = result.public || [];
      const lan = result.lan || [];
      if (pub.length) this.clientIp = pub.join(", ");
      else if (!this.clientIp) this.clientIp = tt("dash.detectFailed");
      if (lan.length) this.clientLan = lan.join(", ");
      else if (!this.clientLan) this.clientLan = "—";
      if (result.geo) {
        this.renderClientLocation(result.geo);
      } else if (pub.length) {
        api(`/api/geo?ip=${encodeURIComponent(pub[0])}`)
          .then((g) => this.renderClientLocation(g))
          .catch(() => {});
      }
    },
    renderClientLocation(geo) {
      if (!geo || (!geo.city && !geo.country)) {
        this.clientGeo = null;
        return;
      }
      this.clientGeo = {
        flag: countryCodeFlag(geo.countryCode),
        place: [geo.city, geo.country].filter(Boolean).join(", ") || "—",
        isp: geo.isp || "",
        isProxy: !!(geo.proxy || geo.hosting),
      };
    },
    async fillVersion(refresh) {
      if (!isAdmin()) return;
      if (refresh) this.rechecking = true;
      const url = refresh ? "/api/update/check?refresh=1" : "/api/update/check";
      const res = await api(url).catch(() => null);
      this.rechecking = false;
      if (!res) return;
      this.update = res;
      if (refresh) {
        import("element-plus").then(({ ElMessage }) => ElMessage.success(tt("dash.rechecked")));
      }
    },
    relTime(iso) {
      if (!iso) return "";
      const t = new Date(iso).getTime();
      if (isNaN(t)) return iso;
      const s = Math.round((Date.now() - t) / 1000);
      if (s < 60) return tt("dash.sAgo", { n: s });
      if (s < 3600) return tt("dash.minAgo", { n: Math.round(s / 60) });
      if (s < 86400) return tt("dash.hAgo", { n: Math.round(s / 3600) });
      return tt("dash.dAgo", { n: Math.round(s / 86400) });
    },
  },
};
</script>

<style scoped>
.dash-grid { display: grid; grid-template-columns: repeat(12, minmax(0, 1fr)); gap: var(--gap); }
.pending-alert { display: flex; align-items: center; justify-content: space-between; gap: 12px; border-color: var(--warn-line); background: var(--warn-bg); padding: 10px 16px; }
.pending-alert-body { display: flex; align-items: center; gap: 10px; font-size: 13px; font-weight: 500; }
.quick-actions-bar { display: flex; align-items: center; gap: 8px; flex-wrap: wrap; }
.dash-grid > .s4 { grid-column: span 4; }
.dash-grid > .s6 { grid-column: span 6; }
.dash-grid > .s8 { grid-column: span 8; }
.dash-grid > .s12 { grid-column: span 12; }

.ver-banner { display: flex; align-items: center; gap: 14px; flex-wrap: wrap; }
.ver-has-update { border-color: var(--warn-line); background: var(--warn-bg); }
.ver-main { flex: 1; min-width: 0; display: flex; flex-direction: column; gap: 6px; }
.ver-row { display: flex; align-items: center; gap: 10px; flex-wrap: wrap; }
.ver-current { font-size: 15px; font-weight: 700; }
.ver-actions { display: flex; gap: 8px; flex-shrink: 0; }
.dl-links { font-size: 12px; color: var(--muted); }
.dl-links a { color: var(--brand); text-decoration: none; }
.dl-links a:hover { text-decoration: underline; }

.env-grid { display: grid; grid-template-columns: repeat(auto-fit, minmax(150px, 1fr)); gap: 10px; }
.env-item { min-width: 0; display: flex; flex-direction: column; gap: 3px; padding: 10px 12px; background: var(--surface-subtle); border-radius: var(--radius-ctrl); }
.env-item span { font-size: 11.5px; color: var(--muted); }
.env-item b { font-size: 13px; font-weight: 600; word-break: break-word; }
.env-item-wide { grid-column: 1 / -1; }

.tag-dot { display: inline-block; width: 6px; height: 6px; border-radius: 50%; background: currentColor; margin-right: 4px; }
dl.detail { display: grid; grid-template-columns: max-content 1fr; gap: 6px 16px; margin: 0; font-size: 13px; }
dl.detail dt { color: var(--muted); }
dl.detail dd { margin: 0; word-break: break-word; }
.chart-row { display: flex; align-items: center; gap: 20px; }
.donut-wrap { position: relative; width: 176px; height: 176px; flex-shrink: 0; }
.donut-center { position: absolute; inset: 0; display: flex; flex-direction: column; align-items: center; justify-content: center; pointer-events: none; }
.donut-center strong { font-size: 24px; font-weight: 750; line-height: 1.1; }
.donut-center span { font-size: 11.5px; color: var(--muted); }
.legend { list-style: none; margin: 0; padding: 0; flex: 1; display: flex; flex-direction: column; gap: 10px; font-size: 13px; }
.legend li { display: flex; align-items: center; gap: 8px; }
.legend .leg-lbl { flex: 1; color: var(--muted); }
.legend .swatch { width: 10px; height: 10px; border-radius: 3px; flex-shrink: 0; }
.kv { display: flex; justify-content: space-between; gap: 12px; font-size: 13px; }
.kv span:first-child { color: var(--muted); }
.bar { height: 7px; background: var(--surface-subtle); border-radius: 999px; overflow: hidden; margin: 8px 0 12px; }
.bar-fill { height: 100%; background: var(--brand); transform-origin: 0 50%; transition: transform 0.2s var(--ease-out); border-radius: 999px; }
.bar-fill.is-warn { background: var(--warn); }
.bar-fill.is-danger { background: var(--danger); }
.kv-row { display: grid; grid-template-columns: repeat(3, minmax(0, 1fr)); gap: 8px; }
.kv-well { background: var(--surface-subtle); border-radius: var(--radius-ctrl); padding: 8px 10px; display: flex; flex-direction: column; gap: 2px; }
.kv-well span { font-size: 11.5px; color: var(--muted); }
.kv-well strong { font-size: 14px; font-weight: 700; }
.client-ip-block { border-top: 1px solid var(--line); margin-top: 14px; padding-top: 10px; display: flex; flex-direction: column; gap: 8px; }
.client-ip-main { display: flex; flex-direction: column; align-items: flex-end; gap: 2px; text-align: right; }
.client-loc { font-size: 12px; color: var(--muted); }

.mini-list { list-style: none; margin: 0; padding: 0; font-size: 13px; }
.mini-list li { display: flex; align-items: center; gap: 10px; flex-wrap: wrap; padding: 9px 0; }
.mini-list li + li { border-top: 1px solid var(--line); }
.mini-list.cols { display: grid; grid-template-columns: repeat(auto-fill, minmax(340px, 1fr)); column-gap: 28px; }
.mini-list.cols li { border-top: 0; border-bottom: 1px solid var(--line); }
.activity-dot { width: 7px; height: 7px; border-radius: 50%; background: var(--brand); flex-shrink: 0; }
.audit-actor { font-weight: 600; }
.audit-target { color: var(--muted); overflow: hidden; text-overflow: ellipsis; white-space: nowrap; max-width: 360px; }
.audit-time { margin-left: auto; color: var(--muted); white-space: nowrap; font-size: 12px; }
.feishu-header { display: flex; gap: 14px; align-items: center; margin-bottom: 12px; }
.feishu-avatar {
  width: 46px;
  height: 46px;
  border-radius: 50%;
  flex-shrink: 0;
  background: var(--brand-tint);
  color: var(--brand);
  font-size: 18px;
  font-weight: 650;
  display: flex;
  align-items: center;
  justify-content: center;
}
.feishu-name { font-weight: 650; }
.feishu-handle { color: var(--muted); font-size: 12.5px; }
@media (max-width: 1100px) {
  .dash-grid > * { grid-column: 1 / -1; }
}
@media (max-width: 640px) {
  .chart-row { flex-direction: column; align-items: stretch; }
  .donut-wrap { margin: 0 auto; }
  .kv-row { grid-template-columns: 1fr; }
}
</style>
