<template>
  <div class="settings-shell">
    <el-tabs v-model="activeTab" class="page-tabs settings-tabs">
      <!-- Personal Preferences -->
      <el-tab-pane :label="tt('settings.sectionPersonal')" name="personal">
        <div class="stack settings-col">
          <div class="card group">
            <div class="row">
              <span class="row-icon tint-blue"><v-icon name="languages" :size="16" /></span>
              <div class="row-main">
                <div class="row-title">{{ tt("settings.language") }}</div>
                <div class="row-desc">{{ tt("settings.languageSub") }}</div>
              </div>
              <el-select v-model="userLanguage" class="row-select" @change="saveUserLanguage">
                <el-option v-for="lang in langs" :key="lang" :value="lang" :label="langName(lang)" />
              </el-select>
            </div>

            <div v-if="s.me?.sharedDiskConfigured" class="row">
              <span class="row-icon tint-purple"><v-icon name="disks" :size="16" /></span>
              <div class="row-main">
                <div class="row-title">{{ tt("settings.sharedDiskAccess") }}</div>
                <div class="row-desc">{{ tt("settings.sharedDiskAccessHint") }}</div>
              </div>
              <el-select v-model="sharedDiskReadWrite" class="row-select" @change="saveSharedDisk">
                <el-option value="ro" :label="tt('settings.sharedDiskReadOnly')" />
                <el-option value="rw" :label="tt('settings.sharedDiskReadWrite')" />
              </el-select>
            </div>

            <div class="row">
              <span class="row-icon tint-brand"><v-icon :name="s.isDark ? 'moon' : 'sun'" :size="16" /></span>
              <div class="row-main">
                <div class="row-title">{{ tt("settings.appearance") }}</div>
                <div class="row-desc">{{ tt("settings.appearanceHint") }}</div>
              </div>
              <div class="theme-segment">
                <button
                  v-for="opt in ['auto', 'light', 'dark']"
                  :key="opt"
                  class="theme-seg-btn"
                  :class="{ active: s.theme === opt }"
                  type="button"
                  @click="pickTheme(opt)"
                >{{ tt("theme." + opt) }}</button>
              </div>
            </div>

            <div class="row wrap">
              <span class="row-icon tint-brand"><v-icon name="palette" :size="16" /></span>
              <div class="row-main">
                <div class="row-title">{{ tt("settings.themePack") }}</div>
                <div class="row-desc">{{ tt("settings.themePackHint") }}</div>
              </div>
              <div class="pack-grid">
                <button
                  v-for="p in packs"
                  :key="p.id"
                  class="pack-card"
                  :class="{ active: s.pack === p.id }"
                  type="button"
                  @click="pickPack(p.id)"
                >
                  <span class="pack-preview" :style="{ '--p-bg': p.preview.bg, '--p-card': p.preview.card, '--p-side': p.preview.side, '--p-brand': p.preview.brand }" aria-hidden="true">
                    <span class="pp-side"></span>
                    <span class="pp-main">
                      <span class="pp-line w60"></span>
                      <span class="pp-cards"><i></i><i></i></span>
                      <span class="pp-line w80"></span>
                      <span class="pp-line w40"></span>
                    </span>
                    <span class="pp-dot"></span>
                  </span>
                  <span class="pack-name">{{ tt("theme.pack." + p.id) }}</span>
                  <span class="pack-desc">{{ tt("theme.pack." + p.id + "Sub") }}</span>
                </button>
              </div>
            </div>

            <div class="row">
              <span class="row-icon tint-red"><v-icon name="key" :size="16" /></span>
              <div class="row-main">
                <div class="row-title">{{ tt("settings.changePassword") }}</div>
                <div class="row-desc">{{ tt("settings.changePasswordSub") }}</div>
              </div>
              <el-button @click="openPassword">{{ tt("settings.changePasswordBtn") }}</el-button>
            </div>
          </div>
        </div>
      </el-tab-pane>

      <!-- Admin: Site & Policy -->
      <el-tab-pane v-if="isAdmin()" :label="tt('settings.sectionAdmin')" name="admin">
        <div class="stack settings-col">
          <div class="card group">
            <div class="row">
              <span class="row-icon tint-blue"><v-icon name="languages" :size="16" /></span>
              <div class="row-main">
                <div class="row-title">{{ tt("settings.defaultLanguage") }}</div>
                <div class="row-desc">{{ tt("admin.userCanOverride") }}</div>
              </div>
              <el-select v-model="defaultLanguage" class="row-select" :placeholder="tt('settings.followBrowser')" @change="saveDefaultLanguage">
                <el-option value="" :label="tt('settings.followBrowser')" />
                <el-option v-for="lang in langs" :key="lang" :value="lang" :label="langName(lang)" />
              </el-select>
            </div>

            <div class="row wrap">
              <span class="row-icon tint-green"><v-icon name="pencil" :size="16" /></span>
              <div class="row-main">
                <div class="row-title">{{ tt("settings.siteSettings") }}</div>
                <div class="row-desc">{{ tt("settings.siteNameHint") }}</div>
              </div>
              <div class="row-input">
                <el-input v-model="siteName" :placeholder="tt('settings.siteNamePlaceholder')" />
                <el-button type="primary" @click="saveSite">{{ tt("settings.saveSite") }}</el-button>
                <el-tag v-if="siteDirty" type="warning" size="small" style="align-self: center">{{ tt("settings.unsaved") }}</el-tag>
              </div>
            </div>

            <div class="row wrap">
              <span class="row-icon tint-indigo"><v-icon name="users" :size="16" /></span>
              <div class="row-main">
                <div class="row-title">{{ tt("settings.userCapacity") }}</div>
                <div class="row-desc">{{ tt("settings.userCapacityHint") }}</div>
              </div>
              <div class="row-input">
                <el-input v-model="capacity" type="number" min="1" max="9999" :placeholder="tt('settings.userCapacityPlaceholder')" />
                <el-button type="primary" @click="saveCapacity">{{ tt("settings.saveUserCapacity") }}</el-button>
                <el-tag v-if="capacityDirty" type="warning" size="small" style="align-self: center">{{ tt("settings.unsaved") }}</el-tag>
              </div>
            </div>

            <div class="row wrap">
              <span class="row-icon tint-orange"><v-icon name="building" :size="16" /></span>
              <div class="row-main">
                <div class="row-title">{{ tt("settings.companyRestriction") }}</div>
                <div class="row-desc">{{ tt("settings.companyRestrictionHint") }}</div>
              </div>
              <div class="row-input">
                <el-input v-model="tenantKey" :placeholder="tt('settings.tenantKeyPlaceholder')" />
                <el-button type="primary" @click="saveCompany">{{ tt("settings.saveCompany") }}</el-button>
                <el-tag v-if="companyDirty" type="warning" size="small" style="align-self: center">{{ tt("settings.unsaved") }}</el-tag>
              </div>
            </div>

            <div class="row">
              <span class="row-icon tint-teal"><v-icon name="stacks" :size="16" /></span>
              <div class="row-main">
                <div class="row-title">{{ tt("settings.stacksToggle") }}</div>
                <div class="row-desc">{{ tt("settings.stacksToggleHint") }}</div>
              </div>
              <el-switch v-model="stacksEnabled" @change="saveStacks" />
            </div>
          </div>
        </div>
      </el-tab-pane>

      <!-- Admin: Registries -->
      <el-tab-pane v-if="isAdmin()" :label="tt('settings.registries')" name="registries">
        <div class="card settings-col">
          <div class="form-card-head">
            <div class="form-card-titles">
              <h2>{{ tt("settings.registries") }}</h2>
              <p>{{ tt("settings.registriesSub") }}</p>
            </div>
            <el-button type="primary" @click="openRegistry(null)">{{ tt("settings.addRegistry") }}</el-button>
          </div>
          <el-table
            :data="registries"
            size="small"
            :empty-text="tt('settings.noRegistries')"
            :row-class-name="s.isMobile ? 'row-tappable' : ''"
            @row-click="onRowClick"
          >
            <el-table-column :label="tt('common.name')" min-width="110">
              <template #default="{ row }">
                <div><span class="primary-line" :title="row.name">{{ row.name }}</span></div>
                <div v-if="s.isMobile" class="secondary-line mono" :title="row.url">{{ row.url }}</div>
              </template>
            </el-table-column>
            <el-table-column v-if="!s.isMobile" :label="tt('settings.colUrl')" min-width="200">
              <template #default="{ row }"><span class="secondary-line mono" :title="row.url">{{ row.url }}</span></template>
            </el-table-column>
            <el-table-column v-if="!s.isMobile" :label="tt('settings.colUsername')" width="140">
              <template #default="{ row }"><span class="secondary-line" :title="row.username">{{ row.username || "-" }}</span></template>
            </el-table-column>
            <el-table-column v-if="!s.isMobile" :label="tt('common.actions')" width="180" fixed="right">
              <template #default="{ row }">
                <el-button link size="small" @click="testRegistry(row)">{{ tt("settings.test") }}</el-button>
                <el-button link size="small" @click="openRegistry(row)">{{ tt("common.edit") }}</el-button>
                <el-button link size="small" class="danger-text" @click="deleteRegistry(row)">{{ tt("common.delete") }}</el-button>
              </template>
            </el-table-column>
          </el-table>

          <action-sheet
            v-model:visible="sheet.visible"
            :title="sheet.row?.name || ''"
            :subtitle="sheet.row?.url || ''"
            :items="[
              { key: 'test', label: tt('settings.test'), icon: 'CircleCheck' },
              { key: 'edit', label: tt('common.edit'), icon: 'Edit' },
              { key: 'delete', label: tt('common.delete'), icon: 'Delete', danger: true },
            ]"
            :columns="3"
            @select="onSheetSelect"
          />
        </div>
      </el-tab-pane>

      <!-- Admin: Integrations (MCP External & Feishu SSO) -->
      <el-tab-pane v-if="isAdmin()" :label="tt('settings.mcpExternal') + ' / ' + tt('settings.feishuSso')" name="integrations">
        <div class="stack settings-col">
          <div class="card">
            <div class="form-card-head">
              <div class="form-card-titles">
                <h2>{{ tt("settings.mcpExternal") }}</h2>
                <p>{{ tt("settings.mcpExternalSub") }}</p>
              </div>
              <el-tag v-if="mcpRemote" size="small" :type="mcpRemote.running ? 'success' : 'info'">
                {{ mcpRemote.running ? tt("settings.mcpListening", { addr: mcpRemote.listenAddr || "" }) : tt("settings.mcpStopped") }}
              </el-tag>
            </div>
            <div class="switch-row">
              <span>{{ tt("settings.mcpEnableExternal") }}</span>
              <el-switch v-model="mcpForm.enabled" />
            </div>
            <el-form label-position="top">
              <div class="form-grid">
                <el-form-item :label="tt('settings.mcpDomainPlaceholder')">
                  <el-input v-model="mcpForm.domain" :placeholder="tt('settings.mcpDomainPlaceholder')" />
                </el-form-item>
                <el-form-item :label="tt('settings.mcpPortPlaceholder')">
                  <el-input v-model="mcpForm.port" type="number" min="1024" max="65535" :placeholder="tt('settings.mcpPortPlaceholder')" />
                </el-form-item>
              </div>
              <el-form-item :label="tt('settings.mcpSafeNetPlaceholder')">
                <el-input v-model="mcpForm.safeNetwork" :placeholder="tt('settings.mcpSafeNetPlaceholder')" />
              </el-form-item>
            </el-form>
            <p class="hint">{{ tt("settings.mcpSafeHint") }}</p>
            <p class="hint">{{ tt("settings.mcpTunnel") }}<span class="mono">cloudflared tunnel --url http://127.0.0.1:{{ mcpForm.port || 19090 }}</span></p>
            <p v-if="mcpRemote?.baseUrl" class="hint">
              {{ mcpUsersSeePrefix }}<span class="mono">{{ mcpRemote.baseUrl }}</span>{{ mcpUsersSeeSuffix }}
            </p>
            <div class="form-actions" style="align-items: center; gap: 10px">
              <el-tag v-if="mcpDirty" type="warning" size="small">{{ tt("settings.unsaved") }}</el-tag>
              <el-button type="primary" @click="saveMcpRemote">{{ tt("settings.saveExternal") }}</el-button>
            </div>
          </div>

          <div class="card">
            <div class="form-card-head">
              <div class="form-card-titles">
                <h2>{{ tt("settings.feishuSso") }}</h2>
                <p>{{ tt("settings.feishuSsoSub") }}</p>
              </div>
            </div>
            <div class="switch-row">
              <span>{{ tt("settings.enableFeishu") }}</span>
              <el-switch v-model="feishu.enabled" />
            </div>
            <el-form label-position="top">
              <div class="form-grid">
                <el-form-item :label="tt('settings.appIdPlaceholder')">
                  <el-input v-model="feishu.appId" :placeholder="tt('settings.appIdPlaceholder')" />
                </el-form-item>
                <el-form-item :label="tt('settings.appSecretPlaceholder')">
                  <el-input v-model="feishu.appSecret" type="password" show-password :placeholder="feishu.appSecret ? tt('settings.appSecretKeep') : tt('settings.appSecretPlaceholder')" />
                </el-form-item>
              </div>
            </el-form>
            <p class="hint">{{ tt("settings.callbackUrl") }}<span class="mono">{{ location.origin }}/api/feishu/callback</span></p>
            <p class="hint">{{ tt("settings.feishuBotHint") }}</p>
            <div class="form-actions" style="align-items: center; gap: 10px">
              <el-tag v-if="feishuDirty" type="warning" size="small">{{ tt("settings.unsaved") }}</el-tag>
              <el-button type="primary" @click="saveFeishu">{{ tt("settings.saveFeishu") }}</el-button>
            </div>
          </div>
        </div>
      </el-tab-pane>
    </el-tabs>

    <el-dialog v-model="registryDialog.visible" :title="registryDialog.existing ? tt('settings.editRegistry', { name: registryDialog.existing.name }) : tt('settings.addRegistryTitle')" width="460px" append-to-body>
      <el-form label-position="top">
        <el-form-item :label="tt('common.name')" required>
          <el-input v-model="registryDialog.form.name" :placeholder="tt('settings.regNamePlaceholder')" />
        </el-form-item>
        <el-form-item :label="tt('settings.colUrl')" required>
          <el-input v-model="registryDialog.form.url" :placeholder="tt('settings.regUrlPlaceholder')" />
        </el-form-item>
        <el-form-item :label="tt('settings.colUsername')">
          <el-input v-model="registryDialog.form.username" :placeholder="tt('settings.regUserPlaceholder')" />
        </el-form-item>
        <el-form-item :label="tt('settings.regTokenPlaceholder2')">
          <el-input v-model="registryDialog.form.token" type="password" show-password :placeholder="registryDialog.existing ? tt('settings.appSecretKeep') : tt('settings.regTokenPlaceholder2')" />
        </el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="registryDialog.visible = false">{{ tt("common.cancel") }}</el-button>
        <el-button type="primary" :loading="registryDialog.saving" @click="saveRegistry">{{ tt("common.save") }}</el-button>
      </template>
    </el-dialog>

    <el-dialog v-model="pw.visible" :title="tt('settings.changePassword')" width="420px" append-to-body>
      <el-form label-position="top">
        <el-form-item :label="tt('settings.currentPassword')" required>
          <el-input v-model="pw.current" type="password" show-password :placeholder="tt('settings.currentPassword')" />
        </el-form-item>
        <el-form-item :label="tt('settings.newPassword')" required>
          <el-input v-model="pw.next" type="password" show-password :placeholder="tt('settings.newPassword')" />
        </el-form-item>
        <el-form-item :label="tt('settings.confirmPassword')" required>
          <el-input v-model="pw.confirm" type="password" show-password :placeholder="tt('settings.confirmPassword')" @keyup.enter="savePassword" />
        </el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="pw.visible = false">{{ tt("common.cancel") }}</el-button>
        <el-button type="primary" :loading="pw.saving" @click="savePassword">{{ tt("common.confirm") }}</el-button>
      </template>
    </el-dialog>
  </div>
