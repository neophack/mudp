<template>
  <div class="stack">
    <div class="tile-row">
      <stat-card icon="users" tint="blue" :label="tt('users.users')" :value="(s.users || []).length" clickable @click="activeTab = 'users'; userFilter = 'all'" />
      <stat-card
        icon="pending_user"
        :tint="pendingCount > 0 ? 'warn' : 'muted'"
        :label="tt('users.rolePending')"
        :value="pendingCount"
        clickable
        @click="activeTab = 'users'; userFilter = 'pending'"
      />
      <stat-card icon="building" tint="indigo" :label="tt('users.groupsTitle')" :value="(s.groups || []).length" clickable @click="activeTab = 'groups'" />
      <stat-card icon="disks" tint="green" :label="tt('users.netdiskUsage')" :value="fmtBytes(totalUsed)" clickable @click="activeTab = 'usage'" />
    </div>

    <div class="card">
      <el-tabs v-model="activeTab" class="page-tabs">
        <!-- Tab 1: Users -->
        <el-tab-pane :label="`${tt('users.users')} (${(s.users || []).length})`" name="users">
          <div class="toolbar">
            <el-input v-model="userSearch" :placeholder="tt('common.search')" prefix-icon="Search" clearable style="width: 200px" />
            <div class="filter-pills">
              <button
                v-for="f in userFilters"
                :key="f.key"
                type="button"
                class="filter-pill"
                :class="{ active: userFilter === f.key }"
                @click="userFilter = f.key"
              >{{ f.label }} <span class="pill-count">{{ f.n }}</span></button>
            </div>
            <div class="spacer"></div>
            <el-button v-if="pendingCount > 0" type="warning" plain @click="batchApprovePending">
              {{ tt("users.approveAllPending", { n: pendingCount }) }}
            </el-button>
            <el-button type="primary" @click="openCreateUser">{{ tt("users.newUser") }}</el-button>
          </div>
          <div v-if="s.sectionErrors.users" class="error-box" style="margin-bottom: 12px">
            <span>✗ {{ tt("users.loadFailed") }}</span>
            <el-button size="small" @click="retryLoad">{{ tt("common.retry") }}</el-button>
          </div>
          <el-table
            :data="filteredUsers"
            size="small"
            :empty-text="tt('users.noUsers')"
            :row-class-name="rowClass"
            @row-click="onUserRowClick"
          >
            <el-table-column :label="tt('common.user')" :min-width="s.isMobile ? 150 : 210">
              <template #default="{ row }">
                <div class="primary-line" :title="displayName(row) || row.username">
                  {{ displayName(row) }}
                  <el-tag v-if="row.disabled" size="small" type="info" style="margin-left: 4px">{{ tt("users.roleDisabled") }}</el-tag>
                </div>
                <div v-if="row.feishuOpenId" class="secondary-line" :title="row.feishuOpenId">{{ tt("users.feishuLine", { name: row.feishuOpenId }) }}</div>
                <div class="secondary-line tabular" :title="tt('users.limitLine', { cap: row.containerCap, quota: formatQuota(row.netdiskQuotaBytes) })">{{ tt("users.limitLine", { cap: row.containerCap, quota: formatQuota(row.netdiskQuotaBytes) }) }}</div>
                <div v-if="s.isMobile" class="secondary-line" :title="`${tt('users.colGroups')}: ${row.group || tt('users.groupsNone')} · ${tt('users.colPorts')}: ${portsText(row)}`">
                  {{ tt("users.colGroups") }}: {{ row.group || tt("users.groupsNone") }} · {{ tt("users.colPorts") }}: {{ portsText(row) }}
                </div>
              </template>
            </el-table-column>
            <el-table-column :label="tt('users.colRole')" :width="s.isMobile ? 96 : 115">
              <template #default="{ row }">
                <el-tag v-if="row.role === 'admin'" size="small">{{ tt("users.roleAdminBadge") }}</el-tag>
                <el-tag v-else-if="isPending(row)" size="small" type="warning">{{ tt("users.rolePending") }}</el-tag>
                <el-tag v-else size="small" :type="row.role === 'operator' ? 'success' : 'info'">{{ row.role }}</el-tag>
              </template>
            </el-table-column>
            <el-table-column v-if="!s.isMobile" :label="tt('users.colGroups')" min-width="120">
              <template #default="{ row }"><span class="secondary-line" :title="row.group">{{ row.group || tt("users.groupsNone") }}</span></template>
            </el-table-column>
            <el-table-column v-if="!s.isMobile" :label="tt('users.colPorts')" width="120">
              <template #default="{ row }">
                <span class="secondary-line mono tabular" :title="portsText(row)">{{ portsText(row) }}</span>
              </template>
            </el-table-column>
            <el-table-column v-if="!s.isMobile" :label="tt('common.actions')" width="300" fixed="right">
              <template #default="{ row }">
                <div class="user-actions">
                  <el-button link size="small" @click="openGroups(row)">{{ tt("networks.groups") }}</el-button>
                  <el-button v-if="isPending(row)" link size="small" class="ok-text" @click="approve(row)">{{ tt("users.approve") }}</el-button>
                  <el-button link size="small" @click="openEdit(row)">{{ tt("common.edit") }}</el-button>
                  <el-button link size="small" class="warn-text" :disabled="row.id === s.me.id" @click="deactivate(row)">{{ tt("users.deactivate") }}</el-button>
                  <el-button link size="small" class="danger-text" :disabled="row.id === s.me.id" @click="remove(row)">{{ tt("common.delete") }}</el-button>
                </div>
              </template>
            </el-table-column>
          </el-table>
        </el-tab-pane>

        <!-- Tab 2: Groups -->
        <el-tab-pane :label="`${tt('users.groupsTitle')} (${(s.groups || []).length})`" name="groups">
          <div class="toolbar">
            <span class="hint" style="flex: 1">{{ tt("users.groupsSub") }}</span>
            <el-button type="primary" @click="createGroup">{{ tt("users.newGroup") }}</el-button>
          </div>
          <el-table
            :data="s.groups"
            size="small"
            :empty-text="tt('users.noGroups')"
            :row-class-name="s.isMobile ? 'row-tappable' : ''"
            @row-click="onGroupRowClick"
          >
            <el-table-column :label="tt('users.colGroup')" :min-width="s.isMobile ? 220 : 120">
              <template #default="{ row }">
                <span class="primary-line" :title="row.name">{{ row.name }}</span>
                <div v-if="s.isMobile" class="secondary-line mono" :title="row.netdiskPath">{{ row.netdiskPath || tt("users.notConfigured") }}</div>
              </template>
            </el-table-column>
            <el-table-column v-if="!s.isMobile" :label="tt('users.netdiskRoot')" min-width="170">
              <template #default="{ row }"><span class="secondary-line mono" :title="row.netdiskPath">{{ row.netdiskPath || tt("users.notConfigured") }}</span></template>
            </el-table-column>
            <el-table-column v-if="!s.isMobile" :label="tt('users.backupRoot')" min-width="170">
              <template #default="{ row }"><span class="secondary-line mono" :title="row.backupPath">{{ row.backupPath || tt("users.notConfigured") }}</span></template>
            </el-table-column>
            <el-table-column v-if="!s.isMobile" :label="tt('users.sharedDiskRoot')" min-width="170">
              <template #default="{ row }"><span class="secondary-line mono" :title="row.sharedDiskPath">{{ row.sharedDiskPath || tt("users.notConfigured") }}</span></template>
            </el-table-column>
            <el-table-column :label="tt('users.colLanguage')" :width="s.isMobile ? 80 : 95">
              <template #default="{ row }"><span class="secondary-line">{{ langLabel(row.language) }}</span></template>
            </el-table-column>
            <el-table-column v-if="!s.isMobile" :label="tt('common.actions')" width="90" fixed="right">
              <template #default="{ row }">
                <el-button link size="small" @click="openGroupSettings(row)">{{ tt("common.edit") }}</el-button>
              </template>
            </el-table-column>
          </el-table>
        </el-tab-pane>

        <!-- Tab 3: Netdisk Usage & Long Tasks -->
        <el-tab-pane :label="tt('users.netdiskUsage')" name="usage">
          <div class="users-duo">
            <div>
              <div class="card-head">
                <h2>{{ tt("users.netdiskUsage") }}</h2>
                <span class="hint tabular">{{ tt("users.totalUsed", { size: fmtBytes(totalUsed) }) }}</span>
              </div>
              <el-table :data="usageRows" size="small" :empty-text="tt('users.noUsers')">
                <el-table-column :label="tt('common.user')">
                  <template #default="{ row }">
                    <div class="primary-line" :title="displayName(row) || row.username">
                      {{ displayName(row) }}
                      <el-tag v-if="row.usage && !row.usage.configured" size="small" type="info">{{ tt("users.noPath") }}</el-tag>
                      <el-tag v-else-if="row.usage && row.usage.pathMissing" size="small" type="info">{{ tt("users.notCreated") }}</el-tag>
                    </div>
                  </template>
                </el-table-column>
                <el-table-column :label="tt('netdisk.usedCol')" width="100">
                  <template #default="{ row }"><span class="tabular">{{ fmtBytes(row.usage?.usedBytes || 0) }}</span></template>
                </el-table-column>
                <el-table-column v-if="!s.isMobile" :label="tt('users.colQuota')" width="130">
                  <template #default="{ row }"><span class="tabular">{{ quotaText(row) }}</span></template>
                </el-table-column>
                <el-table-column width="150">
                  <template #default="{ row }">
                    <el-progress
                      v-if="(row.usage?.quotaBytes || 0) > 0"
                      :percentage="quotaPct(row)"
                      :status="quotaPct(row) >= 90 ? 'exception' : quotaPct(row) >= 70 ? 'warning' : undefined"
                      :stroke-width="7"
                      :show-text="false"
                    />
                  </template>
                </el-table-column>
              </el-table>
            </div>

            <div>
              <div class="card-head">
                <h2>{{ tt("users.longTasks") }}</h2>
                <el-tag size="small" :type="tasks.length ? 'warning' : 'success'">{{ tasks.length }}</el-tag>
              </div>
              <p class="hint" style="margin-top: 0">{{ tt("users.longTasksHint") }}</p>
              <div v-if="!tasks.length" class="empty-state">{{ tt("users.longTasksNone") }}</div>
              <el-table v-else :data="tasks" size="small">
                <el-table-column v-if="!s.isMobile" :label="tt('users.longTasksUser')" width="120">
                  <template #default="{ row }"><span class="primary-line" :title="displayNameForUsername(row.ownerName) || row.ownerName">{{ displayNameForUsername(row.ownerName) || row.ownerName || "—" }}</span></template>
                </el-table-column>
                <el-table-column :label="tt('users.longTasksTask')" min-width="140">
                  <template #default="{ row }">
                    <div class="primary-line" :title="taskLabel(row)">{{ taskLabel(row) }}</div>
                    <div class="secondary-line" :title="row.name">{{ row.name || "" }}</div>
                  </template>
                </el-table-column>
                <el-table-column :label="tt('users.longTasksProgress')" min-width="130">
                  <template #default="{ row }">
                    <el-progress v-if="typeof row.progress === 'number' && row.progress >= 0" :percentage="Math.min(100, row.progress)" :stroke-width="6" />
                    <span v-else class="hint">{{ row.message || "…" }}</span>
                  </template>
                </el-table-column>
                <el-table-column :label="tt('users.longTasksElapsed')" width="90">
                  <template #default="{ row }"><span class="tabular">{{ elapsed(row.startedAt) }}</span></template>
                </el-table-column>
              </el-table>
            </div>
          </div>
        </el-tab-pane>

        <!-- Tab 4: Feishu Test -->
        <el-tab-pane :label="tt('users.feishuTest')" name="feishu">
          <p class="hint" style="margin-top: 0">{{ tt("users.feishuTestSub") }}</p>
          <div class="feishu-test-form">
            <el-select
              v-model="feishuTest.userId"
              class="feishu-test-user"
              filterable
              :placeholder="tt('users.feishuTestUser')"
            >
              <el-option v-for="u in feishuUsers" :key="u.id" :value="u.id" :label="displayName(u) || u.username" />
            </el-select>
            <div class="feishu-test-msg">
              <el-input v-model="feishuTest.message" :placeholder="tt('users.feishuTestMessage')" @keyup.enter="sendFeishuTest" />
            </div>
            <el-button type="primary" :disabled="!feishuTest.userId || feishuTestSending" @click="sendFeishuTest">
              {{ tt("users.feishuTestSend") }}
            </el-button>
          </div>
          <p v-if="!feishuUsers.length" class="hint" style="margin: 10px 0 0">{{ tt("users.feishuTestNoUsers") }}</p>
        </el-tab-pane>
      </el-tabs>
    </div>

    <action-sheet
      v-model:visible="sheet.visible"
      :title="sheet.row ? (displayName(sheet.row) || sheet.row.username) : ''"
      :subtitle="sheet.row ? roleLabel(sheet.row) : ''"
      :items="sheetItems"
      :columns="4"
      @select="onSheetSelect"
    >
      <template #meta>
        <div class="sheet-meta">
          <div v-if="sheet.row" class="sheet-meta-line">{{ tt("users.limitLine", { cap: sheet.row.containerCap, quota: formatQuota(sheet.row.netdiskQuotaBytes) }) }}</div>
          <div v-if="sheet.row" class="sheet-meta-line">{{ tt("users.colGroups") }}: {{ sheet.row.group || tt("users.groupsNone") }}</div>
          <div v-if="sheet.row" class="sheet-meta-line">{{ tt("users.colPorts") }}: {{ portsText(sheet.row) }}</div>
        </div>
      </template>
    </action-sheet>

    <!-- Create user -->
    <el-dialog v-model="createVisible" :title="tt('users.newUser')" width="480px" append-to-body>
      <el-form label-position="top">
        <el-form-item :label="tt('users.username')" required>
          <el-input v-model="userForm.username" :placeholder="tt('users.usernamePlaceholder')" />
        </el-form-item>
        <el-form-item :label="tt('users.password')" required>
          <el-input v-model="userForm.password" type="password" show-password :placeholder="tt('users.passwordPlaceholder')" />
        </el-form-item>
        <el-form-item :label="tt('users.colRole')">
          <el-select v-model="userForm.role" style="width: 100%">
            <el-option v-for="r in roles" :key="r.value" :value="r.value" :label="`${r.label} — ${r.hint}`" />
          </el-select>
        </el-form-item>
        <div class="form-grid">
          <el-form-item :label="tt('users.containerLimit')">
            <el-input v-model="userForm.containerCap" type="number" min="1" />
          </el-form-item>
          <el-form-item :label="tt('users.netdiskQuota')">
            <el-input v-model="userForm.netdiskQuotaGB" type="number" min="0" step="0.1" />
          </el-form-item>
        </div>
        <el-form-item :label="tt('users.colGroups')">
          <el-radio-group v-model="userForm.groupId" class="check-grid">
            <el-radio v-for="g in s.groups" :key="g.id" :value="g.id">{{ g.name }}</el-radio>
          </el-radio-group>
        </el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="createVisible = false">{{ tt("common.cancel") }}</el-button>
        <el-button type="primary" :loading="creating" @click="createUser">{{ tt("users.createUser") }}</el-button>
      </template>
    </el-dialog>

    <!-- User groups -->
    <el-dialog v-model="groupsDialog.visible" :title="tt('users.editGroupsTitle', { name: groupsDialog.name })" width="420px" append-to-body>
      <el-radio-group v-model="groupsDialog.groupId" class="check-grid col">
        <el-radio v-for="g in s.groups" :key="g.id" :value="g.id">
          {{ g.name }}
          <span v-if="g.name === 'pending'" class="hint">{{ tt("users.pendingApproval") }}</span>
        </el-radio>
      </el-radio-group>
      <template #footer>
        <el-button @click="groupsDialog.visible = false">{{ tt("common.cancel") }}</el-button>
        <el-button type="primary" @click="saveGroups">{{ tt("common.save") }}</el-button>
      </template>
    </el-dialog>

    <!-- User edit -->
    <el-dialog v-model="editDialog.visible" :title="tt('users.editTitle', { name: editDialog.name })" width="480px" append-to-body>
      <el-form label-position="top">
        <el-form-item :label="tt('users.colRole')">
          <el-select v-model="editDialog.role" style="width: 100%">
            <el-option v-for="r in roles" :key="r.value" :value="r.value" :label="`${r.label} — ${r.hint}`" />
          </el-select>
        </el-form-item>
        <div class="form-grid">
          <el-form-item :label="tt('users.containerLimit')">
            <el-input v-model="editDialog.containerCap" type="number" min="1" />
          </el-form-item>
          <el-form-item :label="tt('users.netdiskQuota')">
            <el-input v-model="editDialog.netdiskQuotaGB" type="number" min="0" step="0.1" />
          </el-form-item>
        </div>
        <el-form-item :label="tt('users.portPrefix')">
          <el-input v-model="editDialog.portPrefix" type="number" min="100" max="655" :placeholder="tt('users.portPrefixPlaceholder')" />
        </el-form-item>
        <el-form-item :label="tt('users.newPassword')">
          <el-input v-model="editDialog.password" type="password" show-password :placeholder="tt('users.resetPassword')" autocomplete="new-password" />
          <p class="hint" style="margin: 4px 0 0">{{ tt("users.newPasswordHint") }}</p>
        </el-form-item>
        <el-checkbox v-model="editDialog.enabled">{{ tt("users.accountEnabled") }}</el-checkbox>
      </el-form>
      <template #footer>
        <el-button @click="editDialog.visible = false">{{ tt("common.cancel") }}</el-button>
        <el-button type="primary" :loading="editDialog.saving" @click="saveUser">{{ tt("common.save") }}</el-button>
      </template>
    </el-dialog>

    <!-- Group settings -->
    <el-dialog v-model="groupDialog.visible" :title="tt('users.groupSettingsTitle', { name: groupDialog.name })" width="500px" append-to-body>
      <el-form label-position="top">
        <el-form-item :label="tt('users.netdiskRoot')">
          <el-input v-model="groupDialog.netdiskPath" :placeholder="`/data/netdisk/${groupDialog.name}`" />
        </el-form-item>
        <el-form-item :label="tt('users.backupRoot')">
          <el-input v-model="groupDialog.backupPath" :placeholder="`/mnt/backup/${groupDialog.name}`" />
          <p class="hint" style="margin: 4px 0 0">{{ tt("users.backupHint") }}</p>
        </el-form-item>
        <el-form-item :label="tt('users.sharedDiskRoot')">
          <el-input v-model="groupDialog.sharedDiskPath" :placeholder="`/mnt/shared/${groupDialog.name}`" />
          <p class="hint" style="margin: 4px 0 0">{{ tt("users.sharedDiskHint") }}</p>
        </el-form-item>
        <el-form-item :label="tt('users.colLanguage')">
          <el-select v-model="groupDialog.language" style="width: 100%">
            <el-option v-if="!groupDialog.orig?.language" value="" :label="tt('users.notSet')" />
            <el-option value="zh_CN" label="中文" />
            <el-option value="en_US" label="English" />
          </el-select>
          <p class="hint" style="margin: 4px 0 0">{{ tt("users.groupLangHint") }}</p>
        </el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="groupDialog.visible = false">{{ tt("common.cancel") }}</el-button>
        <el-button type="primary" @click="saveGroupSettings">{{ tt("common.save") }}</el-button>
      </template>
    </el-dialog>
  </div>
