<template>
  <div class="stack">
    <section class="card mcp-hero">
      <div class="mcp-hero-copy">
        <span class="mcp-eyebrow">{{ tt("mcp.remoteAgent") }}</span>
        <h2>{{ tt("mcp.heroTitle") }}</h2>
        <p>{{ tt("mcp.heroDesc") }}</p>
      </div>
      <div class="mcp-flow" aria-label="MCP connection flow">
        <div class="mcp-step"><strong>1</strong><span>{{ tt("mcp.flowSelect") }}</span></div>
        <el-icon class="mcp-step-arrow"><ArrowRight /></el-icon>
        <div class="mcp-step"><strong>2</strong><span>{{ tt("mcp.flowCreate") }}</span></div>
        <el-icon class="mcp-step-arrow"><ArrowRight /></el-icon>
        <div class="mcp-step"><strong>3</strong><span>{{ tt("mcp.flowCopy") }}</span></div>
      </div>
    </section>

    <section class="card">
      <div class="card-head">
        <h2>{{ tt("mcp.externalAccess") }}</h2>
        <el-tag size="small" :type="remote && remote.enabled ? 'success' : 'info'">
          {{ remote && remote.enabled ? tt("mcp.safeNetworkNote", { net: remote.safeNetwork || "-" }) : tt("mcp.notConfigured") }}
        </el-tag>
      </div>
      <template v-if="remote && remote.enabled">
        <p class="hint" style="margin-top: 0">{{ tt("mcp.externalHintOn") }}</p>
        <code-block :code="remote.baseUrl || ''" title="Public Base URL" />
        <p class="hint" style="margin-bottom: 0; margin-top: 8px">{{ tt("mcp.onlyContainers", { net: remote.safeNetwork || "" }) }}</p>
      </template>
      <p v-else class="hint" style="margin: 0">{{ tt("mcp.externalHintOff", { hint: isAdmin() ? tt("mcp.externalAdminHint") : tt("mcp.externalUserHint") }) }}</p>
    </section>

    <div class="mcp-main-grid">
      <section class="card">
        <div class="card-head">
          <h2>{{ tt("mcp.agentTools") }}</h2>
          <el-tag size="small" type="info">{{ tt("mcp.scopedNote") }}</el-tag>
        </div>
        <div class="mcp-tool-grid">
          <div v-for="g in toolGroups" :key="g.title" class="mcp-tool-group">
            <h3 class="mcp-tool-group-title">{{ g.title }}</h3>
            <div v-for="tool in g.tools" :key="tool.name" class="mcp-tool">
              <code class="mcp-tool-name">{{ tool.name }}</code>
              <span class="mcp-tool-desc">{{ tool.desc }}</span>
            </div>
          </div>
        </div>
      </section>

      <section v-if="canMutate()" class="card">
        <div class="card-head"><h2>{{ tt("mcp.createToken") }}</h2></div>
        <el-form label-position="top" @submit.prevent="createToken">
          <el-form-item :label="tt('mcp.containerLabel')" required>
            <el-select v-model="form.containerId" style="width: 100%">
              <el-option value="" :label="tt('mcp.selectContainer')" :disabled="!containers.length" />
              <el-option v-for="c in containers" :key="c.id" :value="c.id" :label="c.name || c.fullName || c.id.slice(0, 12)" />
            </el-select>
          </el-form-item>
          <el-form-item :label="tt('mcp.labelLabel')">
            <el-input v-model="form.label" :placeholder="tt('mcp.labelPlaceholder')" maxlength="64" />
          </el-form-item>
          <el-form-item :label="tt('mcp.expiresLabel')">
            <el-select v-model="form.expiresInHours" style="width: 100%">
              <el-option :value="0" :label="tt('mcp.expiresNever')" />
              <el-option :value="24" :label="tt('mcp.expires24')" />
              <el-option :value="168" :label="tt('mcp.expires7')" />
              <el-option :value="720" :label="tt('mcp.expires30')" />
            </el-select>
          </el-form-item>
          <el-button type="primary" native-type="submit" :loading="creating" style="width: 100%">{{ tt("mcp.createToken") }}</el-button>
        </el-form>
      </section>
      <section v-else class="card">
        <p class="hint" style="margin: 0">{{ tt("mcp.readonlyHint") }}</p>
      </section>
    </div>

    <section class="card">
      <div class="card-head"><h2>{{ tt("mcp.tokens") }}</h2></div>
      <el-table
        :data="s.mcpTokens"
        size="small"
        :empty-text="tt('mcp.noTokens')"
        :row-class-name="s.isMobile ? 'row-tappable' : ''"
        @row-click="onRowClick"
      >
        <el-table-column :label="tt('mcp.containerLabel')" :min-width="s.isMobile ? 150 : 180">
          <template #default="{ row }">
            <div class="primary-line">
              <span v-if="row.inUse" class="mcp-live-dot" :title="tt('mcp.inUse')"></span>
              <span class="mcp-name" :title="row.containerName">{{ row.containerName || "-" }}</span>
            </div>
            <div class="secondary-line mono" :title="row.containerId">{{ (row.containerId || "").slice(0, 12) }}</div>
            <div v-if="s.isMobile && row.label" class="secondary-line" :title="row.label">{{ row.label }}</div>
          </template>
        </el-table-column>
        <el-table-column v-if="!s.isMobile" :label="tt('mcp.labelLabel')" prop="label" min-width="110">
          <template #default="{ row }"><span class="ellipsis" :title="row.label">{{ row.label || "-" }}</span></template>
        </el-table-column>
        <el-table-column v-if="isAdmin() && !s.isMobile" :label="tt('mcp.ownerCol')" width="120">
          <template #default="{ row }"><span class="ellipsis" :title="displayNameForUsername(row.owner)">{{ displayNameForUsername(row.owner) || "-" }}</span></template>
        </el-table-column>
        <el-table-column v-if="!s.isMobile" :label="tt('mcp.colCreated')" width="150">
          <template #default="{ row }"><span class="secondary-line">{{ formatDate(row.createdAt) }}</span></template>
        </el-table-column>
        <el-table-column v-if="!s.isMobile" :label="tt('mcp.colLastUsed')" width="150">
          <template #default="{ row }"><span class="secondary-line">{{ row.lastUsedAt ? formatDate(row.lastUsedAt) : tt("mcp.never") }}</span></template>
        </el-table-column>
        <el-table-column :label="tt('mcp.colExpires')" :width="s.isMobile ? 92 : 130">
          <template #default="{ row }">
            <el-tag v-if="row.expiresAt && expired(row)" size="small" type="warning">{{ formatDate(row.expiresAt) }}</el-tag>
            <span v-else class="secondary-line">{{ row.expiresAt ? formatDate(row.expiresAt) : tt("mcp.never") }}</span>
          </template>
        </el-table-column>
        <el-table-column v-if="!s.isMobile" :label="tt('common.actions')" :width="actionsColWidth" fixed="right">
          <template #default="{ row }">
            <div class="row-actions">
              <el-button
                v-for="a in rowActions(row)"
                :key="a.key"
                link
                class="row-action-btn"
                :class="{ 'danger-text': a.danger }"
                :icon="a.icon"
                :title="a.label"
                :aria-label="a.label"
                @click="runRowAction(a, row)"
              />
            </div>
          </template>
        </el-table-column>
      </el-table>

      <action-sheet
        v-model:visible="sheet.visible"
        :title="sheet.row?.containerName || ''"
        :subtitle="sheetSubtitle"
        :items="sheetItems"
        :columns="4"
        @select="onSheetSelect"
      >
        <template #meta>
          <div class="sheet-meta">
            <div v-if="isAdmin() && sheet.row?.owner" class="sheet-meta-line">{{ tt("mcp.ownerCol") }}: {{ displayNameForUsername(sheet.row.owner) || "-" }}</div>
            <div v-if="sheet.row" class="sheet-meta-line">{{ tt("mcp.colCreated") }}: {{ formatDate(sheet.row.createdAt) }}</div>
            <div v-if="sheet.row" class="sheet-meta-line">{{ tt("mcp.colLastUsed") }}: {{ sheet.row.lastUsedAt ? formatDate(sheet.row.lastUsedAt) : tt("mcp.never") }}</div>
          </div>
        </template>
      </action-sheet>
    </section>

    <el-dialog v-model="config.visible" :title="tt('mcp.configTitle')" width="660px" top="4vh" append-to-body>
      <template v-if="config.oldToken">
        <p style="margin-top: 0">{{ tt("mcp.oldTokenBody", { name: config.name || "" }) }}</p>
        <p class="hint">{{ tt("mcp.oldTokenHint") }}</p>
        <div class="mcp-config-actions">
          <el-button type="primary" :loading="rotating" @click="rotateToken(config.tokenId)">{{ tt("mcp.rotateAndView") }}</el-button>
        </div>
      </template>
      <template v-else>
        <p class="hint" style="margin-top: 0">{{ config.placeholder ? tt("mcp.notePlaceholder") : tt("mcp.noteDone") }}</p>
        <template v-if="config.remoteBase">
          <div class="mcp-config-section">
            <h4>{{ tt("mcp.whereFrom") }}</h4>
            <el-radio-group v-model="config.scope" size="small">
              <el-radio-button value="local">{{ tt("mcp.thisNetwork") }}</el-radio-button>
              <el-radio-button value="remote">{{ tt("mcp.external") }}</el-radio-button>
            </el-radio-group>
            <p class="hint">{{ scopeHint }}</p>
          </div>
        </template>
        <p v-else-if="domainPublished" class="hint">{{ tt("mcp.scopeLocalOnlyHint", { net: remote?.safeNetwork || "" }) }}</p>
        <div class="mcp-config-section">
          <div class="mcp-transport-row">
            <h4>{{ tt("mcp.mcpConfig") }}</h4>
            <el-radio-group v-model="config.transport" size="small">
              <el-radio-button value="sse">SSE</el-radio-button>
              <el-radio-button value="http">HTTP</el-radio-button>
            </el-radio-group>
          </div>
          <code-block :code="configText" title="mcpServers.json" max-height="240px" />
          <p class="hint">{{ transportHint }}</p>
        </div>
        <div v-if="config.scope === 'remote'" class="mcp-config-section">
          <h4>{{ tt("mcp.authHeader") }}</h4>
          <template v-if="config.externalKey">
            <p class="hint">{{ tt("mcp.authHeaderHint") }}</p>
            <code-block :code="authHeaderJson" title="Headers JSON" />
            <div style="margin-top: 8px">
              <code-block :code="`Bearer ${config.externalKey}`" title="Bearer Token" />
            </div>
          </template>
          <p v-else class="hint">{{ tt("mcp.noExternalKeyHint") }}</p>
        </div>
        <div class="mcp-config-section">
          <h4>{{ tt("mcp.endpoint") }}</h4>
          <code-block :code="endpointFor(config.transport, activeBase)" :title="config.transport.toUpperCase()" />
        </div>
        <div class="mcp-config-section">
          <h4>{{ tt("mcp.testCurl") }}</h4>
          <code-block :code="curlExample" title="cURL" />
        </div>
      </template>
      <template #footer>
        <el-button type="primary" @click="config.visible = false">{{ tt("common.done") }}</el-button>
      </template>
    </el-dialog>

    <el-dialog v-model="usage.visible" :title="tt('mcp.usageTitle', { name: usage.name || '', label: usage.label || '' })" width="560px" append-to-body>
      <div v-if="usage.loading" class="empty-state">{{ tt("mcp.loadingTokens") }}</div>
      <p v-else-if="usage.error" class="hint">{{ usage.error }}</p>
      <p v-else-if="!usage.rows.length" class="hint">{{ tt("mcp.usageEmpty") }}</p>
      <ul v-else class="mcp-log-list">
        <li v-for="(r, i) in usage.rows" :key="i">
          <div class="mcp-log-head">
            <code class="mcp-log-tool">{{ r.tool }}</code>
            <span class="secondary-line">{{ formatDate(r.createdAt) }}</span>
          </div>
          <code class="mcp-log-args" :title="r.argsPreview">{{ r.argsPreview || "—" }}</code>
        </li>
      </ul>
      <template #footer>
        <el-button type="primary" @click="usage.visible = false">{{ tt("common.done") }}</el-button>
      </template>
    </el-dialog>
  </div>