</template>

<script>
import { ElMessage, ElMessageBox } from "element-plus";
import { api } from "@/api";
import { store, isAdmin, applySiteName, setTheme, setPack, PACKS } from "@/store";
import { tt, setLanguage, errText } from "@/i18n";
import { SUPPORTED_LANGS, getLanguageName, getCurrentLanguage } from "@/lib/i18n.js";
import VIcon from "@/components/VIcon.vue";
import ActionSheet from "@/components/ActionSheet.vue";

export default {
  name: "Settings",
  components: { VIcon, ActionSheet },
  data() {
    return {
      s: store,
      activeTab: "personal",
      sheet: { visible: false, row: null },
      langs: SUPPORTED_LANGS,
      packs: PACKS,
      userLanguage: getCurrentLanguage(),
      defaultLanguage: "en_US",
      sharedDiskReadWrite: store.me?.sharedDiskReadWrite ? "rw" : "ro",
      siteName: "",
      capacity: "",
      tenantKey: "",
      stacksEnabled: false,
      registries: [],
      feishu: { appId: "", appSecret: "", enabled: false },
      mcpForm: { enabled: false, port: 19090, domain: "", safeNetwork: "openwrt-lan" },
      mcpRemote: null,
      savedSnapshot: { siteName: "", capacity: "", tenantKey: "", mcp: "", feishu: "" },
      pw: { visible: false, current: "", next: "", confirm: "", saving: false },
      registryDialog: { visible: false, existing: null, saving: false, form: { name: "", url: "", username: "", token: "" } },
    };
  },
  computed: {
    location() { return window.location; },
    siteDirty() { return this.siteName !== this.savedSnapshot.siteName; },
    capacityDirty() { return String(this.capacity) !== String(this.savedSnapshot.capacity); },
    companyDirty() { return this.tenantKey !== this.savedSnapshot.tenantKey; },
    mcpDirty() {
      return JSON.stringify({
        enabled: !!this.mcpForm.enabled,
        port: Number(this.mcpForm.port) || 0,
        domain: this.mcpForm.domain || "",
        safeNetwork: this.mcpForm.safeNetwork || "",
      }) !== this.savedSnapshot.mcp;
    },
    feishuDirty() {
      return JSON.stringify({
        appId: this.feishu.appId || "",
        appSecret: this.feishu.appSecret || "",
        enabled: !!this.feishu.enabled,
      }) !== this.savedSnapshot.feishu;
    },
    mcpUsersSeeParts() {
      const sentinel = "__MUDP_URL_SPLIT__";
      const full = tt("settings.mcpUsersSee", { url: sentinel });
      return full.split(sentinel);
    },
    mcpUsersSeePrefix() { return this.mcpUsersSeeParts[0] || ""; },
    mcpUsersSeeSuffix() { return this.mcpUsersSeeParts[1] || ""; },
  },
  async mounted() {
    this.defaultLanguage = store.me?.defaultLanguage || "";
    if (!isAdmin()) return;
    const [site, capacity, company, stacks, registries, feishu, mcp] = await Promise.all([
      api("/api/admin/settings/site").catch(() => ({ siteName: "" })),
      api("/api/admin/settings/capacity").catch(() => ({ capacity: 50 })),
      api("/api/admin/settings/company").catch(() => ({ tenantKey: "" })),
      api("/api/admin/settings/stacks").catch(() => ({ enabled: false })),
      api("/api/registries").catch(() => []),
      api("/api/settings/feishu").catch(() => ({ appId: "", appSecret: "", enabled: false })),
      api("/api/admin/mcp/remote").catch(() => null),
    ]);
    this.siteName = site.siteName || "";
    this.capacity = String(capacity.capacity || 50);
    this.tenantKey = company.tenantKey || "";
    this.stacksEnabled = !!stacks.enabled;
    this.registries = registries || [];
    this.feishu = { appId: feishu.appId || "", appSecret: feishu.appSecret || "", enabled: !!feishu.enabled };
    if (mcp) {
      this.mcpRemote = mcp;
      this.mcpForm = {
        enabled: !!mcp.enabled,
        port: mcp.port || 19090,
        domain: mcp.domain || "",
        safeNetwork: mcp.safeNetwork || "openwrt-lan",
      };
    }
    this.captureSnapshot();
  },
  methods: {
    tt,
    isAdmin,
    onRowClick(row) {
      if (!store.isMobile) return;
      this.sheet = { visible: true, row };
    },
    onSheetSelect(item) {
      const row = this.sheet.row;
      this.sheet.visible = false;
      if (!row) return;
      if (item.key === "test") this.testRegistry(row);
      else if (item.key === "edit") this.openRegistry(row);
      else if (item.key === "delete") this.deleteRegistry(row);
    },
    langName: getLanguageName,
    pickTheme(pref) { setTheme(pref); },
    pickPack(id) { setPack(id); },
    async saveUserLanguage() {
      try {
        await setLanguage(this.userLanguage);
        ElMessage.success(tt("settings.languageChanged"));
        setTimeout(() => location.reload(), 500);
      } catch (err) {
        ElMessage.error(errText(err));
      }
    },
    async saveSharedDisk() {
      const readWrite = this.sharedDiskReadWrite === "rw";
      try {
        await api("/api/user/shareddisk-access", { method: "POST", body: JSON.stringify({ readWrite }) });
        if (store.me) store.me.sharedDiskReadWrite = readWrite;
        ElMessage.success(tt("settings.sharedDiskAccessSaved"));
      } catch (err) {
        this.sharedDiskReadWrite = readWrite ? "ro" : "rw";
        ElMessage.error(errText(err));
      }
    },
    openPassword() {
      this.pw = { visible: true, current: "", next: "", confirm: "", saving: false };
    },
    async savePassword() {
      if (this.pw.saving) return;
      if (!this.pw.current || !this.pw.next) {
        ElMessage.error(tt("settings.passwordRequired"));
        return;
      }
      if (this.pw.next !== this.pw.confirm) {
        ElMessage.error(tt("settings.passwordMismatch"));
        return;
      }
      this.pw.saving = true;
      try {
        await api("/api/user/password", {
          method: "POST",
          body: JSON.stringify({ current: this.pw.current, new: this.pw.next }),
        });
        this.pw.visible = false;
        ElMessage.success(tt("settings.passwordSaved"));
      } catch (err) {
        const known = {
          "current password is incorrect": "settings.passwordWrongCurrent",
          "this account signs in through SSO and has no password": "settings.passwordSSOOnly",
        };
        const msg = err?.message || "";
        ElMessage.error(known[msg] ? tt(known[msg]) : errText(err));
      } finally {
        this.pw.saving = false;
      }
    },
    async saveDefaultLanguage() {
      try {
        await api("/api/admin/settings/language", {
          method: "POST",
          body: JSON.stringify({ defaultLanguage: this.defaultLanguage }),
        });
        ElMessage.success(tt("admin.saved"));
      } catch (err) {
        ElMessage.error(errText(err));
      }
    },
    captureSnapshot() {
      this.savedSnapshot = {
        siteName: this.siteName || "",
        capacity: String(this.capacity || ""),
        tenantKey: this.tenantKey || "",
        mcp: JSON.stringify({
          enabled: !!this.mcpForm.enabled,
          port: Number(this.mcpForm.port) || 0,
          domain: this.mcpForm.domain || "",
          safeNetwork: this.mcpForm.safeNetwork || "",
        }),
        feishu: JSON.stringify({
          appId: this.feishu.appId || "",
          appSecret: this.feishu.appSecret || "",
          enabled: !!this.feishu.enabled,
        }),
      };
    },
    async saveSite() {
      try {
        const res = await api("/api/admin/settings/site", {
          method: "POST",
          body: JSON.stringify({ siteName: this.siteName || "" }),
        });
        this.siteName = res.siteName || "";
        applySiteName(this.siteName);
        this.captureSnapshot();
        ElMessage.success(tt("settings.siteSaved"));
      } catch (err) {
        ElMessage.error(errText(err));
      }
    },
    async saveCapacity() {
      try {
        const res = await api("/api/admin/settings/capacity", {
          method: "POST",
          body: JSON.stringify({ capacity: Number(this.capacity) || 50 }),
        });
        this.capacity = String(res.capacity);
        this.captureSnapshot();
        ElMessage.success(tt("settings.userCapacitySaved"));
      } catch (err) {
        ElMessage.error(errText(err));
      }
    },
    async saveCompany() {
      try {
        const res = await api("/api/admin/settings/company", {
          method: "POST",
          body: JSON.stringify({ tenantKey: this.tenantKey || "" }),
        });
        this.tenantKey = res.tenantKey || "";
        this.captureSnapshot();
        ElMessage.success(tt("settings.companySaved"));
      } catch (err) {
        ElMessage.error(errText(err));
      }
    },
    async saveStacks() {
      try {
        await api("/api/admin/settings/stacks", {
          method: "POST",
          body: JSON.stringify({ enabled: !!this.stacksEnabled }),
        });
        ElMessage.success(tt("settings.stacksSaved"));
      } catch (err) {
        this.stacksEnabled = !this.stacksEnabled;
        ElMessage.error(errText(err));
      }
    },
    async saveFeishu() {
      try {
        await api("/api/settings/feishu", {
          method: "POST",
          body: JSON.stringify({
            appId: this.feishu.appId,
            appSecret: this.feishu.appSecret || "",
            enabled: !!this.feishu.enabled,
          }),
        });
        store.feishu = !!this.feishu.enabled;
        this.captureSnapshot();
        ElMessage.success(tt("settings.feishuSaved"));
      } catch (err) {
        ElMessage.error(errText(err));
      }
    },
    async saveMcpRemote() {
      try {
        const res = await api("/api/admin/mcp/remote", {
          method: "POST",
          body: JSON.stringify({
            enabled: !!this.mcpForm.enabled,
            port: Number(this.mcpForm.port) || 0,
            domain: this.mcpForm.domain || "",
            safeNetwork: this.mcpForm.safeNetwork || "",
          }),
        });
        this.mcpRemote = res;
        store.mcpRemote = null;
        this.captureSnapshot();
        ElMessage.success(res.running ? tt("settings.mcpLive") : tt("settings.mcpSaved"));
      } catch (err) {
        ElMessage.error(errText(err));
      }
    },
    openRegistry(r) {
      this.registryDialog = {
        visible: true,
        existing: r || null,
        saving: false,
        form: { name: r?.name || "", url: r?.url || "", username: r?.username || "", token: "" },
      };
    },
    async saveRegistry() {
      if (this.registryDialog.saving) return;
      const payload = { ...this.registryDialog.form };
      if (this.registryDialog.existing) payload.id = this.registryDialog.existing.id;
      this.registryDialog.saving = true;
      try {
        await api("/api/registries", { method: "POST", body: JSON.stringify(payload) });
        this.registries = (await api("/api/registries").catch(() => this.registries)) || [];
        this.registryDialog.visible = false;
        ElMessage.success(tt("settings.registrySaved"));
      } catch (err) {
        ElMessage.error(errText(err));
      } finally {
        this.registryDialog.saving = false;
      }
    },
    async deleteRegistry(r) {
      try {
        await ElMessageBox.confirm(tt("settings.deleteRegistryConfirm", { name: r.name }), tt("common.delete"), {
          confirmButtonText: tt("common.confirm"),
          cancelButtonText: tt("common.cancel"),
          type: "warning",
        });
      } catch { return; }
      try {
        await api("/api/registries/delete", { method: "POST", body: JSON.stringify({ id: r.id }) });
        this.registries = this.registries.filter((x) => x.id !== r.id);
        ElMessage.success(tt("settings.registryDeleted"));
      } catch (err) {
        ElMessage.error(errText(err));
      }
    },
    async testRegistry(r) {
      try {
        await api("/api/registries/test", { method: "POST", body: JSON.stringify({ id: r.id }) });
        ElMessage.success(tt("settings.loginSuccessful"));
      } catch (err) {
        ElMessage.error(errText(err));
      }
    },
  },
};
</script>

