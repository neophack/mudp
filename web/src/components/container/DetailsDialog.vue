<template>
  <el-dialog :model-value="visible" :title="tt('details.title', { name: title })" width="760px" top="4vh" append-to-body @update:model-value="onVisible">
    <div v-if="!loaded" class="empty-state">{{ tt("common.loadingDots") }}</div>
    <template v-else-if="i">
      <div class="quick-jump-bar">
        <el-button size="small" icon="Document" @click="jump('logs')">{{ tt("containers.actLogs") }}</el-button>
        <el-button v-if="i.state === 'running' && canMutate()" size="small" icon="Monitor" @click="jump('terminal')">{{ tt("containers.actConsole") }}</el-button>
        <el-button size="small" icon="FolderOpened" @click="jump('files')">{{ tt("containers.actFiles") }}</el-button>
        <el-button v-if="i.state === 'running'" size="small" icon="DataLine" @click="jump('stats')">{{ tt("containers.actStats") }}</el-button>
        <div class="spacer"></div>
        <el-button v-if="canMutate()" size="small" :title="tt('details.dupTitle')" @click="duplicate">{{ tt("details.duplicate") }}</el-button>
        <el-button v-if="canMutate() && isAdmin()" size="small" :title="tt('details.commitTitle')" @click="commit">{{ tt("details.commit") }}</el-button>
      </div>

      <dl class="detail">
        <dt>{{ tt("details.colName") }}</dt><dd>{{ i.name }}</dd>
        <dt>{{ tt("details.colId") }}</dt>
        <dd class="mono copy-row">
          <span>{{ i.id }}</span>
          <el-button link size="small" icon="CopyDocument" :title="tt('common.copy')" @click="copyVal(i.id)" />
        </dd>
        <dt>{{ tt("details.colState") }}</dt>
        <dd>
          <el-tag size="small" :type="i.state === 'running' ? 'success' : 'info'">{{ i.state }}</el-tag>
        </dd>
        <dt>{{ tt("details.colImage") }}</dt><dd class="mono">{{ i.imageName || i.image }}</dd>
        <dt>{{ tt("details.colCreated") }}</dt><dd>{{ i.createdAt ? new Date(i.createdAt * 1000).toLocaleString() : "-" }}</dd>
        <dt>{{ tt("details.colGpu") }}</dt><dd>{{ i.gpu || "none" }}</dd>
        <dt>{{ tt("details.colRunAs") }}</dt><dd>{{ i.user || "image default" }}</dd>
        <dt>{{ tt("details.colIp") }}</dt>
        <dd class="mono copy-row">
          <span>{{ i.ipAddress || "-" }}</span>
          <el-button v-if="i.ipAddress" link size="small" icon="CopyDocument" :title="tt('common.copy')" @click="copyVal(i.ipAddress)" />
        </dd>
        <dt>{{ tt("details.colEntrypoint") }}</dt><dd class="mono">{{ (i.entrypoint || []).join(" ") || "-" }}</dd>
        <dt>{{ tt("details.colCommand") }}</dt><dd class="mono">{{ (i.cmd || []).join(" ") || "-" }}</dd>
        <dt>{{ tt("details.colPorts") }}</dt>
        <dd>
          <template v-if="(i.ports || []).length">
            <span v-for="(p, idx) in i.ports" :key="idx">
              {{ p.hostPort ? `${p.hostPort}:${p.privatePort}/${p.type}` : `${p.privatePort}/${p.type}` }}
              <span v-if="p.forwarded" class="hint">(mudp forward)</span>
              <span v-if="idx < i.ports.length - 1">, </span>
            </span>
          </template>
          <template v-else>-</template>
        </dd>
        <dt>{{ tt("details.colMounts") }}</dt>
        <dd>{{ (i.mounts || []).map((m) => `${m.source} → ${m.target} (${m.type}, ${m.readOnly ? "ro" : "rw"})`).join(", ") || "-" }}</dd>
      </dl>

      <section class="sub-panel detail-settings">
        <div class="card-head">
          <h2>{{ tt("details.colEnvironment") }}</h2>
          <el-input v-model="envFilter" size="small" prefix-icon="Search" :placeholder="tt('common.search')" clearable style="width: 190px" />
        </div>
        <code-block v-if="(i.env || []).length" :code="filteredEnv" :title="`${filteredEnvCount} / ${(i.env || []).length}`" max-height="200px" />
        <p v-else class="hint" style="margin: 0">—</p>
      </section>

      <section class="sub-panel detail-settings">
        <div class="card-head">
          <h2>{{ tt("details.settings") }}</h2>
          <el-button v-if="canMutate()" type="primary" size="small" :loading="saving" @click="saveSettings">{{ tt("common.save") }}</el-button>
        </div>
        <div class="field-label">{{ tt("create.restartPolicy") }}</div>
        <el-select v-if="canMutate()" v-model="editRestart" size="small" style="width: 100%">
          <el-option value="unless-stopped" :label="tt('create.policyUnlessStopped')" />
          <el-option value="always" :label="tt('create.policyAlways')" />
          <el-option value="on-failure" :label="tt('create.policyOnFailure')" />
          <el-option value="no" :label="tt('create.policyNo')" />
        </el-select>
        <div v-else>{{ i.restartPolicy || "-" }}</div>
        <div class="field-label" style="margin-top: 12px">{{ tt("create.networks") }}</div>
        <el-checkbox-group v-if="availNetworks.length" v-model="editNetworks" class="check-grid">
          <el-checkbox
            v-for="n in availNetworks"
            :key="n.fullName || n.name"
            :value="n.fullName || n.name"
            :disabled="!canMutate() || isLocked(n)"
          >
            {{ n.name }}
            <span v-if="originOf(n)" class="hint">({{ originOf(n) }})</span>
            <span v-if="isLocked(n)" class="hint">· {{ tt("create.networkNotInPool") }}</span>
          </el-checkbox>
        </el-checkbox-group>
        <p v-else class="hint">{{ tt("details.noCustomNets") }}</p>
        <p class="hint" style="margin-top: 8px; margin-bottom: 0">{{ tt("details.netHint") }}</p>
      </section>

      <section class="sub-panel detail-settings">
        <el-collapse @change="onRawExpand">
          <el-collapse-item :title="tt('details.rawJson')" name="raw">
            <p v-if="!rawJson" class="hint">{{ tt("details.rawHint") }}</p>
            <code-block v-else :code="rawJson" title="docker inspect" max-height="340px" />
          </el-collapse-item>
        </el-collapse>
      </section>
    </template>
    <div v-else class="error-box">✗ {{ error }}</div>
  </el-dialog>
