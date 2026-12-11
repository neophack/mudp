<template>
  <div class="stack">
    <div class="card">
      <el-tabs v-model="tab" class="page-tabs" @tab-change="onTab">
        <!-- Overview -->
        <el-tab-pane :label="tt('security.tabOverview')" name="overview">
          <div class="stack">
            <div class="tile-row">
              <stat-card icon="globe" tint="blue" :label="tt('security.totalVisits')" :value="stats.totalVisits ?? 0" />
              <stat-card icon="check-circle" tint="ok" :label="tt('security.successLogins')" :value="stats.loginSuccess ?? 0" />
              <stat-card icon="x-circle" tint="warn" :label="tt('security.failedAttempts')" :value="stats.loginFailed ?? 0" />
              <stat-card icon="shield" tint="purple" :label="tt('security.vpnProxy')" :value="stats.vpnProxy ?? 0" />
              <stat-card icon="errors" tint="danger" :label="tt('security.suspicious')" :value="stats.suspicious ?? 0" />
              <stat-card icon="hash" tint="indigo" :label="tt('security.uniqueIPs')" :value="stats.uniqueIPs ?? 0" />
            </div>

            <div class="sub-panel">
              <div class="card-head">
                <h2>{{ tt("security.accessMap") }}</h2>
                <span class="hint">{{ tt("security.accessMapHint") }}</span>
              </div>
              <world-map
                :points="points"
                mode="single"
                :legend-titles="[tt('security.legendAccess')]"
                :country-data="countryData"
                :tooltip-html="accessTooltip"
                height="440px"
              />
            </div>

            <div class="sec-cols">
              <div class="sub-panel">
                <div class="card-head"><h2>{{ tt("security.topCountries") }}</h2></div>
                <ul class="top-list">
                  <li v-for="(c, i) in stats.topCountries || []" :key="i">
                    <span class="flag">{{ flag(c.label) }}</span><span class="lbl">{{ c.label }}</span><span class="cnt tabular">{{ c.count }}</span>
                  </li>
                  <li v-if="!(stats.topCountries || []).length" class="hint">{{ tt("security.none") }}</li>
                </ul>
              </div>
              <div class="sub-panel">
                <div class="card-head"><h2>{{ tt("security.topIPs") }}</h2></div>
                <ul class="top-list">
                  <li v-for="(c, i) in stats.topIPs || []" :key="i">
                    <span class="lbl mono">{{ c.label }}</span><span class="cnt tabular">{{ c.count }}</span>
                  </li>
                  <li v-if="!(stats.topIPs || []).length" class="hint">{{ tt("security.none") }}</li>
                </ul>
              </div>
            </div>
          </div>
        </el-tab-pane>

        <!-- Access Logs -->
        <el-tab-pane :label="tt('security.tabLogs')" name="logs">
          <div class="toolbar">
            <el-select v-model="filter.event" clearable style="width: 150px" :placeholder="tt('security.allEvents')" @change="applyFilters">
              <el-option value="page_view" :label="tt('security.eventPageView')" />
              <el-option value="login_success" :label="tt('security.eventLoginSuccess')" />
              <el-option value="login_failed" :label="tt('security.eventLoginFailed')" />
            </el-select>
            <el-input v-model="filter.ip" clearable style="width: 145px" :placeholder="tt('security.filterIP')" @input="debouncedFilters" />
            <el-input v-model="filter.username" clearable style="width: 130px" :placeholder="tt('security.filterUser')" @input="debouncedFilters" />
            <el-input v-model="filter.q" clearable style="width: 160px" :placeholder="tt('security.search')" @input="debouncedFilters" />
            <el-checkbox v-model="filter.suspicious" @change="applyFilters">{{ tt("security.suspiciousOnly") }}</el-checkbox>
            <div class="spacer"></div>
            <el-button @click="exportCsv">{{ tt("security.exportCsv") }}</el-button>
          </div>
          <el-table :data="logs" size="small" :empty-text="tt('security.noLogs')" row-class-name="row-tappable" @row-click="openLogDetail">
            <el-table-column :label="tt('security.colTime')" width="165">
              <template #default="{ row }"><span class="secondary-line tabular">{{ fmtTime(row.createdAt) }}</span></template>
            </el-table-column>
            <el-table-column :label="tt('security.colEvent')" width="120">
              <template #default="{ row }">
                <el-tag size="small" :type="row.event === 'login_success' ? 'success' : row.event === 'login_failed' ? 'warning' : 'info'">
                  {{ eventLabel(row.event) }}
                </el-tag>
              </template>
            </el-table-column>
            <el-table-column :label="tt('security.colLocation')" min-width="150">
              <template #default="{ row }">
                <div class="ellipsis" :title="locOf(row)"><span class="flag">{{ flag(row.countryCode) }}</span> {{ locOf(row) }}</div>
                <div v-if="row.isp" class="secondary-line mono" :title="row.isp">{{ row.isp }}</div>
              </template>
            </el-table-column>
            <el-table-column :label="tt('security.colIP')" min-width="135">
              <template #default="{ row }">
                <span class="mono ellipsis" :title="row.ip">{{ row.ip || "—" }}</span>
                <div v-if="row.publicIP" class="secondary-line mono" :title="row.publicIP">{{ tt("security.publicIpShort") }} {{ row.publicIP }}</div>
                <div v-if="row.clientTimezone" class="secondary-line" :title="row.clientTimezone">{{ row.clientTimezone }}</div>
              </template>
            </el-table-column>
            <el-table-column :label="tt('security.colDevice')" min-width="150">
              <template #default="{ row }">
                <div class="ellipsis" :title="[row.browser, row.os, row.deviceType].filter(Boolean).join(' · ')">{{ [row.browser, row.os, row.deviceType].filter(Boolean).join(" · ") || "—" }}</div>
                <div v-if="[row.clientScreen, row.clientPlatform].filter(Boolean).length" class="secondary-line" :title="[row.clientScreen, row.clientPlatform].filter(Boolean).join(' · ')">{{ [row.clientScreen, row.clientPlatform].filter(Boolean).join(" · ") }}</div>
              </template>
            </el-table-column>
            <el-table-column :label="tt('security.colUser')" width="120">
              <template #default="{ row }">
                <div class="primary-line" :title="displayNameForUsername(row.username)">{{ displayNameForUsername(row.username) || "—" }}</div>
                <div v-if="row.failureReason" class="secondary-line" :title="row.failureReason">{{ row.failureReason }}</div>
              </template>
            </el-table-column>
            <el-table-column :label="tt('security.colFlags')" width="120">
              <template #default="{ row }">
                <el-tag v-if="row.isProxy || row.isHosting" size="small" type="warning">{{ row.proxyType || "vpn" }}</el-tag>
                <el-tag v-if="row.suspicious" size="small" type="danger">{{ row.suspicious }}</el-tag>
              </template>
            </el-table-column>
          </el-table>
          <div class="sec-pager">
            <span class="hint tabular">{{ pagerText }}</span>
            <el-button size="small" :disabled="page === 0" @click="page--; loadLogs()">‹</el-button>
            <el-button size="small" :disabled="!hasMore" @click="page++; loadLogs()">›</el-button>
          </div>
        </el-tab-pane>

        <!-- Settings -->
        <el-tab-pane :label="tt('security.tabSettings')" name="settings">
          <div class="sec-settings-wrap">
            <div class="sec-setting-list">
              <div class="sec-setting-row">
                <div class="sec-setting-main">
                  <div class="sec-setting-title">{{ tt("security.settingEnabled") }}</div>
                  <div class="hint">{{ tt("security.settingEnabledHint") }}</div>
                </div>
                <el-switch v-model="settings.enabled" />
              </div>
              <div class="sec-setting-row">
                <div class="sec-setting-main">
                  <div class="sec-setting-title">{{ tt("security.settingGeo") }}</div>
                  <div class="hint">{{ tt("security.settingGeoHint") }}</div>
                </div>
                <el-switch v-model="settings.geoipLookup" />
              </div>
              <div class="sec-setting-row">
                <div class="sec-setting-main">
                  <div class="sec-setting-title">{{ tt("security.settingVpn") }}</div>
                  <div class="hint">{{ tt("security.settingVpnHint") }}</div>
                </div>
                <el-switch v-model="settings.vpnDetect" />
              </div>
              <div class="sec-setting-row">
                <div class="sec-setting-main">
                  <div class="sec-setting-title">{{ tt("security.settingClient") }}</div>
                  <div class="hint">{{ tt("security.settingClientHint") }}</div>
                </div>
                <el-switch v-model="settings.collectClient" />
              </div>
              <div class="sec-setting-row">
                <div class="sec-setting-main">
                  <div class="sec-setting-title">{{ tt("security.settingRetention") }}</div>
                  <div class="hint">{{ tt("security.settingNote") }}</div>
                </div>
                <div class="sec-retention">
                  <el-input-number v-model="settings.retentionDays" :min="1" :max="3650" size="small" />
                  <span class="hint">{{ tt("security.days") }}</span>
                </div>
              </div>
            </div>

            <h3 class="sec-subhead">{{ tt("security.ipWorkerTitle") }}</h3>
            <el-form label-position="top">
              <el-form-item :label="tt('security.ipWorkerUrl')">
                <el-input v-model="settings.ipWorkerUrl" placeholder="https://your-worker.workers.dev" style="max-width: 440px" />
                <p class="hint" style="margin: 4px 0 0">{{ tt("security.ipWorkerUrlHint") }}</p>
              </el-form-item>
            </el-form>

            <div class="sec-deploy">
              <div class="sec-deploy-head">
                <span class="hint" style="flex: 1">{{ tt("security.ipWorkerDeployHint") }}</span>
                <el-button size="small" @click="toggleWorkerSource">{{ tt("security.ipWorkerViewCode") }}</el-button>
              </div>
              <div v-if="workerSource !== null" style="margin-top: 10px">
                <code-block :code="workerSource" title="Cloudflare Worker (worker.js)" max-height="240px" />
              </div>
            </div>

            <div class="sec-verify">
              <div class="sec-verify-head">
                <h3 class="sec-subhead" style="margin: 0">{{ tt("security.ipWorkerVerifyTitle") }}</h3>
                <el-button type="primary" size="small" @click="verifyAll">{{ tt("security.ipWorkerVerifyAll") }}</el-button>
              </div>
              <div class="sec-verify-row">
                <div class="sec-verify-label">
                  <strong>{{ tt("security.ipWorkerVerifyCfg") }}</strong>
                  <div class="hint">{{ tt("security.ipWorkerVerifyCfgHint") }}</div>
                </div>
                <div class="sec-verify-side">
                  <el-tag v-if="verify.cfg.state" size="small" :type="verify.cfg.state === 'ok' ? 'success' : verify.cfg.state === 'fail' ? 'danger' : 'info'">
                    {{ verifyMark(verify.cfg) }}
                  </el-tag>
                  <el-button size="small" @click="runVerifyConfig">{{ tt("security.ipWorkerVerifyRun") }}</el-button>
                </div>
              </div>
              <div class="sec-verify-row">
                <div class="sec-verify-label">
                  <strong>{{ tt("security.ipWorkerVerifyWho") }}</strong>
                  <div class="hint">{{ tt("security.ipWorkerVerifyWhoHint") }}</div>
                </div>
                <div class="sec-verify-side">
                  <el-tag v-if="verify.who.state" size="small" :type="verify.who.state === 'ok' ? 'success' : verify.who.state === 'fail' ? 'danger' : 'info'">
                    {{ verifyMark(verify.who) }}
                  </el-tag>
                  <el-button size="small" @click="runVerifyWhoami">{{ tt("security.ipWorkerVerifyRun") }}</el-button>
                </div>
              </div>
            </div>

            <el-button type="primary" style="margin-top: 16px" @click="saveSettings">{{ tt("common.save") }}</el-button>
          </div>
        </el-tab-pane>

        <!-- MCP Attack Radar -->
        <el-tab-pane :label="tt('mcp.tabMcp')" name="mcp">
          <div class="stack">
            <div class="tile-row">
              <stat-card icon="errors" tint="danger" :label="tt('mcp.totalAttacks')" :value="attackStats.totalAttacks" />
              <stat-card icon="hash" tint="indigo" :label="tt('mcp.uniqueIPs')" :value="attackStats.uniqueIPs" />
              <stat-card icon="activity" tint="warn" :label="tt('mcp.last24h')" :value="attackStats.last24h" />
            </div>

            <div v-if="(attackStats.topCountries || []).length || (attackStats.topIPs || []).length" class="mcp-top-buckets">
              <div v-if="(attackStats.topCountries || []).length">
                <div class="secondary-line">{{ tt("mcp.topCountries") }}</div>
                <div class="chip-row">
                  <span v-for="(c, i) in attackStats.topCountries" :key="'c' + i" class="chip">{{ c.label }} <b>{{ c.count }}</b></span>
                </div>
              </div>
              <div v-if="(attackStats.topIPs || []).length">
                <div class="secondary-line">{{ tt("mcp.topIPs") }}</div>
                <div class="chip-row">
                  <span v-for="(c, i) in attackStats.topIPs" :key="'i' + i" class="chip mono">{{ c.label }} <b>{{ c.count }}</b></span>
                </div>
              </div>
            </div>

            <div class="sub-panel">
              <div class="card-head">
                <div class="card-head-title">
                  <h2>{{ tt("mcp.mapTitle") }}</h2>
                  <p>{{ tt("mcp.mapDesc") }}</p>
                </div>
                <div class="mcp-map-legend">
                  <span class="mcp-legend-item"><i class="mcp-dot mcp-dot-green"></i>{{ tt("mcp.legendAccess") }}</span>
                  <span class="mcp-legend-item"><i class="mcp-dot mcp-dot-yellow"></i>{{ tt("mcp.legendAttackLow") }}</span>
                  <span class="mcp-legend-item"><i class="mcp-dot mcp-dot-red"></i>{{ tt("mcp.legendAttackHigh") }}</span>
                </div>
              </div>
              <world-map :points="mapPoints" mode="mcp" :legend-titles="[tt('security.legendOk'), tt('security.legendProbe'), tt('security.legendHeavy')]" :tooltip-html="attackTooltip" height="440px" />
            </div>

            <div>
              <div class="toolbar">
                <el-input v-model="attackSearch.ip" clearable style="width: 150px" :placeholder="tt('mcp.filterIP')" @input="debouncedAttacks" />
                <el-input v-model="attackSearch.q" clearable style="width: 190px" :placeholder="tt('mcp.filterKeyword')" @input="debouncedAttacks" />
                <el-select v-model="attackFilter.sourceKind" clearable style="width: 120px" :placeholder="tt('mcp.colSource')">
                  <el-option value="extranet" :label="tt('mcp.sourceExtranet')" />
                  <el-option value="intranet" :label="tt('mcp.sourceIntranet')" />
                </el-select>
                <el-select v-model="attackFilter.device" clearable style="width: 120px" :placeholder="tt('mcp.colDevice')">
                  <el-option value="desktop" :label="tt('mcp.deviceDesktop')" />
                  <el-option value="mobile" :label="tt('mcp.deviceMobile')" />
                  <el-option value="tablet" :label="tt('mcp.deviceTablet')" />
                  <el-option value="bot" :label="tt('mcp.deviceBot')" />
                </el-select>
                <span class="hint">{{ tt("mcp.geoFromCloudflare") }}</span>
                <div class="spacer"></div>
                <el-button @click="exportAttacks">{{ tt("mcp.exportAttacks") }}</el-button>
              </div>
              <el-table :data="filteredAttacks" size="small" :empty-text="tt('mcp.noAttacks')" row-class-name="row-tappable" @row-click="openAttackDetail">
                <el-table-column :label="tt('mcp.colAttackTime')" width="150">
                  <template #default="{ row }"><span class="secondary-line tabular">{{ formatDate(row.createdAt) }}</span></template>
                </el-table-column>
                <el-table-column :label="tt('mcp.colSource')" width="90">
                  <template #default="{ row }">
                    <el-tag v-if="row.sourceKind === 'extranet'" size="small">{{ tt("mcp.sourceExtranet") }}</el-tag>
                    <el-tag v-else-if="row.sourceKind === 'intranet'" size="small" type="warning">{{ tt("mcp.sourceIntranet") }}</el-tag>
                    <span v-else class="secondary-line">—</span>
                  </template>
                </el-table-column>
                <el-table-column :label="tt('mcp.colIP')" width="130">
                  <template #default="{ row }"><span class="mono">{{ row.ip || "—" }}</span></template>
                </el-table-column>
                <el-table-column :label="tt('mcp.colLocation')" min-width="140">
                  <template #default="{ row }">
                    <span v-if="row.countryCode || row.city || row.region || row.country">
                      <span class="flag">{{ flag(row.countryCode) }}</span>
                      <span class="primary-line">{{ [row.city, row.region].filter(Boolean).join(", ") || row.country || "" }}</span>
                      <div v-if="row.countryCode" class="secondary-line">{{ row.countryCode }}</div>
                    </span>
                    <span v-else class="secondary-line">—</span>
                  </template>
                </el-table-column>
                <el-table-column :label="tt('mcp.colIsp')" min-width="110">
                  <template #default="{ row }"><span class="secondary-line">{{ row.isp || "—" }}</span></template>
                </el-table-column>
                <el-table-column :label="tt('mcp.colTimezone')" min-width="120">
                  <template #default="{ row }"><span class="secondary-line">{{ row.timezone || "—" }}</span></template>
                </el-table-column>
                <el-table-column :label="tt('mcp.colDevice')" width="100">
                  <template #default="{ row }">
                    <el-tag v-if="row.device === 'desktop'" size="small">🖥 {{ tt("mcp.deviceDesktop") }}</el-tag>
                    <el-tag v-else-if="row.device === 'mobile'" size="small">📱 {{ tt("mcp.deviceMobile") }}</el-tag>
                    <el-tag v-else-if="row.device === 'tablet'" size="small">🔡 {{ tt("mcp.deviceTablet") }}</el-tag>
                    <el-tag v-else-if="row.device === 'bot'" size="small" type="warning">🤖 {{ tt("mcp.deviceBot") }}</el-tag>
                    <span v-else class="secondary-line">—</span>
                  </template>
                </el-table-column>
                <el-table-column :label="tt('mcp.colReason')" min-width="120">
                  <template #default="{ row }"><span class="secondary-line" :title="row.reason">{{ row.reason || "—" }}</span></template>
                </el-table-column>
                <el-table-column :label="tt('mcp.colPath')" min-width="110">
                  <template #default="{ row }"><span class="secondary-line mono" :title="row.path">{{ row.path || "—" }}</span></template>
                </el-table-column>
                <el-table-column :label="tt('mcp.colUA')" min-width="150">
                  <template #default="{ row }"><span class="secondary-line" :title="row.userAgent">{{ uaSummary(row) }}</span></template>
                </el-table-column>
              </el-table>
            </div>
          </div>
        </el-tab-pane>
      </el-tabs>
    </div>

    <el-dialog v-model="detailDialog.visible" :title="detailDialog.title" width="560px" append-to-body>
      <el-descriptions :column="1" border size="small">
        <el-descriptions-item v-for="item in detailDialog.rows" :key="item.label" :label="item.label">
          <span :class="{ mono: item.mono }" style="word-break: break-all">{{ item.value || "—" }}</span>
        </el-descriptions-item>
      </el-descriptions>
    </el-dialog>
  </div>