</template>

<script>
import { ElMessage, ElMessageBox } from "element-plus";
import { api, copyText } from "@/api";
import { store, canMutate, isAdmin, displayNameForUsername } from "@/store";
import { tt } from "@/i18n";
import { actionsWidth } from "@/rowActions";
import ActionSheet from "@/components/ActionSheet.vue";
import CodeBlock from "@/components/ui/CodeBlock.vue";
import { registerRouteRefresh, unregisterRouteRefresh } from "@/refresh";
import { formatDate } from "@/lib/common.js";

const TOOL_GROUPS_ZH = [
  {
    title: "文件与文本",
    tools: [
      { name: "read_file", desc: "读取文本文件（最大 10 MiB）。" },
      { name: "write_file", desc: "创建或覆盖文本文件；自动创建父目录。" },
      { name: "edit_file", desc: "对已有文件进行精确的定向编辑（无需整体重写）。" },
      { name: "upload_file", desc: "从 base64 内容写入二进制文件（图片/压缩包）。" },
      { name: "download_file", desc: "将二进制文件读取为 base64 内容。" },
      { name: "list_files", desc: "浏览目录条目。" },
      { name: "copy_file", desc: "将文件或目录树复制到其他路径。" },
    ],
  },
  {
    title: "搜索",
    tools: [
      { name: "glob", desc: "按名称模式查找文件/目录。无需 find/shell。" },
      { name: "search_files", desc: "跨文件搜索文本，返回文件+行结果。无需 grep/shell。" },
    ],
  },
  {
    title: "容器",
    tools: [
      { name: "exec_command", desc: "运行 shell 命令；返回 stdout、stderr 与退出码。" },
      { name: "get_logs", desc: "获取最近的 stdout 和 stderr 日志。" },
      { name: "get_info", desc: "查看状态、镜像、IP、端口、环境变量、标签、挂载、GPU。" },
      { name: "start / stop / restart", desc: "控制容器生命周期。" },
    ],
  },
];
const TOOL_GROUPS_EN = [
  {
    title: "Files & text",
    tools: [
      { name: "read_file", desc: "Read a text file (up to 10 MiB)." },
      { name: "write_file", desc: "Create or overwrite a text file; parent dirs auto-created." },
      { name: "edit_file", desc: "Make precise targeted edits to an existing file (no full rewrite)." },
      { name: "upload_file", desc: "Write a binary file (image/archive) from base64 content." },
      { name: "download_file", desc: "Read a binary file as base64 content." },
      { name: "list_files", desc: "Browse directory entries." },
      { name: "copy_file", desc: "Copy a file or directory tree to another path." },
    ],
  },
  {
    title: "Search",
    tools: [
      { name: "glob", desc: "Find files/dirs by name pattern. Works without find/shell." },
      { name: "search_files", desc: "Search text across files with file+line results. Works without grep/shell." },
    ],
  },
  {
    title: "Containers",
    tools: [
      { name: "exec_command", desc: "Run a shell command; returns stdout, stderr, and exit code." },
      { name: "get_logs", desc: "Fetch recent stdout and stderr logs." },
      { name: "get_info", desc: "Inspect state, image, IP, ports, env, labels, mounts, GPU." },
      { name: "start / stop / restart", desc: "Control the container lifecycle." },
    ],
  },
];