</template>

<script>
import { ElMessage, ElMessageBox } from "element-plus";
import { api, copyText } from "@/api";
import { store, isAdmin, canMutate, refreshSection } from "@/store";
import { tt, errText } from "@/i18n";
import CodeBlock from "@/components/ui/CodeBlock.vue";

export default {
  name: "DetailsDialog",
  components: { CodeBlock },
  props: {
    visible: { type: Boolean, default: false },
    id: { type: String, default: "" },
    title: { type: String, default: "" },
  },
  emits: ["update:visible", "open-tool"],
  data() {
    return {
      i: null,
      error: "",
      loaded: false,
      editRestart: "unless-stopped",
      editNetworks: [],
      envFilter: "",
      saving: false,
      rawJson: "",
      loadSeq: 0,
    };
  },
  computed: {
    pool() {
      const img = (store.images || []).find((im) => im.name === (this.i?.imageName || this.i?.image));
      const p = img && img.preset;
      return p && p.selectableNetworks && p.selectableNetworks.length ? new Set(p.selectableNetworks) : null;
    },
    availNetworks() {
      return (store.networks || []).filter((n) => n.attachable);
    },
    filteredEnvLines() {
      const list = this.i?.env || [];
      const q = this.envFilter.trim().toLowerCase();
      if (!q) return list;
      return list.filter((e) => e.toLowerCase().includes(q));
    },
    filteredEnvCount() {
      return this.filteredEnvLines.length;
    },
    filteredEnv() {
      return this.filteredEnvLines.join("\n") || "—";
    },
  },
  watch: {
    visible(v) {
      if (v) {
        this.envFilter = "";
        this.load();
      } else {
        this.i = null;
        this.rawJson = "";
      }
    },
  },
  methods: {
    tt,
    isAdmin,
    canMutate,
    onVisible(v) {
      this.$emit("update:visible", v);
    },
    jump(kind) {
      this.$emit("update:visible", false);
      this.$emit("open-tool", { kind, id: this.id, title: this.title });
    },
    async copyVal(text) {
      try {
        await copyText(text);
        ElMessage.success(tt("common.copied"));
      } catch {
        ElMessage.error(tt("common.copyFailed"));
      }
    },
    async load() {
      const seq = ++this.loadSeq;
      this.loaded = false;
      this.error = "";
      try {
        const i = await api("/api/containers/inspect?id=" + encodeURIComponent(this.id));
        if (seq !== this.loadSeq) return;
        this.i = i;
        this.editRestart = (i.restartPolicy || "unless-stopped").toLowerCase();
        const current = new Set((i.networks || []).map((n) => n.name));
        this.editNetworks = this.availNetworks
          .filter((n) => current.has(n.name) || current.has(n.fullName || n.name))
          .map((n) => n.fullName || n.name);
      } catch (err) {
        if (seq !== this.loadSeq) return;
        this.error = err.message;
        this.i = null;
      } finally {
        if (seq === this.loadSeq) this.loaded = true;
      }
    },
    originOf(n) {
      return n.system ? "system" : n.external ? "host" : n.shared ? "shared" : "";
    },
    isLocked(n) {
      return !!this.pool && !this.pool.has(n.fullName || n.name);
    },
    async onRawExpand(names) {
      if (!names || !names.includes("raw") || this.rawJson) return;
      try {
        const res = await fetch("/api/containers/inspect/raw?id=" + encodeURIComponent(this.id), { credentials: "same-origin" });
        const text = await res.text();
        let pretty = text;
        try { pretty = JSON.stringify(JSON.parse(text), null, 2); } catch { /* not JSON */ }
        this.rawJson = pretty;
      } catch (err) {
        this.rawJson = "✗ " + err.message;
      }
    },
    async saveSettings() {
      this.saving = true;
      try {
        await api("/api/containers/update", {
          method: "POST",
          body: JSON.stringify({ id: this.id, restartPolicy: this.editRestart, networks: this.editNetworks }),
        });
        ElMessage.success(tt("details.settingsSaved"));
      } catch (err) {
        ElMessage.error(errText(err));
      } finally {
        this.saving = false;
      }
    },
    async duplicate() {
      const base = this.i?.name ? String(this.i.name).replace(/-?copy.*$/i, "") : "container";
      let newName;
      try {
        ({ value: newName } = await ElMessageBox.prompt(tt("details.dupPrompt"), tt("details.duplicate"), {
          inputValue: base + "-copy",
          confirmButtonText: tt("common.confirm"),
          cancelButtonText: tt("common.cancel"),
        }));
      } catch { return; }
      if (!newName || !newName.trim()) return;
      try {
        await api("/api/containers/duplicate", {
          method: "POST",
          body: JSON.stringify({ id: this.id, name: newName.trim() }),
        });
        await refreshSection("containers");
        ElMessage.success(tt("details.duplicated"));
        this.$emit("update:visible", false);
      } catch (err) {
        ElMessage.error(errText(err));
      }
    },
    async commit() {
      let name;
      let tag;
      try {
        ({ value: name } = await ElMessageBox.prompt(tt("details.commitPrompt"), tt("details.commit"), {
          inputValue: this.i?.imageName || "my-image",
          confirmButtonText: tt("common.confirm"),
          cancelButtonText: tt("common.cancel"),
        }));
      } catch { return; }
      if (!name || !name.trim()) return;
      try {
        ({ value: tag } = await ElMessageBox.prompt(tt("details.commitTagPrompt"), tt("details.commit"), {
          inputValue: "latest",
          confirmButtonText: tt("common.confirm"),
          cancelButtonText: tt("common.cancel"),
        }));
      } catch { tag = "latest"; }
      try {
        const res = await api("/api/containers/commit", {
          method: "POST",
          body: JSON.stringify({ id: this.id, name: name.trim(), tag: (tag || "").trim(), comment: "" }),
        });
        ElMessage.success(tt("details.committedAs", { name: res.name }));
        await refreshSection("images");
      } catch (err) {
        ElMessage.error(errText(err));
      }
    },
  },
};
</script>

<style scoped>
.quick-jump-bar { display: flex; align-items: center; gap: 6px; flex-wrap: wrap; margin-bottom: 14px; padding-bottom: 10px; border-bottom: 1px solid var(--line); }
dl.detail { display: grid; grid-template-columns: max-content 1fr; gap: 8px 18px; margin: 0 0 16px; font-size: 13px; padding: 12px 14px; background: var(--surface-subtle); border: 1px solid var(--line); border-radius: var(--radius-ctrl); }
dl.detail dt { color: var(--muted); font-weight: 500; }
dl.detail dd { margin: 0; word-break: break-word; }
.copy-row { display: inline-flex; align-items: center; gap: 6px; }
.detail-settings { margin-bottom: 12px; }
.card-head { display: flex; align-items: center; gap: 10px; margin-bottom: 10px; }
.card-head h2 { font-size: 13.5px; margin: 0; flex: 1; }
.check-grid { display: flex; flex-wrap: wrap; gap: 6px 14px; }
.field-label { margin-bottom: 6px; font-size: 12.5px; font-weight: 600; color: var(--muted); }
</style>
