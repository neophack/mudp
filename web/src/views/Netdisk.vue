<template>
  <div class="stack">
    <div
      class="card netdisk-card"
      :class="{ 'drag-over': dragging && mode === 'netdisk' && canMutate() }"
      @dragenter.prevent="onDragEnter"
      @dragover.prevent
      @dragleave.prevent="onDragLeave"
      @drop.prevent="onDrop"
    >
      <div v-if="dragging && mode === 'netdisk' && canMutate()" class="drop-curtain" aria-hidden="true">
        <div class="drop-curtain-box">
          <el-icon :size="28"><Upload /></el-icon>
          <span>{{ tt("netdisk.upload") }}</span>
        </div>
      </div>

      <!-- Row 1: Disk switcher + counts + primary actions -->
      <div class="netdisk-toolbar">
        <div class="netdisk-title">
          <div class="filter-pills" role="tablist">
            <button class="filter-pill" :class="{ active: mode === 'netdisk' }" role="tab" @click="switchMode('netdisk')">{{ tt("netdisk.modeNetdisk") }}</button>
            <button v-if="backupConfigured" class="filter-pill" :class="{ active: mode === 'backup' }" role="tab" @click="switchMode('backup')">{{ tt("netdisk.modeBackup") }}</button>
            <button v-if="sharedDiskConfigured" class="filter-pill" :class="{ active: mode === 'shareddisk' }" role="tab" @click="switchMode('shareddisk')">{{ tt("netdisk.modeSharedDisk") }}</button>
          </div>
          <span class="netdisk-count tabular">{{ tt("netdisk.counts", { folders: folderCount, files: fileCount }) }}</span>
        </div>

        <div class="netdisk-actions">
          <el-button v-if="canMkdir" size="small" @click="mkdir">
            <el-icon style="margin-right: 4px"><FolderAdd /></el-icon>{{ tt("netdisk.newFolder") }}
          </el-button>
          <template v-if="canMutate() && mode === 'netdisk'">
            <el-button v-if="backupConfigured" size="small" :loading="backingUp" @click="triggerBackup">
              {{ tt("jobs.backup") }}
            </el-button>
            <el-button size="small" type="primary" @click="pickFiles">
              <el-icon style="margin-right: 4px"><Upload /></el-icon>{{ tt("netdisk.upload") }}
            </el-button>
            <el-button size="small" type="primary" plain @click="pickFolder">{{ tt("netdisk.folder") }}</el-button>
            <input ref="filePicker" type="file" multiple hidden @change="onFilesPicked" />
            <input ref="folderPicker" type="file" webkitdirectory directory multiple hidden @change="onFilesPicked" />
          </template>
        </div>
      </div>

      <!-- Mode tabs for netdisk (Files / My Links / All Links) -->
      <el-tabs v-if="mode === 'netdisk'" v-model="activeTab" class="page-tabs netdisk-tabs">
        <el-tab-pane :label="tt('netdisk.allFiles')" name="files" />
        <el-tab-pane :label="`${tt('netdisk.externalLinks')} (${shares.length})`" name="myLinks" />
        <el-tab-pane v-if="isAdmin()" :label="`${tt('netdisk.allExternalLinks')} (${adminShares.length})`" name="allLinks" />
      </el-tabs>

      <!-- Files tab (or backup/shareddisk mode) -->
      <template v-if="mode !== 'netdisk' || activeTab === 'files'">
        <div v-if="canMutate() && selection.length" class="batch-bar netdisk-batch-bar">
          <span class="batch-count">{{ tt("containers.selectedN", { n: selection.length }) }}</span>
          <div class="batch-actions">
            <el-button size="small" @click="batchCopyMove(false)">{{ tt("netdisk.copyN", { n: selection.length }) }}</el-button>
            <el-button size="small" :disabled="!allOwn" :title="!allOwn ? tt('netdisk.batchMixedForeign') : ''" @click="batchCopyMove(true)">{{ tt("netdisk.moveN", { n: selection.length }) }}</el-button>
            <el-button v-if="mode === 'netdisk'" size="small" @click="batchShare">{{ tt("netdisk.shareN", { n: selection.length }) }}</el-button>
            <el-button v-if="mode !== 'shareddisk'" size="small" type="primary" plain @click="batchDownload">{{ tt("netdisk.downloadN", { n: selection.length }) }}</el-button>
            <el-button size="small" type="danger" plain :disabled="!allOwn" :title="!allOwn ? tt('netdisk.batchMixedForeign') : ''" @click="batchDelete">{{ tt("netdisk.deleteN", { n: selection.length }) }}</el-button>
            <el-button link size="small" @click="clearSelection">{{ tt("common.cancel") }}</el-button>
          </div>
        </div>

        <div v-if="mode === 'backup' && backupWarning" class="netdisk-hint warn">{{ backupWarning }}</div>
        <div v-if="mode === 'shareddisk'" class="netdisk-hint">{{ tt("netdisk.sharedDiskHint") }}</div>

        <!-- Row 2: Navigation + Breadcrumbs + Quota -->
        <div class="netdisk-pathbar">
          <div class="netdisk-nav">
            <el-button size="small" :disabled="!canBack" :title="tt('netdisk.navBack')" :aria-label="tt('netdisk.navBack')" @click="goBack"><v-icon name="nav-back" :size="15" /></el-button>
            <el-button size="small" :disabled="!canForward" :title="tt('netdisk.navForward')" :aria-label="tt('netdisk.navForward')" @click="goForward"><v-icon name="nav-forward" :size="15" /></el-button>
            <el-button size="small" :disabled="!path" :title="tt('netdisk.up')" @click="goUp">{{ tt("netdisk.up") }}</el-button>
          </div>
          <div class="netdisk-crumbs">
            <el-button link size="small" @click="navigate('')">{{ tt("netdisk.allFiles") }}</el-button>
            <template v-for="(crumb, i) in crumbs" :key="i">
              <span class="crumb-sep">/</span>
              <el-button link size="small" @click="navigate(crumb.path)">{{ crumb.name }}</el-button>
            </template>
          </div>

          <div class="netdisk-used tabular">
            <template v-if="quota && quota.totalBytes > 0">
              <span>{{ fmtBytes(quota.usedBytes || 0) }} / {{ fmtBytes(quota.totalBytes) }}</span>
              <span class="quota-bar"><span :class="{ 'is-danger': quotaPct >= 95, 'is-warn': quotaPct >= 80 && quotaPct < 95 }" :style="{ width: quotaPct + '%' }"></span></span>
              <span>{{ quotaPct }}%</span>
            </template>
            <template v-else-if="quota && quota.diskFreeBytes != null">
              <span>{{ fmtBytes(quota.usedBytes || 0) }} · {{ fmtBytes(quota.diskFreeBytes) }}</span>
            </template>
            <template v-else>
              <span>{{ fmtBytes(quota?.usedBytes || 0) }}</span>
            </template>
            <span v-if="quota?.usedEstimating" class="hint" style="margin-left: 4px">{{ tt("netdisk.estimating") }}</span>
          </div>
        </div>

        <!-- Row 3: Type filters + Search + Sort -->
        <div class="netdisk-filter-row">
          <div class="filter-pills">
            <button
              v-for="f in typeFilters"
              :key="f.key"
              type="button"
              class="filter-pill"
              :class="{ active: typeFilter === f.key }"
              @click="typeFilter = f.key; page = 1"
            >{{ f.label }}</button>
          </div>
          <div class="netdisk-sort">
            <el-input v-model="searchQuery" size="small" :placeholder="tt('common.search')" prefix-icon="Search" clearable style="width: 170px" @input="page = 1" />
            <el-radio-group v-model="sortKey" size="small" @change="onSortChange">
              <el-radio-button value="name">{{ tt("netdisk.sortName") }}</el-radio-button>
              <el-radio-button value="time">{{ tt("netdisk.sortTime") }}</el-radio-button>
            </el-radio-group>
            <el-button size="small" :title="sortDirTitle" :aria-label="sortDirTitle" @click="toggleSortDir">
              <v-icon :name="sortDir === 'asc' ? 'sort-asc' : 'sort-desc'" :size="15" />
            </el-button>
          </div>
        </div>

        <el-alert v-if="truncated" type="warning" :closable="false" style="margin-bottom: 10px" :title="tt('netdisk.truncatedHint', { n: items.length })" />

        <el-table
          ref="table"
          v-loading="loading"
          :data="pagedItems"
          size="small"
          :empty-text="tt('netdisk.noFiles')"
          row-key="path"
          :row-class-name="s.isMobile ? 'row-tappable' : ''"
          @selection-change="onSelectionChange"
          @row-click="onRowClick"
        >
          <el-table-column v-if="canMutate() && !s.isMobile" type="selection" width="40" reserve-selection />
          <el-table-column :label="tt('common.name')" :min-width="s.isMobile ? 150 : 280">
            <template #default="{ row }">
              <div class="netdisk-file">
                <span class="netdisk-icon" v-html="iconSvg(row)"></span>
                <div class="netdisk-file-text">
                  <div v-if="s.isMobile" class="primary-line name-link name-mobile" :title="row.name">{{ row.name }}</div>
                  <el-button v-else-if="row.dir" link class="name-link" :title="row.name" @click.stop="navigate(row.path)">{{ row.name }}</el-button>
                  <el-button v-else-if="previewKind(row.name) && mode !== 'shareddisk'" link class="name-link" :title="row.name" @click.stop="openViewer(row)">{{ row.name }}</el-button>
                  <a v-else-if="!row.dir && mode !== 'shareddisk'" class="name-link ellipsis" :href="downloadHref(row)" :title="row.name" @click.stop>{{ row.name }}</a>
                  <span v-else class="name-link ellipsis" :title="row.name">{{ row.name }}</span>
                  <div class="netdisk-file-meta">{{ row.dir ? "-" : fmtBytes(row.size) }} · {{ fmtDate(row.modTime) }}</div>
                </div>
              </div>
            </template>
          </el-table-column>
          <el-table-column v-if="!s.isMobile" :label="tt('common.size')" width="110" class-name="netdisk-size-col" label-class-name="netdisk-size-col">
            <template #default="{ row }">{{ row.dir ? "-" : fmtBytes(row.size) }}</template>
          </el-table-column>
          <el-table-column v-if="!s.isMobile" :label="tt('netdisk.colModified')" width="160" class-name="netdisk-time-col" label-class-name="netdisk-time-col">
            <template #default="{ row }"><span :title="new Date(row.modTime).toLocaleString()">{{ fmtDate(row.modTime) }}</span></template>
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
        <el-pagination
          v-if="sortedItems.length > pageSize"
          v-model:current-page="page"
          class="netdisk-pager"
          size="small"
          layout="prev, pager, next"
          :page-size="pageSize"
          :total="sortedItems.length"
        />
      </template>

      <!-- My External Links tab -->
      <template v-else-if="mode === 'netdisk' && activeTab === 'myLinks'">
        <el-table :data="shares" size="small" :empty-text="tt('netdisk.noExternalLinks')" :row-class-name="({ row }) => [row.expired ? 'row-muted' : '', s.isMobile ? 'row-tappable' : ''].join(' ')" @row-click="onShareRowClick">
          <el-table-column :label="tt('common.name')" :min-width="s.isMobile ? 150 : 180">
            <template #default="{ row }">
              <div class="primary-line" :title="row.name + ((row.paths || []).length ? ' · ' + row.paths.join(', ') : '')">{{ row.name }}</div>
              <div class="secondary-line" :title="(row.paths || []).join(', ')">{{ (row.paths || []).join(", ") }}</div>
            </template>
          </el-table-column>
          <el-table-column v-if="!s.isMobile" :label="tt('netdisk.colLink')" min-width="240">
            <template #default="{ row }">
              <a :href="shareLink(row)" target="_blank" class="share-link ellipsis" :title="shareLink(row)" @click.stop>{{ shareLink(row) }}</a>
            </template>
          </el-table-column>
          <el-table-column :label="tt('netdisk.colExpires')" :width="s.isMobile ? 100 : 165">
            <template #default="{ row }">
              <el-tag v-if="row.permanent" size="small">{{ tt("netdisk.permanent") }}</el-tag>
              <el-tag v-else-if="row.expired" size="small" type="danger">{{ tt("netdisk.expired") }}</el-tag>
              <span v-else>{{ row.expiresAt ? new Date(row.expiresAt).toLocaleString() : tt("netdisk.7days") }}</span>
            </template>
          </el-table-column>
          <el-table-column v-if="!s.isMobile" :label="tt('netdisk.colAccess')" width="110">
            <template #default="{ row }">
              <span>{{ row.hasPassword ? tt("netdisk.protected") : tt("netdisk.public") }}</span>
            </template>
          </el-table-column>
          <el-table-column v-if="!s.isMobile" :label="tt('common.actions')" width="150" fixed="right">
            <template #default="{ row }">
              <el-button link size="small" @click="copyShare(row)">{{ tt("common.copy") }}</el-button>
              <el-button link size="small" class="danger-text" @click="deleteShare(row)">{{ tt("common.delete") }}</el-button>
            </template>
          </el-table-column>
        </el-table>
      </template>

      <!-- All External Links (Admin) tab -->
      <template v-else-if="mode === 'netdisk' && isAdmin() && activeTab === 'allLinks'">
        <div class="toolbar" style="margin-bottom: 10px">
          <div class="spacer"></div>
          <el-button size="small" type="danger" plain :disabled="!adminShareSelection.length" @click="deleteAdminShares">{{ tt("netdisk.deleteSelected") }}</el-button>
        </div>
        <el-table ref="adminSharesTable" :data="adminShares" size="small" :empty-text="tt('netdisk.noExternalLinks')" :row-class-name="({ row }) => (row.expired ? 'row-muted' : '')" @selection-change="onAdminShareSelection">
          <el-table-column type="selection" width="40" />
          <el-table-column v-if="!s.isMobile" :label="tt('netdisk.colOwner')" width="130">
            <template #default="{ row }"><span class="primary-line" :title="displayNameForUsername(row.owner) || String(row.ownerId)">{{ displayNameForUsername(row.owner) || row.ownerId }}</span></template>
          </el-table-column>
          <el-table-column :label="tt('common.name')" min-width="170">
            <template #default="{ row }">
              <div class="primary-line" :title="row.name">{{ row.name }}</div>
              <div class="secondary-line" :title="(row.paths || []).join(', ')">{{ (row.paths || []).join(", ") }}</div>
            </template>
          </el-table-column>
          <el-table-column v-if="!s.isMobile" :label="tt('netdisk.colLink')" min-width="240">
            <template #default="{ row }">
              <a :href="shareLink(row)" target="_blank" class="share-link ellipsis" :title="shareLink(row)">{{ shareLink(row) }}</a>
            </template>
          </el-table-column>
          <el-table-column :label="tt('netdisk.colExpires')" :width="s.isMobile ? 100 : 165">
            <template #default="{ row }">
              <el-tag v-if="row.permanent" size="small">{{ tt("netdisk.permanent") }}</el-tag>
              <el-tag v-else-if="row.expired" size="small" type="danger">{{ tt("netdisk.expired") }}</el-tag>
              <span v-else>{{ row.expiresAt ? new Date(row.expiresAt).toLocaleString() : tt("netdisk.7days") }}</span>
            </template>
          </el-table-column>
          <el-table-column v-if="!s.isMobile" :label="tt('netdisk.colAccess')" width="110">
            <template #default="{ row }">{{ row.hasPassword ? tt("netdisk.protected") : tt("netdisk.public") }}</template>
          </el-table-column>
        </el-table>
      </template>
    </div>

    <action-sheet
      v-model:visible="sheet.visible"
      :title="sheet.row?.name || ''"
      :subtitle="sheetSubtitle"
      :items="sheetItems"
      :columns="4"
      @select="onSheetSelect"
    />
    <action-sheet
      v-model:visible="shareSheet.visible"
      :title="shareSheet.row?.name || ''"
      :subtitle="shareSheet.row?.expired ? tt('netdisk.expired') : ''"
      :items="[{ key: 'copy', label: tt('common.copy'), icon: 'CopyDocument' }, { key: 'delete', label: tt('common.delete'), icon: 'Delete', danger: true }]"
      :columns="4"
      @select="onShareSheetSelect"
    />

    <folder-picker
      v-model:visible="picker.visible"
      :move="picker.move"
      :paths="picker.paths"
      :source-disk="picker.sourceDisk"
      @confirm="onPickerConfirm"
    />
    <share-dialog
      v-model:visible="share.visible"
      :paths="share.paths"
      :name="share.name"
      @done="refresh"
    />
    <viewer-dialog
      v-model:visible="viewer.visible"
      :path="viewer.path"
      @update:path="viewer.path = $event"
      :from-backup="viewer.fromBackup"
      :playlist="videoPlaylist"
    />
  </div>