export default {
  name: "Mcp",
  components: { ActionSheet, CodeBlock },
  data() {
    return {
      s: store,
      form: { containerId: "", label: "", expiresInHours: 0 },
      creating: false,
      rotating: false,
      sheet: { visible: false, row: null },
      config: {
        visible: false, oldToken: false, placeholder: false,
        token: "", externalKey: "", name: "", label: "", tokenId: 0,
        onSafeNetwork: false, remoteBase: "", scope: "local", transport: "sse",
      },
      usage: { visible: false, loading: false, error: "", rows: [], name: "", label: "" },
    };
  },
  computed: {
    containers() {
      return (store.containers || []).filter((c) => c && c.id);
    },
    sheetSubtitle() {
      const r = this.sheet.row;
      if (!r) return "";
      return (r.label ? r.label + " · " : "") + (r.expiresAt ? this.formatDate(r.expiresAt) : tt("mcp.never"));
    },
    sheetItems() {
      return this.rowActions(this.sheet.row);
    },
    actionsColWidth() {
      let n = 0;
      for (const row of store.mcpTokens || []) {
        n = Math.max(n, this.rowActions(row).length);
      }
      return actionsWidth(n);
    },
    remote() { return store.mcpRemote; },
    remotePublished() { return !!(store.mcpRemote && store.mcpRemote.enabled); },
    toolGroups() { return tt("mcp.flowSelect").includes("选择") ? TOOL_GROUPS_ZH : TOOL_GROUPS_EN; },
    domainPublished() { return !!(store.mcpRemote && store.mcpRemote.enabled && store.mcpRemote.baseUrl); },
    activeBase() {
      return this.config.scope === "remote" && this.config.remoteBase ? this.config.remoteBase : window.location.origin;
    },
    labelSlug() {
      const label = this.config.label;
      return (label ? label.replace(/[^a-zA-Z0-9_-]/g, "-") : "") || "mudp-container";
    },
    configText() {
      const entry = {
        type: this.config.transport === "http" ? "http" : "sse",
        url: this.endpointFor(this.config.transport, this.activeBase),
      };
      if (this.config.scope === "remote" && this.config.externalKey) {
        entry.headers = { Authorization: `Bearer ${this.config.externalKey}` };
      }
      return JSON.stringify({ mcpServers: { [this.labelSlug]: entry } }, null, 2);
    },
    authHeaderJson() {
      return JSON.stringify({ Authorization: `Bearer ${this.config.externalKey}` }, null, 2);
    },
    curlExample() {
      const base = this.activeBase;
      const token = this.config.token;
      const auth = this.config.scope === "remote" && this.config.externalKey
        ? `  -H "Authorization: Bearer ${this.config.externalKey}" \\\n` : "";
      if (this.config.transport === "http") {
        return `curl -X POST "${base}/mcp/${token}" \\\n` +
          `  -H "Content-Type: application/json" \\\n` +
          auth +
          `  -d '{"jsonrpc":"2.0","id":1,"method":"tools/list"}'`;
      }
      const authLine = this.config.scope === "remote" && this.config.externalKey
        ? ` \\\n  -H "Authorization: Bearer ${this.config.externalKey}"` : "";
      return `# 1. Open SSE stream:\ncurl -N ${base}/mcp/${token}/sse${authLine}\n\n` +
        `# 2. POST JSON-RPC request:\ncurl -X POST "${base}/mcp/${token}/messages?session=SESSION_ID" \\\n` +
        `  -H "Content-Type: application/json" \\\n` +
        auth +
        `  -d '{"jsonrpc":"2.0","id":1,"method":"tools/list"}'`;
    },
    transportHint() {
      return this.config.transport === "http" ? tt("mcp.transportHintHttp") : tt("mcp.transportHintSse");
    },
    scopeHint() {
      return this.config.scope === "remote"
        ? tt("mcp.scopeRemoteHint", { domain: store.mcpRemote?.domain || "", safe: store.mcpRemote?.safeNetwork || "safe" })
        : tt("mcp.scopeLocalHint");
    },
  },
  async mounted() {
    registerRouteRefresh("mcp", () => this.refreshTokens());
    await this.refreshTokens();
  },
  beforeUnmount() {
    unregisterRouteRefresh("mcp");
  },
  methods: {
    tt,
    canMutate,
    isAdmin,
    displayNameForUsername,
    onRowClick(row) {
      if (!store.isMobile) return;
      this.sheet = { visible: true, row };
    },
    onSheetSelect(item) {
      const row = this.sheet.row;
      this.sheet.visible = false;
      this.runRowAction(item, row);
    },
    rowActions(r) {
      if (!r) return [];
      const items = [
        { key: "cfg", label: tt("mcp.viewConfig"), icon: "Document" },
        { key: "log", label: tt("mcp.usageLog"), icon: "DataLine" },
      ];
      if (canMutate() && this.remotePublished) items.push({ key: "gen", label: tt("mcp.generateExternalKey"), icon: "Key" });
      if (canMutate()) items.push({ key: "del", label: tt("mcp.deleteToken"), icon: "Delete", danger: true });
      return items;
    },
    runRowAction(a, row) {
      if (!row) return;
      if (a.key === "cfg") this.showConfig(row);
      else if (a.key === "log") this.showUsage(row);
      else if (a.key === "gen") this.generateKey(row);
      else if (a.key === "del") this.deleteToken(row);
    },
    formatDate,
    expired(tk) {
      return tk.expiresAt && new Date(tk.expiresAt) < new Date();
    },
    async copy(text) {
      try {
        await copyText(text);
        ElMessage.success(tt("common.copied"));
      } catch {
        ElMessage.error(tt("common.copyFailed"));
      }
    },
    async refreshTokens() {
      try {
        store.mcpTokens = (await api("/api/mcp/tokens")) || [];
      } catch {
        store.mcpTokens = [];
      }
      try {
        store.mcpRemote = (await api("/api/mcp/remote")) || null;
      } catch {
        store.mcpRemote = null;
      }
    },
    async createToken() {
      if (!this.form.containerId) {
        if (!(store.containers || []).length) {
          try {
            await ElMessageBox.confirm(tt("mcp.noContainers"), tt("mcp.createToken"), {
              type: "warning",
              confirmButtonText: tt("mcp.goContainers"),
              cancelButtonText: tt("common.cancel"),
            });
          } catch {
            return;
          }
          this.$router.push("/containers");
          return;
        }
        ElMessage.warning(tt("mcp.selectContainerFirst"));
        return;
      }
      this.creating = true;
      try {
        const res = await api("/api/mcp/tokens", {
          method: "POST",
          body: JSON.stringify({
            containerId: this.form.containerId,
            label: this.form.label || "",
            expiresInHours: Number(this.form.expiresInHours) || 0,
          }),
        });
        ElMessage.success(tt("mcp.tokenCreated"));
        await this.refreshTokens();
        this.form = { containerId: "", label: "", expiresInHours: 0 };
        const created = (store.mcpTokens || []).find((tk) => tk.id === res.id);
        this.openConfigRaw(res.token, "", res.label || "", false, created ? created.onSafeNetwork : false, "local");
      } catch (err) {
        ElMessage.error(err.message || tt("mcp.createFail"));
      } finally {
        this.creating = false;
      }
    },
    showConfig(tk) {
      this.config = { ...this.config, visible: true, oldToken: true, name: tk.containerName, tokenId: tk.id };
    },
    async rotateToken(id) {
      try {
        await ElMessageBox.confirm(tt("mcp.rotateConfirm"), tt("mcp.rotateAndView"), {
          confirmButtonText: tt("common.confirm"),
          cancelButtonText: tt("common.cancel"),
          type: "warning",
        });
      } catch { return; }
      this.rotating = true;
      try {
        const res = await api(`/api/mcp/tokens/${id}/rotate`, { method: "POST" });
        await this.refreshTokens();
        const updated = (store.mcpTokens || []).find((x) => x.id === res.id);
        this.openConfigRaw(res.token, "", res.label || "", false, !!updated?.onSafeNetwork, "local");
      } catch (err) {
        ElMessage.error(err.message || tt("mcp.rotateFail"));
      } finally {
        this.rotating = false;
      }
    },
    openConfigRaw(token, externalKey, label, placeholder, onSafeNetwork, initialScope) {
      const remote = store.mcpRemote;
      const remoteBase = remote && remote.enabled && onSafeNetwork ? remote.baseUrl || "" : "";
      this.config = {
        visible: true,
        oldToken: false,
        placeholder,
        token,
        externalKey,
        name: "",
        label,
        onSafeNetwork,
        remoteBase,
        scope: remoteBase && initialScope === "remote" ? "remote" : "local",
        transport: "sse",
      };
    },
    async generateKey(tk) {
      try {
        await ElMessageBox.confirm(tt("mcp.generateExternalKeyConfirm", { name: tk.containerName }), tt("mcp.generateExternalKey"), {
          confirmButtonText: tt("common.confirm"),
          cancelButtonText: tt("common.cancel"),
        });
      } catch { return; }
      try {
        const res = await api(`/api/mcp/tokens/${tk.id}/rotate-external`, { method: "POST" });
        ElMessage.success(tt("mcp.externalKeyGenerated"));
        await this.refreshTokens();
        const updated = (store.mcpTokens || []).find((x) => x.id === res.id);
        this.openConfigRaw("", res.externalKey, res.label || tk.label || "", false, !!updated?.onSafeNetwork, "remote");
      } catch (err) {
        ElMessage.error(err.message || tt("mcp.generateExternalKeyFail"));
      }
    },
    async deleteToken(tk) {
      try {
        await ElMessageBox.confirm(tt("mcp.deleteConfirm", { name: tk.containerName }), tt("mcp.deleteToken"), {
          confirmButtonText: tt("common.confirm"),
          cancelButtonText: tt("common.cancel"),
          type: "warning",
        });
      } catch { return; }
      try {
        await api(`/api/mcp/tokens/${tk.id}`, { method: "DELETE" });
        ElMessage.success(tt("mcp.tokenDeleted"));
        await this.refreshTokens();
      } catch (err) {
        ElMessage.error(err.message || tt("mcp.tokenDeletedFail"));
      }
    },
    async showUsage(tk) {
      const seq = (this._usageSeq = (this._usageSeq || 0) + 1);
      this.usage = { visible: true, loading: true, error: "", rows: [], name: tk.containerName, label: tk.label };
      try {
        const rows = (await api(`/api/mcp/tokens/${tk.id}/usage?limit=200`)) || [];
        if (seq !== this._usageSeq) return;
        this.usage.rows = rows;
      } catch (err) {
        if (seq !== this._usageSeq) return;
        this.usage.error = err.message || tt("mcp.usageFail");
      } finally {
        if (seq === this._usageSeq) this.usage.loading = false;
      }
    },
    endpointFor(transport, base) {
      const token = this.config.token;
      return transport === "http" ? `${base}/mcp/${token}` : `${base}/mcp/${token}/sse`;
    },
  },
};
</script>

