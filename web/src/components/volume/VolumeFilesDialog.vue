<template>
  <el-dialog :model-value="visible" :title="tt('volfiles.title', { name: display })" width="880px" top="4vh" append-to-body @update:model-value="onVisible">
    <div class="files-toolbar">
      <el-button v-if="canMutate()" type="primary" size="small" :title="tt('volfiles.uploadTitle')" :disabled="busy" @click="pick">{{ tt("volfiles.upload") }}</el-button>
      <input ref="picker" type="file" multiple hidden @change="onPicked" />
      <el-button v-if="canMutate()" size="small" icon="FolderAdd" :title="tt('volfiles.newFolder')" :disabled="busy" @click="newFolder">{{ tt("volfiles.newFolder") }}</el-button>
      <el-button v-if="canMutate()" size="small" type="danger" plain icon="Delete" :title="tt('volfiles.deleteTitle')" :disabled="busy || !selected.length" @click="deleteSelected">{{ tt("common.delete") }}</el-button>
      <el-button size="small" :disabled="busy || !path" @click="goUp">{{ tt("volfiles.up") }}</el-button>
      <el-button size="small" icon="Refresh" :loading="loading" @click="load" />
      <div class="pane-crumbs mono">
        <button type="button" class="crumb-btn" @click="open('')">/</button>
        <template v-for="(seg, idx) in crumbs" :key="idx">
          <button type="button" class="crumb-btn" @click="open(seg.path)">{{ seg.name }}</button>
          <span v-if="idx < crumbs.length - 1" class="crumb-sep">/</span>
        </template>
      </div>
      <el-input v-model="filter" size="small" prefix-icon="Search" :placeholder="tt('common.search')" clearable style="width: 170px" />
    </div>
    <p v-if="status" class="hint" style="margin: 0 0 8px">{{ status }}</p>
    <el-table v-loading="loading" :data="sortedItems" size="small" height="420" :empty-text="tt('volfiles.emptyFolder')" @selection-change="onSel">
      <el-table-column type="selection" width="36" />
      <el-table-column :label="tt('common.name')">
        <template #default="{ row }">
          <el-button v-if="row.dir" link class="file-name" :title="row.name" @click="open(row.path)">
            <el-icon class="file-icon folder"><FolderOpened /></el-icon>{{ row.name }}
          </el-button>
          <el-button v-else-if="isPreviewable(row)" link class="file-name" :title="row.name" @click="previewFile(row)">
            <el-icon class="file-icon"><Document /></el-icon>{{ row.name }}
          </el-button>
          <span v-else class="file-row-text ellipsis" :title="row.name">
            <el-icon class="file-icon"><Document /></el-icon>{{ row.name }}
          </span>
        </template>
      </el-table-column>
      <el-table-column :label="tt('common.size')" width="90">
        <template #default="{ row }">{{ row.dir ? "—" : fmtBytes(row.size) }}</template>
      </el-table-column>
      <el-table-column :label="tt('volfiles.colMode')" width="110">
        <template #default="{ row }"><span class="mono">{{ row.mode || "—" }}</span></template>
      </el-table-column>
      <el-table-column :label="tt('volfiles.colModified')" width="150">
        <template #default="{ row }">{{ fmtTime(row.modTime) }}</template>
      </el-table-column>
      <el-table-column width="90">
        <template #default="{ row }">
          <el-button link icon="Download" :title="tt('netdisk.download')" @click="download(row.path)" />
          <el-button v-if="canMutate()" link icon="Edit" :title="tt('netdisk.rename')" @click="rename(row)" />
        </template>
      </el-table-column>
    </el-table>

    <el-dialog v-model="preview.visible" :title="preview.name" width="680px" top="5vh" append-to-body>
      <div v-if="preview.loading" class="empty-state">{{ tt("common.loadingDots") }}</div>
      <div v-else-if="preview.isImage" class="preview-img-wrap">
        <img :src="preview.url" :alt="preview.name" class="preview-img" />
      </div>
      <code-block v-else :code="preview.text" :title="preview.name" max-height="420px" />
    </el-dialog>
  </el-dialog>
</template>

<script>
import { ElMessage, ElMessageBox } from "element-plus";
import { api, readCSRFCookie } from "@/api";
import { store, canMutate } from "@/store";
import { tt, errText } from "@/i18n";
import { uploadWithProgress } from "@/lib/upload.js";
import { hashFileCRC32 } from "@/lib/hashfile.js";
import { uploadLargeFile } from "@/lib/chunkupload.js";
import { showUploadOverlay } from "@/uploadOverlay";
import CodeBlock from "@/components/ui/CodeBlock.vue";

