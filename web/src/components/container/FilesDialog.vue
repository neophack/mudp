<template>
  <!-- Dual-pane file explorer: container filesystem (left) ↔ user netdisk (right). -->
  <el-dialog :model-value="visible" :title="tt('files.title', { name: title })" width="980px" top="4vh" append-to-body @update:model-value="onVisible">
    <div class="files-toolbar">
      <el-button type="primary" size="small" :title="tt('files.copyToNetdiskTitle')" :disabled="busy" @click="copy('to-netdisk')">{{ tt("files.copyToNetdisk") }}</el-button>
      <el-button type="primary" size="small" :title="tt('files.copyToContainerTitle')" :disabled="busy" @click="copy('to-container')">{{ tt("files.copyToContainer") }}</el-button>
      <span class="hint">{{ status }}</span>
    </div>
    <div class="files-panes">
      <section class="files-pane">
        <div class="pane-head">
          <h3>{{ tt("files.container") }}</h3>
          <div class="pane-crumbs mono">
            <button type="button" class="crumb-btn" @click="openDir('container', '/')">/</button>
            <template v-for="(seg, idx) in containerCrumbs" :key="idx">
              <button type="button" class="crumb-btn" @click="openDir('container', seg.path)">{{ seg.name }}</button>
              <span v-if="idx < containerCrumbs.length - 1" class="crumb-sep">/</span>
            </template>
          </div>
          <el-button size="small" @click="goUp('container')">{{ tt("files.up") }}</el-button>
          <el-button size="small" icon="Refresh" :loading="container.loading" @click="loadContainer" />
        </div>
        <div class="pane-search">
          <el-input v-model="container.filter" size="small" prefix-icon="Search" :placeholder="tt('common.search')" clearable />
        </div>
        <el-table v-loading="container.loading" :data="filteredContainer" size="small" height="360" :empty-text="tt('files.emptyFolder')" @selection-change="(rows) => onSel('container', rows)">
          <el-table-column type="selection" width="36" />
          <el-table-column :label="tt('common.name')">
            <template #default="{ row }">
              <el-button v-if="row.dir" link class="file-name" :title="row.name" @click="openDir('container', row.path)">
                <el-icon class="file-icon folder"><FolderOpened /></el-icon>{{ row.name }}
              </el-button>
              <span v-else class="file-row-text ellipsis" :title="row.name">
                <el-icon class="file-icon"><Document /></el-icon>{{ row.name }}
              </span>
            </template>
          </el-table-column>
          <el-table-column :label="tt('common.size')" width="88">
            <template #default="{ row }">{{ row.dir ? "—" : fmtBytes(row.size) }}</template>
          </el-table-column>
          <el-table-column :label="tt('files.colMode')" width="96">
            <template #default="{ row }"><span class="mono">{{ row.mode || "—" }}</span></template>
          </el-table-column>
          <el-table-column :label="tt('files.colModified')" width="144">
            <template #default="{ row }">{{ fmtTime(row.modTime) }}</template>
          </el-table-column>
          <el-table-column width="46">
            <template #default="{ row }">
              <el-button link icon="Download" :title="tt('netdisk.download')" @click="downloadFile(row.path)" />
            </template>
          </el-table-column>
        </el-table>
      </section>

      <section class="files-pane">
        <div class="pane-head">
          <h3>{{ tt("files.netdisk") }}</h3>
          <div class="pane-crumbs mono">
            <button type="button" class="crumb-btn" @click="openDir('netdisk', '')">/</button>
            <template v-for="(seg, idx) in netdiskCrumbs" :key="idx">
              <button type="button" class="crumb-btn" @click="openDir('netdisk', seg.path)">{{ seg.name }}</button>
              <span v-if="idx < netdiskCrumbs.length - 1" class="crumb-sep">/</span>
            </template>
          </div>
          <el-button size="small" @click="goUp('netdisk')">{{ tt("files.up") }}</el-button>
          <el-button size="small" icon="Refresh" :loading="netdisk.loading" @click="loadNetdisk" />
        </div>
        <div class="pane-search">
          <el-input v-model="netdisk.filter" size="small" prefix-icon="Search" :placeholder="tt('common.search')" clearable />
        </div>
        <el-table v-loading="netdisk.loading" :data="filteredNetdisk" size="small" height="360" :empty-text="tt('files.emptyFolder')" @selection-change="(rows) => onSel('netdisk', rows)">
          <el-table-column type="selection" width="36" />
          <el-table-column :label="tt('common.name')">
            <template #default="{ row }">
              <el-button v-if="row.dir" link class="file-name" :title="row.name" @click="openDir('netdisk', row.path)">
                <el-icon class="file-icon folder"><FolderOpened /></el-icon>{{ row.name }}
              </el-button>
              <span v-else class="file-row-text ellipsis" :title="row.name">
                <el-icon class="file-icon"><Document /></el-icon>{{ row.name }}
              </span>
            </template>
          </el-table-column>
          <el-table-column :label="tt('common.size')" width="88">
            <template #default="{ row }">{{ row.dir ? "—" : fmtBytes(row.size) }}</template>
          </el-table-column>
          <el-table-column :label="tt('files.colMode')" width="96">
            <template #default="{ row }"><span class="mono">{{ row.mode || "—" }}</span></template>
          </el-table-column>
          <el-table-column :label="tt('files.colModified')" width="144">
            <template #default="{ row }">{{ fmtTime(row.modTime) }}</template>
          </el-table-column>
        </el-table>
      </section>
    </div>
  </el-dialog>
