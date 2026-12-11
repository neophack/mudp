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
        <div v-if="config.oauthClientId && config.oauthClientSecret" class="mcp-config-section">
          <h4>{{ tt("mcp.oauthConnectTitle") }}</h4>
          <p class="hint">{{ tt("mcp.oauthConnectHint") }}</p>
          <code-block :code="oauthServerUrl" :title="tt('mcp.oauthServerUrl')" />
          <div style="margin-top: 8px">
            <code-block :code="config.oauthClientId" :title="tt('mcp.oauthClientId')" />
          </div>
          <div style="margin-top: 8px">
            <code-block :code="config.oauthClientSecret" :title="tt('mcp.oauthClientSecret')" />
          </div>
        </div>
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
        <div v-if="config.externalKey" class="mcp-config-section">
          <h4>{{ tt("mcp.oauthLoginKey") }}</h4>
          <p class="hint">{{ tt("mcp.oauthLoginKeyHint") }}</p>
          <code-block :code="config.externalKey" title="External Key" />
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
    title: "文件与二进制传输",
    tools: [
      { name: "read_file", desc: "读取文本文件（最大 10 MiB），支持行号区间切片与显示行号。" },
      { name: "write_file", desc: "创建、覆盖或追加文本文件；支持八进制权限 mode 与自动建父目录。" },
      { name: "edit_file", desc: "对已有文件进行精确的定向编辑（无需整体重写）。" },
      { name: "upload_file", desc: "写入二进制文件（base64，支持 mode、分片 append 至 64 MiB、SHA-256 校验）。" },
      { name: "download_file", desc: "读取二进制文件（支持 offset/length 分片、MIME/SHA-256 及原生图片预览）。" },
      { name: "HTTP /mcp/{token}/files", desc: "GET/PUT/POST 直传大体积二进制文件（最大 512 MiB，免 base64 开销）。" },
      { name: "stat_file / mkdir", desc: "查看文件/目录元数据，或在无需 shell 情况下递归创建目录。" },
      { name: "list_files / directory_tree", desc: "浏览单层目录或获取带深度限制的递归目录树。" },
      { name: "copy_file / move_file / delete_file", desc: "复制、移动/重命名或删除文件与目录（自动保护系统根目录）。" },
    ],
  },
  {
    title: "搜索与资源",
    tools: [
      { name: "glob", desc: "按名称或路径模式（支持 **）查找文件/目录。无需 find/shell。" },
      { name: "search_files", desc: "跨文件搜索文本或正则，自动跳过二进制文件并支持上下文行。" },
      { name: "MCP Resources", desc: "通过 container://info|stats|logs 与 container://file/{path} 直接读取资源。" },
    ],
  },
  {
    title: "容器与观测",
    tools: [
      { name: "exec_command", desc: "运行 shell 命令（支持 workdir、user、env、timeout）；返回输出与退出码。" },
      { name: "get_logs", desc: "获取容器日志，支持 tail、since、时间戳开关与关键词过滤。" },
      { name: "get_info / get_stats", desc: "查看容器详情与实时 CPU/内存/网络/磁盘/GPU 资源占用。" },
      { name: "list_processes / container_diff", desc: "查看运行中进程列表，或审计相对基础镜像的文件系统变更。" },
      { name: "start / stop / restart / pause / unpause", desc: "完整控制容器运行与暂停生命周期。" },
    ],
  },
];
const TOOL_GROUPS_EN = [
  {
    title: "Files & binary transfer",
    tools: [
      { name: "read_file", desc: "Read a text file (up to 10 MiB) with optional line range & line numbers." },
      { name: "write_file", desc: "Create, overwrite, or append a text file with optional octal mode." },
      { name: "edit_file", desc: "Make precise targeted edits to an existing file (no full rewrite)." },
      { name: "upload_file", desc: "Write binary files from base64 (mode, chunked append up to 64 MiB, SHA-256)." },
      { name: "download_file", desc: "Read binary files with offset/length chunking, MIME/SHA-256 & native image preview." },
      { name: "HTTP /mcp/{token}/files", desc: "Direct GET/PUT/POST binary streaming (up to 512 MiB, zero base64 overhead)." },
      { name: "stat_file / mkdir", desc: "Inspect file/dir metadata or create nested directories without a shell." },
      { name: "list_files / directory_tree", desc: "Browse a directory or retrieve a bounded recursive directory tree." },
      { name: "copy_file / move_file / delete_file", desc: "Copy, move/rename, or delete files and directories safely." },
    ],
  },
  {
    title: "Search & resources",
    tools: [
      { name: "glob", desc: "Find files/dirs by name or ** path pattern. Works without find/shell." },
      { name: "search_files", desc: "Search literal text or regex across files with context lines (skips binaries)." },
      { name: "MCP Resources", desc: "Read container://info|stats|logs and container://file/{path} directly." },
    ],
  },
  {
    title: "Containers & diagnostics",
    tools: [
      { name: "exec_command", desc: "Run shell commands with workdir, user, env & timeout; returns exit code." },
      { name: "get_logs", desc: "Fetch container logs with tail, since, timestamps toggle & keyword filter." },
      { name: "get_info / get_stats", desc: "Inspect container config and live CPU/mem/net/disk/GPU usage." },
      { name: "list_processes / container_diff", desc: "List running processes or inspect filesystem diff vs base image." },
      { name: "start / stop / restart / pause / unpause", desc: "Full container lifecycle and pause/resume control." },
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
        token: "", externalKey: "", oauthClientId: "", oauthClientSecret: "",
        name: "", label: "", tokenId: 0,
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
    oauthServerUrl() {
      const base = this.config.remoteBase || this.activeBase;
      return `${base}/mcp/${this.config.token}`;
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
      const authLine = this.config.scope === "remote" && this.config.externalKey
        ? ` \\\n  -H "Authorization: Bearer ${this.config.externalKey}"` : "";
      const binarySnip = `\n\n# Binary file upload / download (streaming, up to 512 MiB):\n` +
        `curl -X PUT "${base}/mcp/${token}/files?path=/workspace/app.bin&mode=0755" \\\n` +
        auth +
        `  --data-binary @./app.bin\n` +
        `curl -o app.bin "${base}/mcp/${token}/files?path=/workspace/app.bin"${authLine}`;
      if (this.config.transport === "http") {
        return `curl -X POST "${base}/mcp/${token}" \\\n` +
          `  -H "Content-Type: application/json" \\\n` +
          auth +
          `  -d '{"jsonrpc":"2.0","id":1,"method":"tools/list"}'` +
          binarySnip;
      }
      return `# 1. Open SSE stream:\ncurl -N ${base}/mcp/${token}/sse${authLine}\n\n` +
        `# 2. POST JSON-RPC request:\ncurl -X POST "${base}/mcp/${token}/messages?session=SESSION_ID" \\\n` +
        `  -H "Content-Type: application/json" \\\n` +
        auth +
        `  -d '{"jsonrpc":"2.0","id":1,"method":"tools/list"}'` +
        binarySnip;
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
        this.openConfigRaw(
          res.token,
          res.externalKey || "",
          res.label || "",
          false,
          created ? created.onSafeNetwork : false,
          "local",
          res.oauthClientId || "",
          res.oauthClientSecret || ""
        );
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
    openConfigRaw(token, externalKey, label, placeholder, onSafeNetwork, initialScope, oauthClientId = "", oauthClientSecret = "") {
      const remote = store.mcpRemote;
      const remoteBase = remote && remote.enabled && onSafeNetwork ? remote.baseUrl || "" : "";
      this.config = {
        visible: true,
        oldToken: false,
        placeholder,
        token,
        externalKey,
        oauthClientId,
        oauthClientSecret,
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
.mcp-tool-grid { display: grid; grid-template-columns: repeat(auto-fill, minmax(220px, 1fr)); gap: 12px; }
.mcp-tool-group { background: var(--surface-subtle); border: 1px solid var(--line); border-radius: var(--radius-ctrl); padding: 12px 14px; }
.mcp-tool-group-title { margin: 0 0 10px; font-size: 11.5px; font-weight: 700; text-transform: uppercase; letter-spacing: 0.05em; color: var(--muted); }
.mcp-tool { padding: 6px 0; }
.mcp-tool + .mcp-tool { border-top: 1px dashed var(--line); }
.mcp-tool-name { background: var(--brand-tint); color: var(--brand); border-radius: 4px; padding: 2px 6px; font-size: 11.5px; font-weight: 600; }
.mcp-tool-desc { display: block; color: var(--muted); font-size: 12px; margin-top: 3px; line-height: 1.45; }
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