</template>

<script>
import { ElMessage } from "element-plus";
import { api } from "@/api";
import { store, displayNameForUsername } from "@/store";
import { tt, errText } from "@/i18n";
import { formatDate } from "@/lib/common.js";
import { countryCodeFlag, csvCell } from "@/utils/format";
import WorldMap from "@/components/WorldMap.vue";
import StatCard from "@/components/ui/StatCard.vue";
import CodeBlock from "@/components/ui/CodeBlock.vue";

function emptyStats() {
  return { totalAttacks: 0, uniqueIPs: 0, last24h: 0, topCountries: [], topIPs: [], hourlyTrend: [] };
}

export default {
  name: "Security",
  components: { WorldMap, StatCard, CodeBlock },
  data() {
    return {
      s: store,
      tab: "overview",
      stats: {},
      points: [],
      logs: [],
      filter: { event: "", ip: "", username: "", q: "", suspicious: false },
      page: 0,
      pageSize: 25,
      hasMore: false,
      settings: { enabled: true, geoipLookup: true, vpnDetect: true, collectClient: true, retentionDays: 90, ipWorkerUrl: "" },
      workerSource: null,
      verify: { cfg: { state: "", detail: "" }, who: { state: "", detail: "" } },
      attacks: [],
      attackStats: emptyStats(),
      mapPoints: [],
      attackSearch: { ip: "", q: "" },
      attackFilter: { sourceKind: "", device: "" },
      detailDialog: { visible: false, title: "", rows: [] },
    };
  },
  computed: {
    filteredAttacks() {
      return (this.attacks || []).filter((a) => {
        if (this.attackFilter.sourceKind && a.sourceKind !== this.attackFilter.sourceKind) return false;
        if (this.attackFilter.device && a.device !== this.attackFilter.device) return false;
        return true;
      });
    },
    countryData() {
      return (this.stats.topCountries || [])
        .filter((c) => c.label && c.label.length > 2)
        .map((c) => ({ name: c.label, value: c.count }));
    },
    pagerText() {
      const count = this.logs.length;
      if (!count) return tt("security.noLogs");
      const from = this.page * this.pageSize + 1;
      const to = this.page * this.pageSize + count;
      return `${from}-${to}`;
    },
  },
  async mounted() {
    this.onTab("overview");
  },
  beforeUnmount() {
    clearTimeout(this._filterTimer);
    clearTimeout(this._attackTimer);
  },
  methods: {
    tt,
    displayNameForUsername,
    formatDate,
    flag: countryCodeFlag,
    openLogDetail(row) {
      if (!row) return;
      this.detailDialog = {
        visible: true,
        title: tt("security.logsTitle"),
        rows: [
          { label: tt("security.colTime"), value: this.fmtTime(row.createdAt) },
          { label: tt("security.colEvent"), value: this.eventLabel(row.event) },
          { label: tt("security.colUser"), value: displayNameForUsername(row.username) || row.username || "—" },
          { label: tt("security.colIP"), value: row.ip, mono: true },
          { label: tt("security.publicIpShort"), value: row.publicIP, mono: true },
          { label: tt("security.colLocation"), value: [row.country, row.city, row.isp].filter(Boolean).join(" · ") },
          { label: tt("mcp.colTimezone"), value: row.clientTimezone },
          { label: tt("security.colDevice"), value: [row.browser, row.os, row.deviceType, row.clientScreen, row.clientPlatform].filter(Boolean).join(" · ") },
          { label: tt("security.colFlags"), value: [row.proxyType, row.suspicious, row.failureReason].filter(Boolean).join(" · ") },
        ],
      };
    },
    openAttackDetail(row) {
      if (!row) return;
      this.detailDialog = {
        visible: true,
        title: tt("mcp.attackList"),
        rows: [
          { label: tt("mcp.colAttackTime"), value: this.fmtTime(row.createdAt) },
          { label: tt("mcp.colSource"), value: row.sourceKind || "—" },
          { label: tt("mcp.colIP"), value: row.ip, mono: true },
          { label: tt("mcp.colLocation"), value: [row.country, row.region, row.city].filter(Boolean).join(", ") },
          { label: tt("mcp.colIsp"), value: row.isp },
          { label: tt("mcp.colTimezone"), value: row.timezone },
          { label: tt("mcp.colDevice"), value: [row.device, row.browser, row.os].filter(Boolean).join(" · ") },
          { label: tt("mcp.colReason"), value: row.reason },
          { label: tt("mcp.colPath"), value: row.path, mono: true },
          { label: tt("mcp.colUA"), value: row.userAgent, mono: true },
        ],
      };
    },
    onTab(tab) {
      if (tab === "overview") this.loadOverview();
      else if (tab === "logs") this.loadLogs();
      else if (tab === "settings") this.loadSettings();
      else if (tab === "mcp") this.loadMcp();
    },
    async loadOverview() {
      try {
        const [stats, points] = await Promise.all([
          api("/api/admin/access/stats"),
          api("/api/admin/access/geo?limit=500"),
        ]);
        this.stats = stats || {};
        this.points = points || [];
      } catch (err) {
        ElMessage.error(errText(err));
      }
    },
    accessTooltip(p) {
      return (
        `<strong>${p.label || p.city || tt("security.unknown")}</strong>` +
        `<br>${p.count} ${tt("security.visits")}` +
        (p.country ? `<br>${p.country}` : "")
      );
    },
    attackTooltip(p) {
      const kind = p.kind === "access" ? tt("mcp.legendAccess") : tt("mcp.legendAttack");
      return (
        `<strong>${p.label || p.city || tt("mcp.unknown")}</strong>` +
        `<br>${kind} · ${p.count} ${tt("mcp.events")}` +
        (p.country ? `<br>${p.country}` : "") +
        (p.ip ? `<br><span style="font-family:monospace">${p.ip}</span>` : "")
      );
    },
    eventLabel(event) {
      if (event === "login_success") return tt("security.eventLoginSuccess");
      if (event === "login_failed") return tt("security.eventLoginFailed");
      return tt("security.eventPageView");
    },
    locOf(e) {
      return [e.city, e.country].filter(Boolean).join(", ") || tt("security.unknown");
    },
    applyFilters() {
      this.page = 0;
      this.loadLogs();
    },
    debouncedFilters() {
      clearTimeout(this._filterTimer);
      this._filterTimer = setTimeout(() => this.applyFilters(), 300);
    },
    debouncedAttacks() {
      clearTimeout(this._attackTimer);
      this._attackTimer = setTimeout(() => this.reloadAttacks(), 300);
    },
    async loadLogs() {
      const seq = (this._logsSeq = (this._logsSeq || 0) + 1);
      const f = this.filter;
      const params = new URLSearchParams();
      if (f.event) params.set("event", f.event);
      if (f.ip) params.set("ip", f.ip);
      if (f.username) params.set("username", f.username);
      if (f.q) params.set("q", f.q);
      if (f.suspicious) params.set("suspicious", "1");
      params.set("limit", this.pageSize);
      params.set("offset", this.page * this.pageSize);
      try {
        const data = await api("/api/admin/access/logs?" + params.toString());
        if (seq !== this._logsSeq) return;
        this.logs = Array.isArray(data) ? data : [];
        this.hasMore = this.logs.length === this.pageSize;
      } catch (err) {
        if (seq !== this._logsSeq) return;
        ElMessage.error(errText(err));
      }
    },
    exportCsv() {
      const f = this.filter;
      const params = new URLSearchParams();
      if (f.event) params.set("event", f.event);
      if (f.ip) params.set("ip", f.ip);
      if (f.username) params.set("username", f.username);
      if (f.q) params.set("q", f.q);
      if (f.suspicious) params.set("suspicious", "1");
      const a = document.createElement("a");
      a.href = "/api/admin/access/export?" + params.toString();
      a.download = `mudp-access-${new Date().toISOString().slice(0, 10)}.csv`;
      document.body.appendChild(a);
      a.click();
      a.remove();
    },
    async loadSettings() {
      try {
        const s = await api("/api/admin/security/settings");
        this.settings = {
          enabled: !!s.enabled,
          geoipLookup: !!s.geoipLookup,
          vpnDetect: !!s.vpnDetect,
          collectClient: !!s.collectClient,
          retentionDays: s.retentionDays ?? 90,
          ipWorkerUrl: s.ipWorkerUrl || "",
        };
      } catch (err) {
        ElMessage.error(errText(err));
      }
    },
    async saveSettings() {
      const parsedRetention = parseInt(this.settings.retentionDays, 10);
      const s = {
        enabled: !!this.settings.enabled,
        geoipLookup: !!this.settings.geoipLookup,
        vpnDetect: !!this.settings.vpnDetect,
        collectClient: !!this.settings.collectClient,
        retentionDays: Number.isNaN(parsedRetention) ? 90 : parsedRetention,
        ipWorkerUrl: (this.settings.ipWorkerUrl || "").trim(),
      };
      try {
        await api("/api/admin/security/settings", { method: "POST", body: JSON.stringify(s) });
        ElMessage.success(tt("security.saved"));
      } catch (err) {
        ElMessage.error(errText(err));
      }
    },
    async toggleWorkerSource() {
      if (this.workerSource !== null) {
        this.workerSource = null;
        return;
      }
      try {
        const res = await fetch("/api/admin/security/worker-source", { credentials: "same-origin" });
        this.workerSource = res.ok ? await res.text() : "";
      } catch (err) {
        ElMessage.error(err.message || tt("common.copyFailed"));
      }
    },
    verifyMark(v) {
      const mark = v.state === "ok" ? "✓ " : v.state === "fail" ? "✗ " : v.state === "pending" ? "… " : "";
      return mark + (v.detail || "");
    },
    async runVerifyConfig() {
      this.verify.cfg = { state: "pending", detail: tt("security.ipWorkerVerifyRunning") };
      try {
        const data = await api("/api/security/ipworker");
        if (data && data.enabled && data.url) {
          this.verify.cfg = { state: "ok", detail: data.url };
        } else {
          this.verify.cfg = { state: "fail", detail: tt("security.ipWorkerVerifyCfgFail") };
        }
      } catch (err) {
        this.verify.cfg = { state: "fail", detail: err.message };
      }
    },
    async runVerifyWhoami() {
      this.verify.who = { state: "pending", detail: tt("security.ipWorkerVerifyRunning") };
      try {
        const cfg = await api("/api/security/ipworker");
        if (!cfg || !cfg.enabled || !cfg.url) {
          this.verify.who = { state: "fail", detail: tt("security.ipWorkerVerifyCfgFail") };
          return;
        }
        const res = await fetch(cfg.url + "/whoami", { credentials: "omit", signal: AbortSignal.timeout(8000) });
        if (!res.ok) {
          this.verify.who = { state: "fail", detail: "HTTP " + res.status };
          return;
        }
        const data = await res.json();
        if (!data || data.status !== "success") {
          this.verify.who = { state: "fail", detail: (data && data.message) || "no success" };
          return;
        }
        this.verify.who = { state: "ok", detail: `${data.ip || "?"} · ${data.city || "?"}, ${data.country || "?"}` };
      } catch (err) {
        this.verify.who = { state: "fail", detail: err.message || String(err) };
      }
    },
    verifyAll() {
      return Promise.all([this.runVerifyConfig(), this.runVerifyWhoami()]);
    },
    async loadMcp() {
      try {
        const [attacks, stats, points] = await Promise.all([
          api("/api/admin/mcp/attacks?limit=200"),
          api("/api/admin/mcp/attacks/stats"),
          api("/api/admin/mcp/map?limit=500"),
        ]);
        this.attacks = attacks || [];
        this.attackStats = stats || emptyStats();
        this.mapPoints = points || [];
      } catch {
        this.attacks = [];
        this.attackStats = emptyStats();
        this.mapPoints = [];
      }
    },
    async reloadAttacks() {
      const params = new URLSearchParams({ limit: "200" });
      if (this.attackSearch.ip) params.set("ip", this.attackSearch.ip);
      if (this.attackSearch.q) params.set("q", this.attackSearch.q);
      try {
        this.attacks = (await api("/api/admin/mcp/attacks?" + params.toString())) || [];
      } catch (err) {
        ElMessage.error(err.message || tt("mcp.loadFail"));
      }
    },
    uaSummary(a) {
      const parts = [a.browser, a.os].filter(Boolean);
      if (parts.length) return parts.join(" · ");
      return a.userAgent ? a.userAgent.slice(0, 60) : "—";
    },
    exportAttacks() {
      const lines = ["time,source,ip,country,country_code,region,city,isp,timezone,device,reason,path,browser,os,user_agent"];
      for (const a of this.attacks) {
        lines.push(
          [a.createdAt, a.sourceKind, a.ip, a.country, a.countryCode, a.region, a.city, a.isp, a.timezone, a.device, a.reason, a.path, a.browser, a.os, a.userAgent]
            .map(csvCell)
            .join(","),
        );
      }
      const blob = new Blob([lines.join("\n")], { type: "text/csv" });
      const url = URL.createObjectURL(blob);
      const link = document.createElement("a");
      link.href = url;
      link.download = `mcp-attacks-${new Date().toISOString().slice(0, 10)}.csv`;
      link.click();
      URL.revokeObjectURL(url);
    },
    fmtTime(iso) {
      if (!iso) return "—";
      const d = new Date(iso);
      return isNaN(d) ? iso : d.toLocaleString();
    },
  },
};
</script>

