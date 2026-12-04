<template>
  <el-dialog :model-value="visible" :title="tt('netdisk.pickTitle', { action, n: paths.length })" width="740px" top="5vh" append-to-body @update:model-value="$emit('update:visible', $event)">
    <p class="hint">{{ tt("netdisk.pickHint", { disk: diskLabel.toLowerCase() }) }}</p>
    <div class="picker-layout">
      <aside class="picker-tree">
        <button class="picker-tree-item" :class="{ active: targetDisk === 'netdisk' }" type="button" @click="switchDisk('netdisk')">{{ tt("netdisk.myNetdisk") }}</button>
        <button v-if="backupConfigured" class="picker-tree-item" :class="{ active: targetDisk === 'backup' }" type="button" @click="switchDisk('backup')">{{ tt("netdisk.backupDisk") }}</button>
        <button v-if="sourceDisk !== 'shareddisk' && sharedDiskConfigured" class="picker-tree-item" :class="{ active: targetDisk === 'shareddisk' }" type="button" @click="switchDisk('shareddisk')">{{ tt("netdisk.modeSharedDisk") }}</button>
      </aside>
      <section class="picker-main">
        <div class="picker-toolbar">
          <el-button size="small" :disabled="upDisabled" @click="goUp">{{ tt("netdisk.pickUp") }}</el-button>
          <div class="picker-crumbs mono">
            <button type="button" class="crumb-btn" :disabled="targetDisk === 'shareddisk' && !isAdminUser()" @click="open('')">/</button>
            <template v-for="(seg, idx) in crumbs" :key="idx">
              <button type="button" class="crumb-btn" @click="open(seg.path)">{{ seg.name }}</button>
              <span v-if="idx < crumbs.length - 1" class="crumb-sep">/</span>
            </template>
          </div>
          <el-button size="small" icon="Refresh" :loading="loading" @click="load(path)" />
          <el-button size="small" @click="mkdir">{{ tt("netdisk.pickNewFolder") }}</el-button>
        </div>
        <div class="picker-search">
          <el-input v-model="filter" size="small" prefix-icon="Search" :placeholder="tt('common.search')" clearable />
        </div>
        <div class="picker-list">
          <div v-if="loading" class="picker-empty">{{ tt("netdisk.pickLoading") }}</div>
          <div v-else-if="error" class="picker-empty">{{ error }}</div>
          <template v-else>
            <div
              v-for="f in filteredFolders"
              :key="f.path"
              class="picker-row"
              :class="{ disabled: move && paths.includes(f.path) }"
              @click="!(move && paths.includes(f.path)) && open(f.path)"
            >
              <el-icon class="picker-folder-icon"><FolderOpened /></el-icon>
              <span class="picker-folder-name" :title="f.name">{{ f.name }}</span>
            </div>
            <div v-if="!filteredFolders.length" class="picker-empty">{{ tt("netdisk.pickNoSubfolders") }}</div>
          </template>
        </div>
      </section>
    </div>
    <p class="hint" style="margin: 10px 0 0">{{ hint }}</p>
    <template #footer>
      <el-button @click="$emit('update:visible', false)">{{ tt("netdisk.pickCancel") }}</el-button>
      <el-button type="primary" :loading="confirming" :disabled="alreadyHere || confirming" @click="confirm">{{ tt("netdisk.pickConfirm", { action }) }}</el-button>
    </template>
  </el-dialog>
</template>

<script>
import { ElMessage, ElMessageBox } from "element-plus";
import { api } from "@/api";
import { store } from "@/store";
import { tt, errText } from "@/i18n";