<style scoped>
.settings-shell { max-width: 860px; margin: 0 auto; }
.settings-col { max-width: 860px; }
.row { display: flex; align-items: center; gap: 14px; padding: 15px 20px; }
.card.group { padding: 4px 0; }
.group .row + .row { border-top: 1px solid var(--line); }
.row.wrap { flex-wrap: wrap; }
.row-icon {
  width: 32px;
  height: 32px;
  border-radius: 9px;
  flex-shrink: 0;
  display: flex;
  align-items: center;
  justify-content: center;
  color: #fff;
}
.row-main { flex: 1; min-width: 0; }
.row-title { font-size: 13.5px; font-weight: 600; }
.row-desc { font-size: 12px; color: var(--muted); margin-top: 2px; line-height: 1.45; }
.row-select { width: 165px; flex-shrink: 0; }
.row-input { flex-basis: 100%; display: flex; gap: 8px; margin-top: 10px; padding-left: 46px; }
.row-input .el-input { flex: 1; }

.form-card-head { display: flex; align-items: flex-start; justify-content: space-between; gap: 12px; margin-bottom: 14px; flex-wrap: wrap; }
.form-card-titles h2 { margin: 0; font-size: 15px; }
.form-card-titles p { margin: 2px 0 0; color: var(--muted); font-size: 12.5px; }
.switch-row { display: flex; align-items: center; justify-content: space-between; gap: 10px; font-size: 13.5px; font-weight: 600; padding: 6px 0 14px; }
.form-grid { display: grid; grid-template-columns: repeat(2, minmax(0, 1fr)); gap: 0 12px; }
.form-actions { display: flex; justify-content: flex-end; margin-top: 12px; }