<style scoped>
.mcp-hero {
  display: flex;
  gap: 24px;
  align-items: center;
  justify-content: space-between;
  flex-wrap: wrap;
  background: linear-gradient(135deg, color-mix(in srgb, var(--brand) 14%, var(--card)), var(--card));
  border-color: var(--brand-tint-line);
}
.mcp-hero-copy { flex: 1; min-width: 260px; }
.mcp-hero h2 { margin: 4px 0 6px; font-size: 18px; }
.mcp-hero p { margin: 0; color: var(--muted); font-size: 13px; line-height: 1.6; }
.mcp-eyebrow { font-size: 11px; font-weight: 700; letter-spacing: 1.5px; text-transform: uppercase; color: var(--brand); }
.mcp-flow { display: flex; align-items: center; gap: 10px; flex-wrap: wrap; }
.mcp-step { display: flex; align-items: center; gap: 8px; padding: 8px 12px; border-radius: var(--radius-ctrl); background: var(--surface-subtle); border: 1px solid var(--line); font-size: 12.5px; font-weight: 600; }
.mcp-step strong { width: 20px; height: 20px; border-radius: 50%; background: var(--brand); color: #fff; display: inline-flex; align-items: center; justify-content: center; font-size: 11px; }
.mcp-step-arrow { color: var(--muted); }
.mcp-main-grid { display: grid; grid-template-columns: minmax(0, 1.45fr) minmax(0, 1fr); gap: var(--gap); align-items: start; }
.mcp-tool-grid { display: grid; grid-template-columns: repeat(auto-fill, minmax(220px, 1fr)); gap: 16px; }
.mcp-tool-group-title { margin: 0 0 8px; font-size: 12px; font-weight: 650; text-transform: uppercase; letter-spacing: 0.04em; color: var(--muted); }
.mcp-tool { margin-bottom: 8px; }
.mcp-tool-name { background: var(--brand-tint); color: var(--brand); border-radius: 4px; padding: 2px 6px; font-size: 11.5px; font-weight: 600; }
.mcp-tool-desc { display: block; color: var(--muted); font-size: 12px; margin-top: 2px; line-height: 1.45; }
.card-head h2 { flex: 1; }
.mcp-config-section { margin-bottom: 16px; }
.mcp-config-section h4 { margin: 0 0 8px; font-size: 13px; font-weight: 650; }
.mcp-transport-row { display: flex; align-items: center; justify-content: space-between; gap: 10px; margin-bottom: 8px; }
.mcp-transport-row h4 { margin: 0; }
.mcp-config-actions { margin-top: 8px; display: flex; justify-content: flex-end; }
.mcp-live-dot { position: relative; display: inline-block; width: 8px; height: 8px; border-radius: 50%; background: var(--ok); margin-right: 6px; }
.mcp-live-dot::after { content: ""; position: absolute; inset: 0; border-radius: 50%; background: color-mix(in srgb, var(--ok) 50%, transparent); animation: mcp-pulse 1.6s var(--ease-out) infinite; }
@keyframes mcp-pulse { from { transform: scale(1); opacity: 0.7; } to { transform: scale(2.4); opacity: 0; } }
.mcp-log-list { list-style: none; margin: 0; padding: 0; max-height: 50vh; overflow-y: auto; }
.mcp-log-list li { border-top: 1px solid var(--line); padding: 8px 0; }
.mcp-log-head { display: flex; justify-content: space-between; gap: 10px; }
.mcp-log-tool { background: var(--brand-tint); color: var(--brand); border-radius: 4px; padding: 1px 6px; font-size: 11.5px; }
.mcp-log-args { display: block; color: var(--muted); font-size: 11.5px; margin-top: 4px; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.primary-line { display: flex; align-items: center; }
.mcp-name { min-width: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; font-weight: 600; }
.sheet-meta { display: flex; flex-direction: column; gap: 3px; margin: 8px 0 12px; }
.sheet-meta-line { color: var(--muted); font-size: 12px; word-break: break-word; }
@media (max-width: 1000px) { .mcp-main-grid { grid-template-columns: minmax(0, 1fr); } }
</style>