</template>

<script>
import { ElMessage, ElMessageBox } from "element-plus";
import { api, copyText } from "@/api";
import { store, canMutate, isAdmin, displayNameForUsername } from "@/store";
import { tt, errText } from "@/i18n";
import { actionsWidth } from "@/rowActions";
import { fmtBytes, joinPath } from "@/lib/common.js";
import { fileIconSvg } from "@/lib/fileicon.js";
import { beginLocalCopy } from "@/overlays";
import { uploadFilesHandler, dropStream, isUploading } from "@/netdiskUpload";
import { registerRouteRefresh, unregisterRouteRefresh } from "@/refresh";
import FolderPicker from "@/components/netdisk/FolderPicker.vue";
import ShareDialog from "@/components/netdisk/ShareDialog.vue";
import ViewerDialog from "@/components/netdisk/ViewerDialog.vue";
import ActionSheet from "@/components/ActionSheet.vue";
import VIcon from "@/components/VIcon.vue";
import { previewKind } from "@/lib/preview.js";

const PAGE_SIZE = 100;
const SORT_STORAGE_KEY = "mudp:netdisk-sort";

function loadSortPref() {
  try {
    const saved = JSON.parse(localStorage.getItem(SORT_STORAGE_KEY) || "null");
    if ((saved?.key === "name" || saved?.key === "time") && (saved?.dir === "asc" || saved?.dir === "desc")) return saved;
  } catch { /* fallback */ }
  return { key: "name", dir: "asc" };
}