export default {
  name: "FolderPicker",
  props: {
    visible: { type: Boolean, default: false },
    move: { type: Boolean, default: false },
    paths: { type: Array, default: () => [] },
    sourceDisk: { type: String, default: "netdisk" },
  },
  data() {
    return {
      path: "",
      folders: [],
      filter: "",
      targetDisk: "netdisk",
      loading: false,
      error: "",
      confirming: false,
      loadSeq: 0,
      sharedDiskResolved: false,
      sharedDiskOwnFolder: "",
    };
  },
  computed: {
    action() {
      return this.move ? tt("netdisk.move") : tt("netdisk.copy");
    },
    crumbs() {
      const parts = (this.path || "").split("/").filter(Boolean);
      return parts.map((name, i) => ({ name, path: parts.slice(0, i + 1).join("/") }));
    },
    filteredFolders() {
      const q = (this.filter || "").trim().toLowerCase();
      if (!q) return this.folders;
      return this.folders.filter((f) => (f.name || "").toLowerCase().includes(q));
    },
    diskLabel() {
      return this.targetDisk === "backup" ? tt("netdisk.backupDisk")
        : this.targetDisk === "shareddisk" ? tt("netdisk.modeSharedDisk")
        : tt("netdisk.myNetdisk");
    },
    backupConfigured() {
      return !!store.me?.backupConfigured;
    },
    sharedDiskConfigured() {
      return !!store.me?.sharedDiskConfigured;
    },
    upDisabled() {
      if (this.targetDisk === "shareddisk" && !this.isAdminUser()) {
        return this.path === this.sharedDiskOwnFolder;
      }
      return !this.path;
    },
    alreadyHere() {
      if (!this.move || this.targetDisk !== this.sourceDisk) return false;
      return this.paths.every((p) => (p || "").split("/").filter(Boolean).slice(0, -1).join("/") === this.path);
    },
    hint() {
      return this.alreadyHere ? tt("netdisk.pickAlreadyHere") : tt("netdisk.pickDest", { path: this.path });
    },
  },
  watch: {
    visible(v) {
      if (v) {
        this.targetDisk = this.sourceDisk === "shareddisk" ? "netdisk" : this.sourceDisk;
        this.path = this.targetDisk === this.sourceDisk ? (store.netdisk?.path || "") : "";
        this.filter = "";
        this.sharedDiskResolved = false;
        this.sharedDiskOwnFolder = "";
        this.confirming = false;
        this.load(this.path);
      }
    },
  },
  methods: {
    tt,
    isAdminUser() {
      return store.me?.role === "admin";
    },
    switchDisk(disk) {
      if (disk === this.targetDisk) return;
      this.targetDisk = disk;
      this.path = "";
      this.filter = "";
      this.sharedDiskResolved = false;
      this.sharedDiskOwnFolder = "";
      this.load("");
    },
    open(path) {
      this.filter = "";
      this.load(path);
    },
    goUp() {
      const parts = this.path.split("/").filter(Boolean);
      parts.pop();
      this.load(parts.join("/"));
    },
    async loadPickerSharedDiskTarget() {
      this.loading = true;
      this.error = "";
      try {
        const rootData = await api("/api/shareddisk?path=");
        this.sharedDiskOwnFolder = rootData.ownFolder || "";
        this.sharedDiskResolved = true;
        if (this.isAdminUser()) {
          this.path = "";
          this.folders = (rootData.items || []).filter((f) => f.dir);
        } else {
          const own = this.sharedDiskOwnFolder;
          this.path = own;
          const ownData = own ? await api(`/api/shareddisk?path=${encodeURIComponent(own)}`) : rootData;
          this.folders = (ownData.items || []).filter((f) => f.dir);
        }
      } catch (err) {
        this.error = err.message;
      } finally {
        this.loading = false;
      }
    },
    async load(path) {
      if (this.targetDisk === "shareddisk" && !this.sharedDiskResolved) {
        await this.loadPickerSharedDiskTarget();
        return;
      }
      const seq = ++this.loadSeq;
      this.path = path;
      this.loading = true;
      this.error = "";
      try {
        const url = this.targetDisk === "backup"
          ? `/api/netdisk/backup/browse?path=${encodeURIComponent(path)}`
          : this.targetDisk === "shareddisk"
            ? `/api/shareddisk?path=${encodeURIComponent(path)}`
            : `/api/netdisk?path=${encodeURIComponent(path)}`;
        const data = await api(url);
        if (seq !== this.loadSeq) return;
        this.folders = (data.items || []).filter((f) => f.dir);
      } catch (err) {
        if (seq !== this.loadSeq) return;
        this.error = err.message;
      } finally {
        if (seq === this.loadSeq) this.loading = false;
      }
    },
    async mkdir() {
      let name;
      try {
        ({ value: name } = await ElMessageBox.prompt(tt("netdisk.newFolderNamePrompt"), tt("netdisk.pickNewFolder"), {
          confirmButtonText: tt("common.confirm"),
          cancelButtonText: tt("common.cancel"),
        }));
      } catch { return; }
      if (!name) return;
      try {
        const endpoint = this.targetDisk === "backup" ? "/api/netdisk/backup/mkdir"
          : this.targetDisk === "shareddisk" ? "/api/shareddisk/mkdir"
          : "/api/netdisk/mkdir";
        await api(endpoint, { method: "POST", body: JSON.stringify({ path: [this.path, name].filter(Boolean).join("/") }) });
        ElMessage.success(tt("netdisk.folderCreated"));
        await this.load(this.path);
      } catch (err) {
        ElMessage.error(errText(err));
      }
    },
    confirm() {
      if (this.confirming) return;
      this.confirming = true;
      const items = this.paths.map((p) => ({ from: p, to: this.path }));
      this.$emit("update:visible", false);
      this.$emit("confirm", { items, targetDisk: this.targetDisk, move: this.move });
    },
  },
};
</script>