</template>

<script>
import { ElMessage } from "element-plus";
import { api } from "@/api";
import { tt, errText } from "@/i18n";

export default {
  name: "FilesDialog",
  props: {
    visible: { type: Boolean, default: false },
    id: { type: String, default: "" },
    title: { type: String, default: "" },
  },
  data() {
    return {
      container: { path: "/", items: [], selected: [], filter: "", loading: false },
      netdisk: { path: "", items: [], selected: [], filter: "", loading: false },
      status: "",
      busy: false,
      containerSeq: 0,
      netdiskSeq: 0,
    };
  },
  computed: {
    containerCrumbs() {
      const parts = (this.container.path || "/").split("/").filter(Boolean);
      return parts.map((name, i) => ({ name, path: "/" + parts.slice(0, i + 1).join("/") }));
    },
    netdiskCrumbs() {
      const parts = (this.netdisk.path || "").split("/").filter(Boolean);
      return parts.map((name, i) => ({ name, path: parts.slice(0, i + 1).join("/") }));
    },
    filteredContainer() {
      return this.filterSort(this.container.items, this.container.filter);
    },
    filteredNetdisk() {
      return this.filterSort(this.netdisk.items, this.netdisk.filter);
    },
  },
  watch: {
    visible(v) {
      if (v) {
        this.container = { path: "/", items: [], selected: [], filter: "", loading: false };
        this.netdisk = { path: "", items: [], selected: [], filter: "", loading: false };
        this.status = "";
        this.loadContainer();
        this.loadNetdisk();
      }
    },
  },
  methods: {
    tt,
    onVisible(v) {
      this.$emit("update:visible", v);
    },
    filterSort(items, q) {
      const needle = (q || "").trim().toLowerCase();
      const list = (items || []).filter((r) => !needle || (r.name || "").toLowerCase().includes(needle));
      return list.slice().sort((a, b) => (a.dir === b.dir ? a.name.localeCompare(b.name) : a.dir ? -1 : 1));
    },
    onSel(side, rows) {
      this[side].selected = rows.map((r) => r.path);
    },
    openDir(side, path) {
      if (side === "container") {
        this.container.path = path;
        this.container.filter = "";
        this.loadContainer();
      } else {
        this.netdisk.path = path;
        this.netdisk.filter = "";
        this.loadNetdisk();
      }
    },
    goUp(side) {
      const p = this[side];
      const parts = (p.path || "").split("/").filter(Boolean);
      parts.pop();
      if (side === "container") {
        p.path = "/" + parts.join("/");
        this.loadContainer();
      } else {
        p.path = parts.join("/");
        this.loadNetdisk();
      }
    },
    async loadContainer() {
      const seq = ++this.containerSeq;
      this.container.loading = true;
      try {
        const res = await api(`/api/containers/files/list?id=${encodeURIComponent(this.id)}&path=${encodeURIComponent(this.container.path)}`);
        if (seq !== this.containerSeq) return;
        this.container.path = res.path || this.container.path;
        this.container.items = res.items || [];
        this.status = "";
      } catch (err) {
        if (seq !== this.containerSeq) return;
        this.container.items = [];
        this.status = err.message;
      } finally {
        if (seq === this.containerSeq) this.container.loading = false;
      }
    },
    async loadNetdisk() {
      const seq = ++this.netdiskSeq;
      this.netdisk.loading = true;
      try {
        const res = await api(`/api/netdisk?path=${encodeURIComponent(this.netdisk.path)}`);
        if (seq !== this.netdiskSeq) return;
        this.netdisk.path = res.path || "";
        this.netdisk.items = res.items || [];
        this.status = "";
      } catch (err) {
        if (seq !== this.netdiskSeq) return;
        this.netdisk.items = [];
        this.status = err.message;
      } finally {
        if (seq === this.netdiskSeq) this.netdisk.loading = false;
      }
    },
    downloadFile(path) {
      window.open(`/api/containers/files/download?id=${encodeURIComponent(this.id)}&path=${encodeURIComponent(path)}`, "_blank");
    },
    async copy(direction) {
      const fromContainer = direction === "to-netdisk";
      const from = fromContainer ? this.container : this.netdisk;
      const destDir = fromContainer
        ? String(this.netdisk.path || "").replace(/^\/+/, "")
        : (p => (p ? (p.startsWith("/") ? p : "/" + p) : "/"))(String(this.container.path || "").trim());
      const paths = [...from.selected];
      if (paths.length === 0) {
        ElMessage.info(tt("files.selectFirst"));
        return;
      }
      this.busy = true;
      this.status = fromContainer ? tt("files.copyingToNetdisk") : tt("files.copyingToContainer");
      try {
        const res = await api("/api/containers/files/copy", {
          method: "POST",
          body: JSON.stringify({ id: this.id, direction, paths, destDir }),
        });
        ElMessage.success(tt("files.copiedN", { n: res.copied ?? paths.length }));
        await Promise.all([this.loadContainer(), this.loadNetdisk()]);
        this.status = "";
      } catch (err) {
        ElMessage.error(errText(err));
        this.status = err.message;
      } finally {
        this.busy = false;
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
.files-toolbar { display: flex; align-items: center; gap: 10px; margin-bottom: 10px; }
.files-panes { display: grid; grid-template-columns: minmax(0, 1fr) minmax(0, 1fr); gap: 14px; }
.pane-head { display: flex; align-items: center; gap: 6px; margin-bottom: 6px; }
.pane-head h3 { margin: 0; font-size: 13.5px; flex-shrink: 0; }
.pane-crumbs { flex: 1; min-width: 0; display: flex; align-items: center; gap: 2px; overflow-x: auto; font-size: 12px; color: var(--muted); white-space: nowrap; }
.crumb-btn { background: none; border: none; padding: 1px 4px; border-radius: 4px; color: var(--muted); cursor: pointer; font: inherit; }
.crumb-btn:hover { background: var(--hover); color: var(--brand); }
.crumb-sep { opacity: 0.5; }
.pane-search { margin-bottom: 6px; }
.file-name { padding: 0; max-width: 100%; }
.file-name :deep(span) { display: inline-flex; align-items: center; min-width: 0; overflow: hidden; text-overflow: ellipsis; }
.file-row-text { display: inline-flex; align-items: center; max-width: 100%; }
.file-icon { margin-right: 6px; color: var(--muted); flex-shrink: 0; }
.file-icon.folder { color: var(--brand); }
@media (max-width: 900px) {
  .files-panes { grid-template-columns: minmax(0, 1fr); }
}
</style>