export default {
  name: "Netdisk",
  components: { ActionSheet, FolderPicker, ShareDialog, ViewerDialog, VIcon },
  data() {
    const sort = loadSortPref();
    return {
      s: store,
      mode: "netdisk",
      activeTab: "files",
      searchQuery: "",
      typeFilter: "all",
      backingUp: false,
      modeState: {
        netdisk: { path: "", selection: [] },
        backup: { path: "", selection: [] },
        shareddisk: { path: "", selection: [] },
      },
      items: [],
      page: 1,
      pageSize: PAGE_SIZE,
      sortKey: sort.key,
      sortDir: sort.dir,
      truncated: false,
      quota: null,
      navHistory: [],
      navIndex: -1,
      loading: false,
      refreshSeq: 0,
      shares: [],
      adminShares: [],
      backupWarning: "",
      ownFolder: "",
      selection: [],
      adminShareSelection: [],
      dragging: false,
      dragDepth: 0,
      picker: { visible: false, move: false, paths: [], sourceDisk: "netdisk" },
      share: { visible: false, paths: [], name: "" },
      viewer: { visible: false, path: "", fromBackup: false },
      sheet: { visible: false, row: null },
      shareSheet: { visible: false, row: null },
    };
  },
  computed: {
    path() {
      return this.modeState[this.mode].path;
    },
    backupConfigured() {
      return !!store.me?.backupConfigured;
    },
    sharedDiskConfigured() {
      return !!store.me?.sharedDiskConfigured;
    },
    canBack() {
      return this.navIndex > 0;
    },
    canForward() {
      return this.navIndex >= 0 && this.navIndex < this.navHistory.length - 1;
    },
    sortDirTitle() {
      return this.sortDir === "asc" ? tt("netdisk.sortAsc") : tt("netdisk.sortDesc");
    },
    quotaPct() {
      const q = this.quota;
      if (!q || !q.totalBytes) return 0;
      return Math.min(100, Math.round(((q.usedBytes || 0) / q.totalBytes) * 100));
    },
    typeFilters() {
      return [
        { key: "all", label: tt("netdisk.typeAll") },
        { key: "dirs", label: tt("netdisk.typeFolders") },
        { key: "images", label: tt("netdisk.typeImages") },
        { key: "videos", label: tt("netdisk.typeVideos") },
        { key: "docs", label: tt("netdisk.typeDocs") },
      ];
    },
    sortedItems() {
      const sign = this.sortDir === "desc" ? -1 : 1;
      const byName = (a, b) => String(a.name || "").localeCompare(String(b.name || ""), undefined, { numeric: true, sensitivity: "base" });
      const byTime = (a, b) => (Date.parse(a.modTime) || 0) - (Date.parse(b.modTime) || 0);
      const q = (this.searchQuery || "").trim().toLowerCase();
      const filtered = (this.items || []).filter((it) => {
        if (q && !String(it.name || "").toLowerCase().includes(q)) return false;
        if (this.typeFilter === "dirs") return !!it.dir;
        if (this.typeFilter === "images") return !it.dir && previewKind(it.name) === "image";
        if (this.typeFilter === "videos") return !it.dir && previewKind(it.name) === "video";
        if (this.typeFilter === "docs") {
          const k = previewKind(it.name);
          return !it.dir && ["pdf", "markdown", "text", "json", "csv", "docx", "xlsx"].includes(k);
        }
        return true;
      });
      return filtered.sort((a, b) => {
        if (a.dir !== b.dir) return a.dir ? -1 : 1;
        if (this.sortKey === "time") return sign * byTime(a, b) || byName(a, b);
        return sign * byName(a, b);
      });
    },
    videoPlaylist() {
      return this.sortedItems.filter((f) => !f.dir && previewKind(f.name) === "video").map((f) => f.path);
    },
    pagedItems() {
      const start = (this.page - 1) * PAGE_SIZE;
      return this.sortedItems.slice(start, start + PAGE_SIZE);
    },
    sheetSubtitle() {
      const r = this.sheet.row;
      if (!r) return "";
      return (r.dir ? tt("netdisk.folder") : fmtBytes(r.size)) + " · " + this.fmtDate(r.modTime);
    },
    sheetItems() {
      return this.rowActions(this.sheet.row);
    },
    actionsColWidth() {
      let n = 0;
      const seen = new Set();
      for (const row of this.sortedItems) {
        const key = this.mode + "|" + (this.mode === "shareddisk" && this.isOwnSharedDiskRow(row) ? "own" : "");
        if (seen.has(key)) continue;
        seen.add(key);
        n = Math.max(n, this.rowActions(row).length);
      }
      return actionsWidth(n);
    },
    fileCount() {
      return this.items.filter((f) => !f.dir).length;
    },
    folderCount() {
      return this.items.length - this.fileCount;
    },
    crumbs() {
      const parts = (this.path || "").split("/").filter(Boolean);
      const out = [];
      let acc = "";
      for (const part of parts) {
        acc = joinPath(acc, part);
        out.push({ name: part, path: acc });
      }
      return out;
    },
    canMkdir() {
      if (!canMutate()) return false;
      if (this.mode !== "shareddisk") return true;
      if (isAdmin()) return true;
      const own = this.ownFolder;
      if (!own) return false;
      const segs = (this.path || "").split("/").filter(Boolean);
      return segs.length > 0 && segs[0] === own;
    },
    allOwn() {
      if (this.mode !== "shareddisk" || isAdmin()) return true;
      const own = this.ownFolder;
      return this.selection.every((p) => own && (p || "").split("/")[0] === own);
    },
  },
  mounted() {
    registerRouteRefresh("netdisk", () => {
      if (!isUploading()) this.refresh();
    });
    this.pushHistory(this.mode, this.path);
    this.refresh();
  },
  beforeUnmount() {
    unregisterRouteRefresh("netdisk");
  },
  methods: {
    tt,
    canMutate,
    isAdmin,
    displayNameForUsername,
    previewKind,
    fmtBytes,
    iconSvg(row) {
      return fileIconSvg(row.name, row.dir);
    },
    fmtDate(ts) {
      const d = new Date(ts);
      if (Number.isNaN(d.getTime())) return "-";
      const pad = (n) => String(n).padStart(2, "0");
      return `${d.toLocaleDateString()} ${pad(d.getHours())}:${pad(d.getMinutes())}`;
    },
    async triggerBackup() {
      if (this.backingUp) return;
      this.backingUp = true;
      try {
        await api("/api/netdisk/backup", { method: "POST" });
        ElMessage.success(tt("netdisk.backupStarted"));
      } catch (err) {
        ElMessage.error(errText(err));
      } finally {
        this.backingUp = false;
      }
    },
    async refresh() {
      if (this.mode === "backup" && !this.backupConfigured) this.mode = "netdisk";
      if (this.mode === "shareddisk" && !this.sharedDiskConfigured) this.mode = "netdisk";
      const seq = ++this.refreshSeq;
      const path = this.path;
      this.loading = true;
      try {
        const listURL = this.mode === "backup"
          ? `/api/netdisk/backup/browse?path=${encodeURIComponent(path)}`
          : this.mode === "shareddisk"
            ? `/api/shareddisk?path=${encodeURIComponent(path)}`
            : `/api/netdisk?path=${encodeURIComponent(path)}`;
        const quotaURL = this.mode === "shareddisk" ? "/api/shareddisk/quota" : "/api/netdisk/quota";
        const [list, quota, shares, adminShares] = await Promise.all([
          api(listURL),
          this.mode === "backup" ? Promise.resolve(null) : api(quotaURL).catch(() => null),
          this.mode === "netdisk" ? api("/api/netdisk/shares").catch(() => []) : Promise.resolve([]),
          this.mode === "netdisk" && isAdmin() ? api("/api/admin/netdisk/shares").catch(() => []) : Promise.resolve([]),
        ]);
        if (seq !== this.refreshSeq) return;
        this.items = list.items || [];
        this.page = Math.min(this.page, Math.max(1, Math.ceil(this.items.length / PAGE_SIZE)));
        this.truncated = !!list.truncated;
        this.quota = this.mode === "backup" ? (list.quota || null) : quota;
        this.shares = shares || [];
        this.adminShares = adminShares || [];
        this.backupWarning = this.mode === "backup" && list.unavailable ? this.backupUnavailableMessage(list.message) : "";
        this.ownFolder = list.ownFolder || "";
        this.modeState[this.mode].path = list.path || "";
        if (this.mode === "netdisk") store.netdisk = { ...(store.netdisk || { path: "" }), path: list.path || "" };
      } catch (err) {
        if (seq !== this.refreshSeq) return;
        if (this.mode === "backup") {
          this.items = [];
          this.quota = null;
          this.backupWarning = this.backupUnavailableMessage(err);
        } else {
          ElMessage.error(errText(err));
        }
      } finally {
        if (seq === this.refreshSeq) this.loading = false;
      }
    },
    backupUnavailableMessage(errOrMsg) {
      const msg = String(errOrMsg?.message || errOrMsg || "").trim();
      if (!msg) return tt("netdisk.backupUnavailable");
      if (msg.toLowerCase().includes("not configured")) return msg;
      return tt("netdisk.backupUnavailableMsg", { msg });
    },
    clearSelection() {
      this.$refs.table?.clearSelection();
      this.selection = [];
      this.modeState[this.mode].selection = [];
    },
    switchMode(mode) {
      if (mode === this.mode) return;
      this.clearSelection();
      this.mode = mode;
      this.activeTab = "files";
      this.page = 1;
      this.pushHistory(mode, this.modeState[mode].path);
      this.refresh();
    },
    navigate(path) {
      this.pushHistory(this.mode, path);
      this.modeState[this.mode].path = path;
      this.page = 1;
      this.clearSelection();
      this.refresh();
    },
    pushHistory(mode, path) {
      const cur = this.navHistory[this.navIndex];
      if (cur && cur.mode === mode && cur.path === path) return;
      this.navHistory = [...this.navHistory.slice(0, this.navIndex + 1), { mode, path }];
      this.navIndex = this.navHistory.length - 1;
    },
    goBack() { this.goHistory(-1); },
    goForward() { this.goHistory(1); },
    goHistory(delta) {
      const loc = this.navHistory[this.navIndex + delta];
      if (!loc) return;
      this.navIndex += delta;
      this.clearSelection();
      this.mode = loc.mode;
      this.modeState[loc.mode].path = loc.path;
      this.page = 1;
      this.refresh();
    },
    onSortChange() {
      this.page = 1;
      localStorage.setItem(SORT_STORAGE_KEY, JSON.stringify({ key: this.sortKey, dir: this.sortDir }));
    },
    toggleSortDir() {
      this.sortDir = this.sortDir === "asc" ? "desc" : "asc";
      this.onSortChange();
    },
    goUp() {
      const parts = (this.path || "").split("/").filter(Boolean);
      parts.pop();
      this.navigate(parts.join("/"));
    },
    async mkdir() {
      let name;
      try {
        ({ value: name } = await ElMessageBox.prompt(tt("netdisk.folderNamePrompt"), tt("netdisk.newFolder"), {
          confirmButtonText: tt("common.confirm"),
          cancelButtonText: tt("common.cancel"),
        }));
      } catch { return; }
      if (!name) return;
      const base = this.mode === "shareddisk" ? "/api/shareddisk" : this.mode === "backup" ? "/api/netdisk/backup" : "/api/netdisk";
      try {
        await api(`${base}/mkdir`, { method: "POST", body: JSON.stringify({ path: joinPath(this.path, name) }) });
        ElMessage.success(tt("netdisk.folderCreated"));
        this.refresh();
      } catch (err) {
        ElMessage.error(errText(err));
      }
    },
    isOwnSharedDiskRow(row) {
      if (isAdmin()) return true;
      const own = this.ownFolder;
      if (!own) return false;
      return (row.path || "").split("/")[0] === own;
    },
    onSelectionChange(rows) {
      this.selection = rows.map((r) => r.path);
    },
    onRowClick(row, _column, e) {
      if (!store.isMobile) return;
      const open = this.openAction(row);
      if (open) {
        const rect = (e.target.closest("tr") || e.currentTarget).getBoundingClientRect();
        if (e.clientX - rect.left < rect.width / 2) {
          open();
          return;
        }
      }
      this.sheet = { visible: true, row };
    },
    openAction(row) {
      if (row.dir) return () => this.navigate(row.path);
      if (this.mode === "shareddisk") return null;
      if (previewKind(row.name)) return () => this.openViewer(row);
      return () => this.downloadRow(row);
    },
    containerPath(r) {
      if (this.mode === "netdisk") return "/workspace/" + (r.path || "");
      if (this.mode === "shareddisk") return "/data/" + (r.path || "");
      return "";
    },
    async copyRowPath(r) {
      try {
        await copyText(this.containerPath(r));
        ElMessage.success(tt("netdisk.pathCopied"));
      } catch {
        ElMessage.error(tt("common.copyFailed"));
      }
    },
    rowActions(r) {
      if (!r) return [];
      const copyPath = this.containerPath(r) ? { key: "copyPath", label: tt("netdisk.copyPath"), icon: "Link" } : null;
      if (!canMutate()) {
        const items = [];
        if (this.mode !== "shareddisk") items.push({ key: "download", label: tt("netdisk.download"), icon: "Download" });
        if (copyPath) items.push(copyPath);
        return items;
      }
      if (this.mode === "shareddisk") {
        const items = [{ key: "copy", label: tt("netdisk.copy"), icon: "CopyDocument" }];
        if (copyPath) items.push(copyPath);
        if (this.isOwnSharedDiskRow(r)) {
          items.push(
            { key: "move", label: tt("netdisk.move"), icon: "Rank" },
            { key: "rename", label: tt("netdisk.rename"), icon: "Edit" },
            { key: "delete", label: tt("common.delete"), icon: "Delete", danger: true },
          );
        }
        return items;
      }
      const items = [{ key: "download", label: tt("netdisk.download"), icon: "Download" }];
      if (copyPath) items.push(copyPath);
      items.push(
        { key: "rename", label: tt("netdisk.rename"), icon: "Edit" },
        { key: "copy", label: tt("netdisk.copy"), icon: "CopyDocument" },
        { key: "move", label: tt("netdisk.move"), icon: "Rank" },
      );
      if (this.mode === "netdisk") items.push({ key: "share", label: tt("netdisk.share"), icon: "Share" });
      items.push({ key: "delete", label: tt("common.delete"), icon: "Delete", danger: true });
      return items;
    },
    runRowAction(item, row) {
      if (!row) return;
      if (item.key === "download") this.downloadRow(row);
      else if (item.key === "copyPath") this.copyRowPath(row);
      else if (item.key === "rename") this.rename(row);
      else if (item.key === "copy") this.openPicker(false, [row.path]);
      else if (item.key === "move") this.openPicker(true, [row.path]);
      else if (item.key === "share") this.openShare([row.path], row.name);
      else if (item.key === "delete") this.remove([row.path], row.name);
    },
    onSheetSelect(item) {
      const row = this.sheet.row;
      this.sheet.visible = false;
      this.runRowAction(item, row);
    },
    onShareRowClick(row) {
      if (!store.isMobile) return;
      this.shareSheet = { visible: true, row };
    },
    onShareSheetSelect(item) {
      const row = this.shareSheet.row;
      this.shareSheet.visible = false;
      if (!row) return;
      if (item.key === "copy") this.copyShare(row);
      else if (item.key === "delete") this.deleteShare(row);
    },
    onAdminShareSelection(rows) {
      this.adminShareSelection = rows.map((r) => r.token);
    },
    downloadHref(f) {
      const base = this.mode === "backup" ? "/api/netdisk/backup/download" : "/api/netdisk/download";
      return `${base}?path=${encodeURIComponent(f.path)}&ts=${Date.now()}`;
    },
    downloadRow(f) {
      window.open(this.downloadHref(f), "_blank");
    },
    reportDeleteOutcome(res) {
      const failed = (res?.results || []).filter((r) => r.error);
      if (failed.length) {
        ElMessage.warning(tt("netdisk.deletedNFailed", { ok: res.results.length - failed.length, err: failed.length }));
      } else {
        ElMessage.success(tt("netdisk.deleted"));
      }
    },
    async remove(paths, name) {
      try {
        await ElMessageBox.confirm(tt("netdisk.deleteConfirmOne", { name }), tt("common.delete"), {
          confirmButtonText: tt("common.confirm"),
          cancelButtonText: tt("common.cancel"),
          type: "warning",
        });
      } catch { return; }
      const endpoint = this.mode === "shareddisk" ? "/api/shareddisk/delete" : this.mode === "backup" ? "/api/netdisk/backup/delete" : "/api/netdisk/delete";
      try {
        const res = await api(endpoint, { method: "POST", body: JSON.stringify({ paths }) });
        this.reportDeleteOutcome(res);
        this.clearSelection();
        this.refresh();
      } catch (err) {
        ElMessage.error(errText(err));
      }
    },
    async batchDelete() {
      const paths = [...this.selection];
      if (!paths.length) return;
      try {
        await ElMessageBox.confirm(tt("netdisk.batchDeleteConfirm", { n: paths.length }), tt("common.delete"), {
          confirmButtonText: tt("common.confirm"),
          cancelButtonText: tt("common.cancel"),
          type: "warning",
        });
      } catch { return; }
      const endpoint = this.mode === "shareddisk" ? "/api/shareddisk/delete" : this.mode === "backup" ? "/api/netdisk/backup/delete" : "/api/netdisk/delete";
      try {
        const res = await api(endpoint, { method: "POST", body: JSON.stringify({ paths }) });
        this.reportDeleteOutcome(res);
        this.clearSelection();
        this.refresh();
      } catch (err) {
        ElMessage.error(errText(err));
      }
    },
    batchCopyMove(move) {
      if (!this.selection.length) return;
      this.openPicker(move, [...this.selection]);
    },
    openPicker(move, paths) {
      const sourceDisk = this.mode;
      this.picker = { visible: true, move, paths, sourceDisk };
    },
    async onPickerConfirm({ items, targetDisk, move }) {
      const sourceDisk = this.mode === "shareddisk" ? "shareddisk" : this.mode === "backup" ? "backup" : "netdisk";
      const useSameDiskEndpoint = sourceDisk === targetDisk && sourceDisk !== "shareddisk";
      const endpoint = useSameDiskEndpoint
        ? (sourceDisk === "backup" ? "/api/netdisk/backup/copy" : "/api/netdisk/copy")
        : "/api/netdisk/transfer";
      const body = useSameDiskEndpoint
        ? { items, move, policy: "rename" }
        : { fromDisk: sourceDisk, toDisk: targetDisk, items, move, policy: "rename" };
      const kind = useSameDiskEndpoint ? (move ? "netdisk.move" : "netdisk.copy") : "netdisk.transfer";
      let data;
      try {
        data = await this.runWithCopyProgress(kind, items.length, () =>
          api(endpoint, { method: "POST", body: JSON.stringify(body) })
        );
      } catch (err) {
        ElMessage.error(errText(err));
        return;
      }
      this.clearSelection();
      const errors = (data.results || []).filter((r) => r.status === "error").length;
      if (move) {
        if (errors) ElMessage.warning(tt("netdisk.movedNFailed", { n: data.count || 0, err: errors }));
        else ElMessage.success(tt("netdisk.movedN", { n: data.count || 0 }));
      } else {
        if (errors) ElMessage.warning(tt("netdisk.copiedNFailed", { n: data.count || 0, err: errors }));
        else ElMessage.success(tt("netdisk.copiedN", { n: data.count || 0 }));
      }
      this.refresh();
    },
    async runWithCopyProgress(kind, total, run) {
      const progress = beginLocalCopy(kind, total);
      const startedAfter = Date.now() - 2000;
      const poll = setInterval(async () => {
        try {
          const tasks = await api("/api/tasks?all=1");
          const mine = (tasks || [])
            .filter((t) => t.kind === kind && Date.parse(t.startedAt) >= startedAfter)
            .sort((a, b) => Date.parse(b.startedAt) - Date.parse(a.startedAt))[0];
          if (mine) progress.update(mine.done, mine.total, mine.message, mine.unit, mine.id);
        } catch { /* ignore */ }
      }, 600);
      try {
        return await run();
      } finally {
        clearInterval(poll);
        progress.end();
      }
    },
    batchShare() {
      const paths = [...this.selection];
      if (!paths.length) return;
      const name = paths.length === 1 ? paths[0].split("/").pop() : tt("netdisk.sharedItems");
      this.openShare(paths, name);
    },
    openShare(paths, name) {
      this.share = { visible: true, paths, name };
    },
    shareLink(s) {
      return `${location.origin}/pan/${encodeURIComponent(s.token)}`;
    },
    async copyShare(s) {
      const code = s.password;
      const text = code ? `${this.shareLink(s)}\n${tt("netdisk.extractionCode")}: ${code}` : this.shareLink(s);
      try {
        await copyText(text);
        ElMessage.success(code ? tt("netdisk.linkCodeCopied") : tt("netdisk.linkCopied"));
      } catch {
        ElMessage.error(tt("common.copyFailed"));
      }
    },
    async deleteShare(s) {
      try {
        await ElMessageBox.confirm(tt("netdisk.shareDeleteConfirm", { name: s.name || s.token }), tt("common.delete"), {
          confirmButtonText: tt("common.confirm"),
          cancelButtonText: tt("common.cancel"),
          type: "warning",
        });
      } catch { return; }
      try {
        await api("/api/netdisk/share/delete", { method: "POST", body: JSON.stringify({ token: s.token }) });
        ElMessage.success(tt("netdisk.externalLinkDeleted"));
        this.refresh();
      } catch (err) {
        ElMessage.error(errText(err));
      }
    },
    async deleteAdminShares() {
      const tokens = [...this.adminShareSelection];
      if (!tokens.length) {
        ElMessage.info(tt("netdisk.selectLink"));
        return;
      }
      try {
        await ElMessageBox.confirm(tt("netdisk.deleteLinksConfirm", { n: tokens.length }), tt("netdisk.deleteSelected"), {
          confirmButtonText: tt("common.confirm"),
          cancelButtonText: tt("common.cancel"),
          type: "warning",
        });
      } catch { return; }
      try {
        await api("/api/admin/netdisk/shares/delete", { method: "POST", body: JSON.stringify({ tokens }) });
        ElMessage.success(tt("netdisk.externalLinksDeleted"));
        this.refresh();
      } catch (err) {
        ElMessage.error(errText(err));
      }
    },
    async rename(f) {
      let next;
      try {
        ({ value: next } = await ElMessageBox.prompt(tt("netdisk.renamePrompt"), tt("netdisk.rename"), {
          inputValue: f.name,
          confirmButtonText: tt("common.confirm"),
          cancelButtonText: tt("common.cancel"),
        }));
      } catch { return; }
      if (!next || next === f.name) return;
      const parts = f.path.split("/");
      parts.pop();
      const to = joinPath(parts.join("/"), next);
      const endpoint = this.mode === "shareddisk" ? "/api/shareddisk/rename" : this.mode === "backup" ? "/api/netdisk/backup/rename" : "/api/netdisk/rename";
      try {
        await api(endpoint, { method: "POST", body: JSON.stringify({ from: f.path, to }) });
        ElMessage.success(tt("netdisk.renamed"));
        this.refresh();
      } catch (err) {
        ElMessage.error(errText(err));
      }
    },
    batchDownload() {
      const paths = [...this.selection];
      if (!paths.length) return;
      const urlFor = (p) => `${this.mode === "backup" ? "/api/netdisk/backup/download" : "/api/netdisk/download"}?path=${encodeURIComponent(p)}&ts=${Date.now()}`;
      if (paths.length === 1 && !this.items.find((f) => f.path === paths[0])?.dir) {
        location.href = urlFor(paths[0]);
        return;
      }
      paths.forEach((p, i) => {
        setTimeout(() => {
          const a = document.createElement("a");
          a.href = urlFor(p);
          a.download = "";
          a.click();
        }, i * 300);
      });
    },
    openViewer(f) {
      this.viewer = { visible: true, path: f.path, fromBackup: this.mode === "backup" };
    },
    pickFiles() {
      if (!canMutate()) {
        ElMessage.error(tt("netdisk.readonlyUpload"));
        return;
      }
      this.$refs.filePicker.click();
    },
    pickFolder() {
      if (!canMutate()) {
        ElMessage.error(tt("netdisk.readonlyUpload"));
        return;
      }
      this.$refs.folderPicker.click();
    },
    async onFilesPicked(e) {
      await uploadFilesHandler([...e.target.files], this.path, () => this.refresh());
      e.target.value = "";
    },
    onDragEnter() {
      this.dragDepth++;
      this.dragging = true;
    },
    onDragLeave() {
      this.dragDepth = Math.max(0, this.dragDepth - 1);
      if (this.dragDepth === 0) this.dragging = false;
    },
    async onDrop(e) {
      this.dragDepth = 0;
      this.dragging = false;
      if (this.mode !== "netdisk") {
        ElMessage.error(tt("netdisk.uploadNetdiskOnly"));
        return;
      }
      if (!canMutate()) {
        ElMessage.error(tt("netdisk.readonlyUpload"));
        return;
      }
      const items = e.dataTransfer?.items;
      if (!items || !items.length) return;
      await uploadFilesHandler(dropStream(items), this.path, () => this.refresh());
    },
  },
};
</script>