.theme-segment {
  display: flex;
  background: var(--surface-subtle);
  border: 1px solid var(--line);
  border-radius: 8px;
  padding: 2px;
  flex-shrink: 0;
}
.theme-seg-btn {
  border: none;
  background: transparent;
  border-radius: 6px;
  padding: 5px 12px;
  font-size: 12.5px;
  color: var(--muted);
  cursor: pointer;
  white-space: nowrap;
}
.theme-seg-btn.active {
  background: var(--card);
  color: var(--ink);
  font-weight: 600;
  box-shadow: 0 1px 3px rgba(0, 0, 0, 0.12);
}
.pack-grid { flex-basis: 100%; display: grid; grid-template-columns: repeat(3, minmax(0, 1fr)); gap: 10px; padding-top: 4px; }
.pack-card {
  display: flex;
  flex-direction: column;
  align-items: flex-start;
  gap: 2px;
  padding: 10px 10px 9px;
  border: 1px solid var(--line);
  border-radius: var(--radius-ctrl);
  background: var(--card);
  cursor: pointer;
  text-align: left;
  font: inherit;
  color: inherit;
  transition: border-color var(--dur-1) var(--ease-out), box-shadow var(--dur-1) var(--ease-out), transform var(--dur-2) var(--ease-spring);
}
.pack-card:hover { transform: translateY(-2px); border-color: var(--brand-tint-line); }
.pack-card:active { transform: translateY(0) scale(0.98); }
.pack-card.active {
  border-color: var(--brand);
  box-shadow: 0 0 0 1px var(--brand);
}
.pack-preview {
  position: relative;
  width: 100%;
  height: 54px;
  border-radius: calc(var(--radius-ctrl) - 2px);
  background: var(--p-bg);
  border: 1px solid var(--line);
  overflow: hidden;
  display: flex;
  margin-bottom: 6px;
}
.pp-side { width: 22%; background: var(--p-side); flex-shrink: 0; }
.pp-main { flex: 1; padding: 7px 8px; display: flex; flex-direction: column; gap: 4px; min-width: 0; }
.pp-line { height: 4px; border-radius: 2px; background: color-mix(in srgb, var(--p-side) 55%, var(--p-bg)); }
.pp-line.w60 { width: 60%; }
.pp-line.w80 { width: 80%; }
.pp-line.w40 { width: 40%; }
.pp-cards { display: flex; gap: 4px; }
.pp-cards i { flex: 1; height: 12px; border-radius: 2px; background: var(--p-card); border: 1px solid color-mix(in srgb, var(--p-side) 70%, var(--p-bg)); }
.pp-dot {
  position: absolute;
  right: 6px;
  bottom: 6px;
  width: 10px;
  height: 10px;
  border-radius: 50%;
  background: var(--p-brand);
}
.pack-name { font-size: 12.5px; font-weight: 600; }
.pack-desc { font-size: 11px; color: var(--muted); }
@media (max-width: 640px) {
  .row:has(.theme-segment) { flex-wrap: wrap; }
  .theme-segment { flex-basis: 100%; }
  .theme-seg-btn { flex: 1; }
  .pack-grid { grid-template-columns: minmax(0, 1fr); }
  .form-grid { grid-template-columns: minmax(0, 1fr); }
  .row { padding: 12px; }
  .row-input { padding-left: 0; }
  .row:has(.row-select) { flex-wrap: wrap; }
  .row-select { width: auto; flex-basis: 100%; }
}
</style>