const CHUNK_THRESHOLD = 1 << 30;
const TEXT_EXTS = new Set(["txt", "md", "json", "yml", "yaml", "toml", "ini", "conf", "cfg", "log", "sh", "py", "js", "ts", "go", "css", "html", "xml", "csv", "env"]);
const IMG_EXTS = new Set(["png", "jpg", "jpeg", "gif", "webp", "svg"]);

export default {
  name: "VolumeFilesDialog",
  components: { CodeBlock },
  props: {
    visible: { type: Boolean, default: false },
    name: { type: String, default: "" },
    display: { type: String, default: "" },
  },
  data() {
    return {
      path: "",
      items: [],
      selected: [],
      filter: "",
      loading: false,
      status: "",
      busy: false,
      preview: { visible: false, name: "", loading: false, isImage: false, url: "", text: "" },
    };
  },
  computed: {
    crumbs() {
      const parts = (this.path || "").split("/").filter(Boolean);
      return parts.map((name, i) => ({ name, path: parts.slice(0, i + 1).join("/") }));
    },
    sortedItems() {
      const q = (this.filter || "").trim().toLowerCase();
      const list = (this.items || []).filter((r) => !q || (r.name || "").toLowerCase().includes(q));
      return list.slice().sort((a, b) => (a.dir === b.dir ? a.name.localeCompare(b.name) : a.dir ? -1 : 1));
    },
  },
  watch: {
    visible(v) {
      if (v) {
        this.path = "";
        this.items = [];
        this.selected = [];
        this.filter = "";
        this.status = "";
        this.load();
      }
    },
  },
  methods: {
    tt,
    canMutate,
    onVisible(v) {
      this.$emit("update:visible", v);
    },
    onSel(rows) {
      this.selected = rows.map((r) => r.path);
    },
    open(path) {
      this.path = path;
      this.filter = "";
      this.load();
    },
    goUp() {
      const parts = (this.path || "").split("/").filter(Boolean);
      parts.pop();
      this.path = parts.join("/");
      this.load();
    },
    extOf(name) {
      const i = String(name || "").lastIndexOf(".");
      return i >= 0 ? String(name).slice(i + 1).toLowerCase() : "";
    },
    isPreviewable(row) {
      if (row.dir || (row.size || 0) > 1024 * 1024) return false;
      const ext = this.extOf(row.name);
      return TEXT_EXTS.has(ext) || IMG_EXTS.has(ext);
    },
    async previewFile(row) {
      const ext = this.extOf(row.name);
      const url = `/api/volumes/files/download?name=${encodeURIComponent(this.name)}&path=${encodeURIComponent(row.path)}`;
      this.preview = { visible: true, name: row.name, loading: false, isImage: IMG_EXTS.has(ext), url, text: "" };
      if (!this.preview.isImage) {
        this.preview.loading = true;
        try {
          const res = await fetch(url, { credentials: "same-origin" });
          this.preview.text = await res.text();
        } catch (err) {
          this.preview.text = err.message;
        } finally {
          this.preview.loading = false;
        }
      }
    },
    download(path) {
      window.open(`/api/volumes/files/download?name=${encodeURIComponent(this.name)}&path=${encodeURIComponent(path)}`, "_blank");
    },
    async load() {
      this.loading = true;
      try {
        const res = await api(`/api/volumes/files?name=${encodeURIComponent(this.name)}&path=${encodeURIComponent(this.path)}`);
        this.path = res.path || this.path;
        this.items = res.items || [];
        this.status = "";
      } catch (err) {
        this.items = [];
        this.status = err.message;
      } finally {
        this.loading = false;
      }
    },
    async newFolder() {
      let input;
      try {
        ({ value: input } = await ElMessageBox.prompt(tt("netdisk.folderNamePrompt"), tt("volfiles.newFolder"), {
          confirmButtonText: tt("common.confirm"),
          cancelButtonText: tt("common.cancel"),
        }));
      } catch { return; }
      if (!input || !input.trim()) return;
      const dir = (this.path ? this.path + "/" : "") + input.trim();
      try {
        await api("/api/volumes/files/mkdir", { method: "POST", body: JSON.stringify({ name: this.name, path: dir }) });
        ElMessage.success(tt("volfiles.folderCreated"));
        await this.load();
      } catch (err) {
        ElMessage.error(errText(err));
      }
    },
    async deleteSelected() {
      const paths = [...this.selected];
      if (paths.length === 0) {
        ElMessage.info(tt("volfiles.selectFirst"));
        return;
      }
      try {
        await ElMessageBox.confirm(tt("volfiles.deleteConfirm", { n: paths.length }), tt("common.delete"), {
          confirmButtonText: tt("common.confirm"),
          cancelButtonText: tt("common.cancel"),
          type: "warning",
        });
      } catch { return; }
      try {
        await api("/api/volumes/files/delete", { method: "POST", body: JSON.stringify({ name: this.name, paths }) });
        ElMessage.success(tt("volfiles.deletedN", { n: paths.length }));
        await this.load();
      } catch (err) {
        ElMessage.error(errText(err));
      }
    },
    async rename(item) {
      let input;
      try {
        ({ value: input } = await ElMessageBox.prompt(tt("volfiles.newName"), tt("netdisk.rename"), {
          inputValue: item.name,
          confirmButtonText: tt("common.confirm"),
          cancelButtonText: tt("common.cancel"),
        }));
      } catch { return; }
      if (!input || !input.trim() || input.trim() === item.name) return;
      try {
        await api("/api/volumes/files/rename", { method: "POST", body: JSON.stringify({ name: this.name, path: item.path, newName: input.trim() }) });
        ElMessage.success(tt("volfiles.renamed"));
        await this.load();
      } catch (err) {
        ElMessage.error(errText(err));
      }
    },
    pick() {
      this.$refs.picker.click();
    },
    onPicked(e) {
      this.doUpload(e.target.files);
    },
    async doUpload(fileList) {
      const files = [...(fileList || [])];
      if (files.length === 0) return;
      const dir = this.path || "";
      this.status = tt("volfiles.uploading", { n: files.length });
      this.busy = true;
      let ok = 0;
      let failed = 0;
      const totalBytes = files.reduce((sum, f) => sum + (f.size || 0), 0);
      let baseBytes = 0;
      const overlay = showUploadOverlay();
      const batchStart = performance.now();
      try {
        for (let i = 0; i < files.length; i++) {
          if (overlay.signal.aborted) break;
          const file = files[i];
          overlay.setLabel(`${i + 1}/${files.length}: ${file.name}`);
          if ((file.size || 0) >= CHUNK_THRESHOLD) {
            const slot = overlay.addActive({ name: file.name, size: file.size });
            const sendLarge = () => uploadLargeFile(file, file.name, {
              base: "/api/volumes/files", dir, volume: this.name,
              csrfToken: readCSRFCookie() || store.csrfToken || "",
              signal: overlay.signal,
              onProgress: ({ loaded, total }) => {
                overlay.updateActive(slot, {
                  loaded, total,
                  percent: total > 0 ? Math.min(100, Math.round((loaded / total) * 100)) : 0,
                  speedBps: 0,
                });
                const elapsed = (performance.now() - batchStart) / 1000;
                overlay.updateOverall({
                  done: ok, failed, total: files.length,
                  loaded: baseBytes + loaded, bytesTotal: totalBytes,
                  speedBps: elapsed > 0 ? loaded / elapsed : 0,
                  percent: totalBytes > 0 ? Math.min(100, Math.round(((baseBytes + loaded) / totalBytes) * 100)) : 0,
                });
              },
            });
            try {
              await sendLarge();
              overlay.settleActive(slot, "done");
              ok++;
            } catch (err) {
              if (overlay.signal.aborted) break;
              failed++;
              overlay.markFailedWithRetry(slot, err.message, async () => {
                overlay.reactivate(slot, { name: file.name, size: file.size });
                failed = Math.max(0, failed - 1);
                await sendLarge().then(() => { overlay.settleActive(slot, "done"); ok++; });
                await this.load();
              });
            }
            baseBytes += file.size || 0;
            continue;
          }
          const clientCrc32 = (await hashFileCRC32(file)) || "";
          const slot = overlay.addActive({ name: file.name, size: file.size });
          const sendOne = async () => {
            const fd = new FormData();
            fd.append("name", this.name);
            fd.append("path", dir);
            fd.append("hashes", clientCrc32);
            fd.append("files", file, file.name);
            let resp;
            try {
              resp = await uploadWithProgress("/api/volumes/files/upload", fd, {
                csrfToken: readCSRFCookie() || store.csrfToken || "",
                signal: overlay.signal,
                onProgress: (p) => {
                  const fileTotal = file.size || 0;
                  const fileLoaded = p.total > 0 ? Math.min(fileTotal, Math.round(fileTotal * (p.loaded / p.total))) : 0;
                  overlay.updateActive(slot, {
                    loaded: fileLoaded,
                    total: fileTotal,
                    percent: fileTotal > 0 ? Math.min(100, Math.round((fileLoaded / fileTotal) * 100)) : 100,
                    speedBps: p.speedBps,
                  });
                  const loaded = baseBytes + fileLoaded;
                  const elapsed = (performance.now() - batchStart) / 1000;
                  overlay.updateOverall({
                    done: ok, failed, total: files.length, loaded, bytesTotal: totalBytes,
                    speedBps: elapsed > 0 ? loaded / elapsed : 0,
                    percent: totalBytes > 0 ? Math.min(100, Math.round((loaded / totalBytes) * 100)) : 0,
                  });
                },
              });
            } catch (err) {
              if (overlay.signal.aborted) return;
              failed++;
              overlay.markFailedWithRetry(slot, err.message, async () => {
                overlay.reactivate(slot, { name: file.name, size: file.size });
                failed = Math.max(0, failed - 1);
                await sendOne();
                await this.load();
              });
              return;
            }
            const r = (resp?.results?.[0]) || {};
            const serverCrc32 = (r.crc32 || "").toLowerCase();
            const okFile = !r.error && (!clientCrc32 || clientCrc32.toLowerCase() === serverCrc32);
            if (okFile) {
              overlay.settleActive(slot, "done");
              ok++;
            } else {
              failed++;
              const why = r.error || (clientCrc32 ? tt("netdisk.crc32Mismatch") : "Failed");
              overlay.markFailedWithRetry(slot, why, async () => {
                overlay.reactivate(slot, { name: file.name, size: file.size });
                failed = Math.max(0, failed - 1);
                await sendOne();
                await this.load();
              });
            }
          };
          await sendOne();
          baseBytes += file.size || 0;
        }
        overlay.finish();
        if (overlay.signal.aborted) ElMessage.error(tt("netdisk.uploadCancelled"));
        else ElMessage.success(tt("volfiles.uploadedN", { n: ok }));
        await this.load();
        this.status = "";
      } catch (err) {
        ElMessage.error(errText(err));
        this.status = err.message;
      } finally {
        this.busy = false;
        if (this.$refs.picker) this.$refs.picker.value = "";
      }
    },
    fmtBytes(n) {
      n = Number(n) || 0;
      if (n < 1024) return n + " B";
      if (n < 1024 * 1024) return (n / 1024).toFixed(1) + " KB";
      if (n < 1024 * 1024 * 1024) return (n / 1024 / 1024).toFixed(1) + " MB";
      return (n / 1024 / 1024 / 1024).toFixed(2) + " GB";
    },
    fmtTime(ts) {
      if (!ts) return "—";
      const d = new Date(ts);
      if (Number.isNaN(d.getTime())) return "—";
      return d.toLocaleString();
    },
  },
};
</script>

<style scoped>
.files-toolbar { display: flex; align-items: center; gap: 8px; margin-bottom: 10px; flex-wrap: wrap; }
.pane-crumbs { flex: 1; min-width: 120px; display: flex; align-items: center; gap: 2px; overflow-x: auto; font-size: 12px; color: var(--muted); white-space: nowrap; }
.crumb-btn { background: none; border: none; padding: 1px 4px; border-radius: 4px; color: var(--muted); cursor: pointer; font: inherit; }
.crumb-btn:hover { background: var(--hover); color: var(--brand); }
.crumb-sep { opacity: 0.5; }
.file-name { padding: 0; max-width: 100%; }
.file-name :deep(span) { display: inline-flex; align-items: center; min-width: 0; overflow: hidden; text-overflow: ellipsis; }
.file-row-text { display: inline-flex; align-items: center; max-width: 100%; }
.file-icon { margin-right: 6px; color: var(--muted); flex-shrink: 0; }
.file-icon.folder { color: var(--brand); }
.preview-img-wrap { display: flex; justify-content: center; background: var(--surface-subtle); border-radius: var(--radius-ctrl); padding: 12px; }
.preview-img { max-width: 100%; max-height: 60vh; object-fit: contain; }
</style>