</template>

<script>
import { ElMessage, ElMessageBox } from "element-plus";
import { api } from "@/api";
import { store, refreshSection, isAdmin, displayName, displayNameForUsername } from "@/store";
import { tt, errText } from "@/i18n";
import { registerRouteRefresh, unregisterRouteRefresh } from "@/refresh";
import { fmtBytes } from "@/lib/common.js";
import { formatElapsed } from "@/utils/format";
import ActionSheet from "@/components/ActionSheet.vue";
import StatCard from "@/components/ui/StatCard.vue";

const TASK_KIND_LABEL_KEY = {
  "netdisk.copy": "task.netdiskCopy",
  "netdisk.move": "task.netdiskMove",
  "netdisk.upload": "task.netdiskUpload",
  "netdisk.upload.chunked": "task.netdiskUploadChunked",
  "netdisk.transfer": "task.netdiskTransfer",
  "netdisk.restore": "task.netdiskRestore",
  "backup.run": "task.backupRun",
};

export default {
  name: "Users",
  components: { ActionSheet, StatCard },
  data() {
    return {
      s: store,
      activeTab: "users",
      userSearch: "",
      userFilter: "all",
      createVisible: false,
      creating: false,
      userForm: { username: "", password: "", role: "user", containerCap: 10, netdiskQuotaGB: 0, groupId: this.defaultGroupId() },
      feishuTest: { userId: null, message: "" },
      feishuTestSending: false,
      usage: null,
      tasks: [],
      sheet: { visible: false, row: null },
      groupsDialog: { visible: false, id: 0, name: "", groupId: 0 },
      editDialog: { visible: false, id: 0, name: "", role: "user", containerCap: 10, netdiskQuotaGB: 0, portPrefix: "", password: "", enabled: true, saving: false },
      groupDialog: { visible: false, id: 0, name: "", netdiskPath: "", backupPath: "", sharedDiskPath: "", language: "", orig: {} },
    };
  },
  computed: {
    pendingCount() {
      return (store.users || []).filter((u) => u.group === "pending").length;
    },
    userFilters() {
      const list = store.users || [];
      return [
        { key: "all", label: tt("containers.filterAll"), n: list.length },
        { key: "active", label: tt("users.filterActive"), n: list.filter((u) => !u.disabled && u.group !== "pending").length },
        { key: "pending", label: tt("users.rolePending"), n: list.filter((u) => u.group === "pending").length },
        { key: "disabled", label: tt("users.roleDisabled"), n: list.filter((u) => u.disabled).length },
        { key: "admin", label: tt("users.roleAdminBadge"), n: list.filter((u) => u.role === "admin").length },
      ];
    },
    filteredUsers() {
      const q = (this.userSearch || "").trim().toLowerCase();
      return (store.users || []).filter((u) => {
        if (this.userFilter === "active" && (u.disabled || u.group === "pending")) return false;
        if (this.userFilter === "pending" && u.group !== "pending") return false;
        if (this.userFilter === "disabled" && !u.disabled) return false;
        if (this.userFilter === "admin" && u.role !== "admin") return false;
        if (!q) return true;
        const hay = [u.username, displayName(u), u.group, u.role, u.feishuOpenId].filter(Boolean).join(" ").toLowerCase();
        return hay.includes(q);
      });
    },
    roles() {
      return [
        { value: "user", label: tt("users.roleUser"), hint: tt("users.roleUserHint") },
        { value: "operator", label: tt("users.roleOperator"), hint: tt("users.roleOperatorHint") },
        { value: "helpdesk", label: tt("users.roleHelpdesk"), hint: tt("users.roleHelpdeskHint") },
        { value: "readonly", label: tt("users.roleReadonly"), hint: tt("users.roleReadonlyHint") },
        { value: "admin", label: tt("users.roleAdmin"), hint: tt("users.roleAdminHint") },
      ];
    },
    usageMap() {
      const m = {};
      for (const r of this.usage || []) m[r.id] = r;
      return m;
    },
    usageRows() {
      const map = this.usageMap;
      return [...(store.users || [])].sort((a, b) => (map[b.id]?.usedBytes || 0) - (map[a.id]?.usedBytes || 0))
        .map((u) => ({ ...u, usage: map[u.id] }));
    },
    totalUsed() {
      return Object.values(this.usageMap).reduce((s, r) => (s + (r.usedBytes || 0)), 0);
    },
    feishuUsers() {
      return (store.users || []).filter((u) => u.feishuOpenId);
    },
    sheetItems() {
      const row = this.sheet.row;
      if (!row) return [];
      const self = row.id === store.me.id;
      return [
        { key: "groups", label: tt("networks.groups"), icon: "Avatar" },
        ...(this.isPending(row) ? [{ key: "approve", label: tt("users.approve"), icon: "CircleCheck" }] : []),
        { key: "edit", label: tt("common.edit"), icon: "Edit" },
        { key: "deactivate", label: tt("users.deactivate"), icon: "SwitchButton", disabled: self },
        { key: "delete", label: tt("common.delete"), icon: "Delete", danger: true, disabled: self },
      ];
    },
  },
  async mounted() {
    registerRouteRefresh("users", () => this.loadCards());
    await this.loadCards();
  },
  beforeUnmount() {
    unregisterRouteRefresh("users");
  },
  methods: {
    async retryLoad() {
      delete store.sectionErrors.users;
      await refreshSection("users", "groups");
    },
    tt,
    displayName,
    displayNameForUsername,
    fmtBytes,
    async loadCards() {
      if (!isAdmin()) return;
      api("/api/admin/netdisk/usage")
        .then((rows) => { this.usage = rows || []; })
        .catch(() => { this.usage = []; });
      api("/api/admin/tasks")
        .then((rows) => { this.tasks = rows || []; })
        .catch(() => { this.tasks = []; });
    },
    rowClass({ row }) {
      return [row.disabled ? "row-muted" : "", store.isMobile ? "row-tappable" : ""].filter(Boolean).join(" ");
    },
    onUserRowClick(row) {
      if (!store.isMobile) return;
      this.sheet = { visible: true, row };
    },
    onGroupRowClick(row) {
      if (!store.isMobile) return;
      this.openGroupSettings(row);
    },
    onSheetSelect(item) {
      const row = this.sheet.row;
      this.sheet.visible = false;
      if (!row) return;
      if (item.key === "groups") this.openGroups(row);
      else if (item.key === "approve") this.approve(row);
      else if (item.key === "edit") this.openEdit(row);
      else if (item.key === "deactivate") this.deactivate(row);
      else if (item.key === "delete") this.remove(row);
    },
    portsText(user) {
      return user.portPrefix ? `${user.portPrefix * 100}-${user.portPrefix * 100 + 99}` : tt("users.portsNotAssigned");
    },
    roleLabel(user) {
      if (user.role === "admin") return tt("users.roleAdminBadge");
      if (this.isPending(user)) return tt("users.rolePending");
      const r = this.roles.find((x) => x.value === user.role);
      return r ? r.label : user.role;
    },
    isPending(user) {
      return user.group === "pending";
    },
    langLabel(lang) {
      return lang === "zh_CN" ? "中文" : lang === "en_US" ? "English" : tt("users.notSet");
    },
    formatQuota(bytes) {
      if (!bytes) return tt("users.unlimited");
      const gb = bytes / 1024 / 1024 / 1024;
      if (gb >= 1) return `${gb.toFixed(1)} GB`;
      const mb = bytes / 1024 / 1024;
      if (mb >= 1) return `${mb.toFixed(1)} MB`;
      return `${bytes} B`;
    },
    quotaPct(row) {
      const quota = row.usage?.quotaBytes || 0;
      const used = row.usage?.usedBytes || 0;
      return quota > 0 ? Math.min(100, Math.round((used / quota) * 100)) : 0;
    },
    quotaText(row) {
      const quota = row.usage?.quotaBytes || 0;
      return quota > 0 ? `${this.quotaPct(row)}% / ${fmtBytes(quota)}` : tt("users.unlimited");
    },
    taskLabel(task) {
      return tt(TASK_KIND_LABEL_KEY[task.kind] || "") || task.kind;
    },
    elapsed(startedAt) {
      return formatElapsed(startedAt);
    },
    async createGroup() {
      let name;
      try {
        ({ value: name } = await ElMessageBox.prompt(tt("users.groupCreatePrompt"), tt("users.newGroup"), {
          inputPlaceholder: tt("users.groupNamePlaceholder"),
          confirmButtonText: tt("common.confirm"),
          cancelButtonText: tt("common.cancel"),
        }));
      } catch { return; }
      name = (name || "").trim();
      if (!name) return;
      try {
        await api("/api/groups", { method: "POST", body: JSON.stringify({ name }) });
        await refreshSection("users", "groups");
        ElMessage.success(tt("users.groupCreated"));
      } catch (err) {
        ElMessage.error(errText(err));
      }
    },
    openCreateUser() {
      this.userForm = { username: "", password: "", role: "user", containerCap: 10, netdiskQuotaGB: 0, groupId: this.defaultGroupId() };
      this.createVisible = true;
    },
    async sendFeishuTest() {
      if (!this.feishuTest.userId) return;
      this.feishuTestSending = true;
      try {
        await api("/api/settings/feishu/test", {
          method: "POST",
          body: JSON.stringify({ userId: this.feishuTest.userId, message: this.feishuTest.message || "" }),
        });
        ElMessage.success(tt("users.feishuTestSent"));
      } catch (err) {
        ElMessage.error(errText(err));
      } finally {
        this.feishuTestSending = false;
      }
    },
    defaultGroupId() {
      return ((store.groups || []).find((g) => g.name === "users") || {}).id || 0;
    },
    async createUser() {
      if (this.creating) return;
      const f = this.userForm;
      const payload = {
        username: f.username,
        password: f.password,
        role: f.role,
        containerCap: Number(f.containerCap || 10),
        netdiskQuotaBytes: Math.round(Number(f.netdiskQuotaGB || 0) * 1024 * 1024 * 1024),
        groupId: Number(f.groupId) || ((store.groups || []).find((g) => g.name === "users") || {}).id || 0,
      };
      this.creating = true;
      try {
        await api("/api/users", { method: "POST", body: JSON.stringify(payload) });
        await refreshSection("users", "groups");
        this.createVisible = false;
        ElMessage.success(tt("users.userCreated"));
        this.userForm = { username: "", password: "", role: "user", containerCap: 10, netdiskQuotaGB: 0, groupId: this.defaultGroupId() };
      } catch (err) {
        if (err.message === "user capacity full") ElMessage.error(tt("users.capacityFull"));
        else ElMessage.error(errText(err));
      } finally {
        this.creating = false;
      }
    },
    openGroupSettings(group) {
      this.groupDialog = {
        visible: true,
        id: group.id,
        name: group.name,
        netdiskPath: group.netdiskPath || "",
        backupPath: group.backupPath || "",
        sharedDiskPath: group.sharedDiskPath || "",
        language: group.language || "",
        orig: {
          netdiskPath: group.netdiskPath || "",
          backupPath: group.backupPath || "",
          sharedDiskPath: group.sharedDiskPath || "",
          language: group.language || "",
        },
      };
    },
    async saveGroupSettings() {
      const d = this.groupDialog;
      const o = d.orig;
      const calls = [];
      if (d.netdiskPath.trim() !== o.netdiskPath) calls.push(["/api/groups/netdisk", { groupId: d.id, path: d.netdiskPath.trim() }]);
      if (d.backupPath.trim() !== o.backupPath) calls.push(["/api/groups/backup", { groupId: d.id, path: d.backupPath.trim() }]);
      if (d.sharedDiskPath.trim() !== o.sharedDiskPath) calls.push(["/api/groups/shareddisk", { groupId: d.id, path: d.sharedDiskPath.trim() }]);
      if (d.language && d.language !== o.language) calls.push(["/api/admin/group/language", { groupId: d.id, language: d.language }]);
      try {
        for (const [url, body] of calls) await api(url, { method: "POST", body: JSON.stringify(body) });
        await refreshSection("users", "groups");
        this.groupDialog.visible = false;
        if (calls.length) ElMessage.success(tt("users.groupSettingsSaved"));
      } catch (err) {
        ElMessage.error(errText(err));
      }
    },
    openGroups(user) {
      this.groupsDialog = {
        visible: true,
        id: user.id,
        name: displayName(user) || user.username,
        groupId: ((store.groups || []).find((g) => g.name === user.group) || {}).id || 0,
      };
    },
    async saveGroups() {
      try {
        await api("/api/users/group", {
          method: "POST",
          body: JSON.stringify({ userId: Number(this.groupsDialog.id), groupId: Number(this.groupsDialog.groupId) }),
        });
        await refreshSection("users", "groups");
        this.groupsDialog.visible = false;
        ElMessage.success(tt("users.groupsUpdated"));
      } catch (err) {
        ElMessage.error(errText(err));
      }
    },
    openEdit(user) {
      this.editDialog = {
        visible: true,
        id: user.id,
        name: displayName(user),
        role: user.role || "user",
        containerCap: user.containerCap,
        netdiskQuotaGB: (user.netdiskQuotaBytes / 1024 / 1024 / 1024).toFixed(2),
        portPrefix: user.portPrefix || this.nextPortPrefix(),
        password: "",
        enabled: !user.disabled,
        saving: false,
      };
    },
    nextPortPrefix() {
      const used = new Set((store.users || []).map((u) => Number(u.portPrefix)).filter((n) => n >= 100));
      let p = 100;
      while (used.has(p) && p <= 655) p++;
      return p <= 655 ? p : "";
    },
    async batchApprovePending() {
      const pending = (store.users || []).filter((u) => this.isPending(u));
      if (!pending.length) return;
      try {
        await ElMessageBox.confirm(tt("users.approveAllConfirm", { n: pending.length }), tt("users.approve"), {
          confirmButtonText: tt("common.confirm"),
          cancelButtonText: tt("common.cancel"),
        });
      } catch { return; }
      let ok = 0;
      for (const u of pending) {
        try {
          await api("/api/users/approve", { method: "POST", body: JSON.stringify({ userId: u.id }) });
          ok++;
        } catch { /* continue */ }
      }
      await refreshSection("users", "groups");
      ElMessage.success(tt("users.userApproved") + ` (${ok}/${pending.length})`);
    },
    async saveUser() {
      const e = this.editDialog;
      if (e.saving) return;
      const portPrefixRaw = String(e.portPrefix).trim();
      const payload = {
        id: Number(e.id),
        role: e.role,
        containerCap: Number(e.containerCap || 10),
        netdiskQuotaBytes: Math.round(Number(e.netdiskQuotaGB || 0) * 1024 * 1024 * 1024),
        portPrefix: portPrefixRaw === "" ? null : Number(portPrefixRaw),
        password: e.password || "",
        disabled: !e.enabled,
      };
      e.saving = true;
      try {
        await api("/api/users/update", { method: "POST", body: JSON.stringify(payload) });
        await refreshSection("users", "groups");
        this.editDialog.visible = false;
        ElMessage.success(tt("users.userUpdated"));
      } catch (err) {
        ElMessage.error(errText(err));
      } finally {
        this.editDialog.saving = false;
      }
    },
    async approve(user) {
      try {
        await ElMessageBox.confirm(tt("users.approveConfirm", { userName: user.username }), tt("users.approve"), {
          confirmButtonText: tt("common.confirm"),
          cancelButtonText: tt("common.cancel"),
        });
      } catch { return; }
      try {
        await api("/api/users/approve", { method: "POST", body: JSON.stringify({ userId: user.id }) });
        await refreshSection("users", "groups");
        ElMessage.success(tt("users.userApproved"));
      } catch (err) {
        ElMessage.error(errText(err));
      }
    },
    async deactivate(user) {
      if (user.id === store.me.id) {
        ElMessage.warning(tt("users.cannotDeactivateSelf"));
        return;
      }
      try {
        await ElMessageBox.confirm(tt("users.deactivateConfirm", { userName: user.username }), tt("users.deactivate"), {
          confirmButtonText: tt("common.confirm"),
          cancelButtonText: tt("common.cancel"),
          type: "warning",
        });
      } catch { return; }
      try {
        await api("/api/users/deactivate", { method: "POST", body: JSON.stringify({ id: user.id }) });
        await refreshSection("users", "groups");
        ElMessage.success(tt("users.userDeactivated"));
      } catch (err) {
        ElMessage.error(errText(err));
      }
    },
    async remove(user) {
      if (user.id === store.me.id) {
        ElMessage.warning(tt("users.cannotDeleteSelf"));
        return;
      }
      try {
        await ElMessageBox.confirm(tt("users.deleteConfirm", { userName: user.username }), tt("common.delete"), {
          confirmButtonText: tt("common.confirm"),
          cancelButtonText: tt("common.cancel"),
          type: "warning",
        });
      } catch { return; }
      try {
        await api("/api/users/delete", { method: "POST", body: JSON.stringify({ id: user.id }) });
        await refreshSection("users", "groups");
        ElMessage.success(tt("users.userDeleted"));
      } catch (err) {
        ElMessage.error(errText(err));
      }
    },
  },
};
</script>

<style scoped>
.users-duo { display: grid; grid-template-columns: minmax(0, 1fr) minmax(0, 1fr); gap: 20px; align-items: start; }
.user-actions { display: flex; align-items: center; gap: 4px; flex-wrap: nowrap; }
.form-grid { display: grid; grid-template-columns: repeat(2, minmax(0, 1fr)); gap: 0 12px; }
.feishu-test-form { display: flex; gap: 10px; flex-wrap: wrap; align-items: center; }
.feishu-test-user { width: 220px; flex: none; }
.feishu-test-msg { flex: 1; min-width: 200px; }
.check-grid { display: flex; flex-wrap: wrap; gap: 8px 14px; }
.check-grid.col { flex-direction: column; align-items: flex-start; }
.sheet-meta { display: flex; flex-direction: column; gap: 3px; margin: 8px 0 12px; }
.sheet-meta-line { color: var(--muted); font-size: 12px; word-break: break-word; }
:deep(.row-muted) { opacity: 0.55; }
@media (max-width: 1100px) {
  .users-duo { grid-template-columns: minmax(0, 1fr); }
}
</style>