<style scoped>
.picker-layout { display: flex; gap: 14px; min-height: 320px; }
.picker-tree { display: flex; flex-direction: column; gap: 4px; width: 150px; flex-shrink: 0; }
.picker-tree-item {
  border: 1px solid var(--line);
  background: var(--card);
  border-radius: 8px;
  padding: 8px 10px;
  cursor: pointer;
  font-size: 13px;
  text-align: left;
  color: var(--ink);
}
.picker-tree-item.active { border-color: var(--brand); color: var(--brand); background: var(--brand-tint); }
.picker-main { flex: 1; min-width: 0; display: flex; flex-direction: column; }
.picker-toolbar { display: flex; align-items: center; gap: 6px; margin-bottom: 6px; flex-wrap: wrap; }
.picker-crumbs { flex: 1; min-width: 100px; display: flex; align-items: center; gap: 2px; overflow-x: auto; font-size: 12px; color: var(--muted); white-space: nowrap; }
.crumb-btn { background: none; border: none; padding: 1px 4px; border-radius: 4px; color: var(--muted); cursor: pointer; font: inherit; }
.crumb-btn:hover { background: var(--hover); color: var(--brand); }
.crumb-sep { opacity: 0.5; }
.picker-search { margin-bottom: 6px; }
.picker-list { border: 1px solid var(--line); border-radius: 8px; flex: 1; overflow-y: auto; max-height: 300px; padding: 6px; }
.picker-row { display: flex; align-items: center; gap: 8px; padding: 7px 8px; border-radius: 6px; cursor: pointer; }
.picker-row:hover { background: var(--hover); }
.picker-row.disabled { opacity: 0.45; cursor: not-allowed; }
.picker-folder-icon { color: var(--brand); flex-shrink: 0; }
.picker-folder-name { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; font-size: 13px; }
.picker-empty { color: var(--muted); text-align: center; padding: 24px 0; font-size: 12.5px; }
@media (max-width: 640px) {
  .picker-layout { flex-direction: column; min-height: 0; }
  .picker-tree { width: auto; flex-direction: row; flex-wrap: wrap; }
  .picker-tree-item { flex: 1; text-align: center; white-space: nowrap; }
}
</style>