<style scoped>
.sub-panel { border: 1px solid var(--line); border-radius: var(--radius-ctrl); padding: 14px 16px; background: var(--surface-subtle); }
.sec-cols { display: grid; grid-template-columns: minmax(0, 1fr) minmax(0, 1fr); gap: var(--gap); }
@media (max-width: 900px) { .sec-cols { grid-template-columns: minmax(0, 1fr); } }
.top-list { list-style: none; margin: 0; padding: 0; display: flex; flex-direction: column; gap: 8px; font-size: 13px; }
.top-list li { display: flex; align-items: center; gap: 10px; }
.top-list .lbl { flex: 1; }
.top-list .cnt { font-weight: 700; }
.sec-pager { display: flex; align-items: center; gap: 10px; justify-content: flex-end; margin-top: 12px; }
.sec-settings-wrap { max-width: 780px; }
.sec-setting-list { display: flex; flex-direction: column; border-top: 1px solid var(--line); border-bottom: 1px solid var(--line); margin-bottom: 16px; }
.sec-setting-row { display: flex; align-items: center; justify-content: space-between; gap: 16px; padding: 13px 0; }
.sec-setting-row + .sec-setting-row { border-top: 1px solid var(--line); }
.sec-setting-main { flex: 1; min-width: 0; }
.sec-setting-title { font-size: 13.5px; font-weight: 600; margin-bottom: 2px; }
.sec-retention { display: flex; align-items: center; gap: 8px; flex-shrink: 0; }
.sec-subhead { font-size: 14px; font-weight: 650; margin: 18px 0 10px; }
.sec-deploy { margin-top: 10px; }
.sec-deploy-head { display: flex; align-items: center; gap: 10px; }
.sec-verify { border-top: 1px dashed var(--line); padding-top: 14px; margin-top: 16px; }
.sec-verify-head { display: flex; align-items: center; justify-content: space-between; margin-bottom: 8px; }
.sec-verify-row { display: flex; align-items: center; gap: 14px; padding: 10px 0; border-bottom: 1px solid var(--line); flex-wrap: wrap; }
.sec-verify-label { flex: 1; min-width: 220px; }
.sec-verify-side { display: flex; align-items: center; gap: 10px; }
.mcp-top-buckets { display: flex; gap: 24px; flex-wrap: wrap; }
.chip-row { display: flex; gap: 6px; flex-wrap: wrap; margin-top: 6px; }
.chip { background: var(--surface-subtle); border: 1px solid var(--line); border-radius: 999px; padding: 3px 10px; font-size: 12px; }
.mcp-map-legend { display: flex; gap: 12px; margin-left: auto; font-size: 12px; color: var(--muted); flex-wrap: wrap; }
.mcp-legend-item { display: inline-flex; align-items: center; gap: 6px; }
.mcp-dot { width: 9px; height: 9px; border-radius: 50%; display: inline-block; }
.mcp-dot-green { background: #22c55e; }
.mcp-dot-yellow { background: #f59e0b; }
.mcp-dot-red { background: #ef4444; }
.flag { margin-right: 4px; }
</style>