<style scoped>
.netdisk-card { position: relative; }
.drop-curtain {
  position: absolute;
  inset: 8px;
  z-index: 20;
  background: color-mix(in srgb, var(--brand-tint) 85%, var(--card));
  border: 2px dashed var(--brand);
  border-radius: var(--radius-card);
  display: flex;
  align-items: center;
  justify-content: center;
  pointer-events: none;
}
.drop-curtain-box {
  display: flex;
  flex-direction: column;
  align-items: center;
  gap: 8px;
  color: var(--brand);
  font-weight: 650;
  font-size: 15px;
}
.netdisk-pager { margin-top: 12px; justify-content: flex-end; }
.netdisk-toolbar { display: flex; align-items: center; gap: 12px; flex-wrap: wrap; margin-bottom: 12px; }
.netdisk-tabs { margin-bottom: 4px; }
.netdisk-batch-bar { margin-bottom: 10px; }
.netdisk-title { display: flex; align-items: center; gap: 12px; flex-wrap: wrap; }
.netdisk-count { color: var(--muted); font-size: 12.5px; }
.netdisk-actions { margin-left: auto; display: flex; gap: 8px; flex-wrap: wrap; align-items: center; }
.netdisk-hint { background: var(--surface-subtle); border: 1px dashed var(--line); color: var(--muted); font-size: 12.5px; border-radius: var(--radius-ctrl); padding: 8px 12px; margin-bottom: 10px; }
.netdisk-hint.warn { background: var(--warn-bg); border-color: var(--warn-line); color: var(--warn-strong); }
.netdisk-pathbar { display: flex; align-items: center; gap: 12px; margin-bottom: 10px; flex-wrap: wrap; padding: 8px 10px; background: var(--surface-subtle); border-radius: var(--radius-ctrl); border: 1px solid var(--line); }
.netdisk-filter-row { display: flex; align-items: center; justify-content: space-between; gap: 10px; flex-wrap: wrap; margin-bottom: 10px; }
.netdisk-nav { display: flex; gap: 4px; align-items: center; }
.netdisk-nav .el-button { padding: 5px 8px; margin-left: 0; }
.netdisk-sort { display: flex; align-items: center; gap: 6px; flex-wrap: wrap; }
.netdisk-sort .el-button { padding: 5px 8px; margin-left: 0; }
.netdisk-crumbs { display: flex; align-items: center; flex-wrap: wrap; font-size: 13px; flex: 1; min-width: 140px; }
.crumb-sep { color: var(--muted); margin: 0 2px; }
.netdisk-used { font-size: 12px; color: var(--muted); display: flex; align-items: center; gap: 6px; }
.quota-bar { display: inline-block; width: 96px; height: 6px; background: var(--line); border-radius: 999px; overflow: hidden; }
.quota-bar span { display: block; height: 100%; background: var(--brand); border-radius: 999px; transition: width var(--dur-2) var(--ease-out); }
.quota-bar span.is-warn { background: var(--warn); }
.quota-bar span.is-danger { background: var(--danger); }
.netdisk-file { display: flex; align-items: center; gap: 10px; }
.netdisk-icon { width: 28px; height: 28px; display: flex; align-items: center; justify-content: center; flex-shrink: 0; }
.netdisk-file-text { min-width: 0; }
.netdisk-file-meta { display: none; color: var(--muted); font-size: 12px; }
.name-link { padding: 0; font-weight: 600; max-width: 100%; }
.name-link :deep(span) { min-width: 0; overflow: hidden; text-overflow: ellipsis; }
.name-mobile { color: var(--brand); }
.share-link { color: var(--brand); font-size: 12px; text-decoration: none; }
.share-link:hover { text-decoration: underline; }
:deep(.row-muted) { opacity: 0.55; }

@media (max-width: 860px) {
  .netdisk-file-meta { display: block; }
  .netdisk-crumbs .el-button { min-height: 28px; padding: 0 4px; }
  :deep(.netdisk-size-col),
  :deep(.netdisk-time-col) { display: none; }
}
</style>
