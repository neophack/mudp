<template>
  <div class="stack">
    <div class="toolbar">
      <el-input v-model="search" :placeholder="tt('common.search')" prefix-icon="Search" clearable style="width: 260px" />
      <div class="spacer"></div>
      <el-button v-if="isAdmin()" type="primary" @click="dialog = true">{{ tt("networks.newNetwork") }}</el-button>
    </div>

    <div v-if="s.sectionErrors.networks" class="card">
      <div class="error-box">
        <span>✗ {{ tt("networks.loadFailed") }}</span>
        <el-button size="small" @click="retryLoad">{{ tt("common.retry") }}</el-button>
      </div>
    </div>

    <el-alert v-if="isAdmin()" type="info" :closable="false" show-icon :title="tt('networks.adminHint')" />

    <div class="card">
      <el-table
        :data="filtered"
        size="small"
        :empty-text="tt('networks.noNetworksCreate')"
        :row-class-name="s.isMobile ? 'row-tappable' : ''"
        @row-click="onRowClick"
      >
        <el-table-column :label="tt('common.name')" :min-width="s.isMobile ? 150 : 210">
          <template #default="{ row }">
            <div class="primary-line">
              <span class="net-name" :title="row.name">{{ row.name }}</span>
              <el-tag v-if="row.system" size="small" type="info">{{ tt("networks.badgeSystem") }}</el-tag>
              <el-tag v-else-if="row.external" size="small" type="info">{{ tt("networks.badgeHost") }}</el-tag>
              <el-tag v-else-if="row.shared" size="small" type="info">{{ tt("networks.badgeShared") }}</el-tag>
              <el-tag v-if="row.internal" size="small" type="info">{{ tt("networks.badgeInternal") }}</el-tag>
              <el-tag v-if="row.forward" size="small" type="success">{{ tt("networks.badgeForward") }}</el-tag>
            </div>
            <div v-if="s.isMobile" class="secondary-line mono" :title="row.subnet">{{ row.subnet || "—" }}</div>
          </template>
        </el-table-column>
        <el-table-column v-if="!s.isMobile" :label="tt('common.driver')" width="100">
          <template #default="{ row }"><el-tag size="small" type="info">{{ row.driver }}</el-tag></template>
        </el-table-column>
        <el-table-column v-if="!s.isMobile" :label="tt('networks.colSubnet')" min-width="150">
          <template #default="{ row }"><span class="secondary-line mono" :title="row.subnet">{{ row.subnet || "—" }}</span></template>
        </el-table-column>
        <el-table-column v-if="!s.isMobile" :label="tt('common.containers')" width="100">
          <template #default="{ row }"><span class="tabular">{{ row.containers || 0 }}</span></template>
        </el-table-column>
        <el-table-column v-if="!s.isMobile" :label="tt('common.owner')" width="110">
          <template #default="{ row }"><span class="secondary-line" :title="row.owner">{{ row.owner || tt("networks.badgeSystem") }}</span></template>
        </el-table-column>
        <el-table-column v-if="isAdmin() && !s.isMobile" :label="tt('networks.colGroups')" width="140">
          <template #default="{ row }"><span class="secondary-line" :title="groupsCell(row)">{{ groupsCell(row) }}</span></template>
        </el-table-column>
        <el-table-column v-if="!s.isMobile" :label="tt('common.actions')" width="220" fixed="right">
          <template #default="{ row }">
            <div class="net-actions">
              <el-button size="small" @click="detail(row)">{{ tt("networks.details") }}</el-button>
              <el-button v-if="isAdmin() && (!row.system || row.name === 'bridge')" link size="small" @click="openShare(row)">{{ tt("networks.groups") }}</el-button>
              <el-button v-if="isAdmin() && row.attachable" link size="small" :class="{ 'ok-text': row.forward }" :title="row.forward ? tt('networks.forwardTitleOn') : tt('networks.forwardTitleOff')" @click="toggleForward(row)">
                {{ row.forward ? tt("networks.forwarding") : tt("networks.forward") }}
              </el-button>
              <el-button v-if="canMutate() && row.canDelete" link icon="Delete" class="danger-text" :title="tt('common.delete')" @click="remove(row)" />
            </div>
          </template>
        </el-table-column>
      </el-table>
    </div>

    <action-sheet
      v-model:visible="sheet.visible"
      :title="sheet.row?.name || ''"
      :subtitle="sheetSubtitle"
      :items="sheetItems"
      :columns="4"
      @select="onSheetSelect"
    />

    <el-dialog v-model="dialog" :title="tt('networks.newTitle')" width="480px" append-to-body>
      <el-form label-position="top">
        <el-form-item :label="tt('common.name')" required>
          <el-input v-model="form.name" :placeholder="tt('networks.namePlaceholder')" />
        </el-form-item>
        <div class="form-row-2">
          <el-form-item :label="tt('common.driver')">
            <el-select v-model="form.driver" style="width: 100%">
              <el-option value="bridge" label="bridge" />
              <el-option value="overlay" label="overlay" />
              <el-option value="macvlan" label="macvlan" />
            </el-select>
          </el-form-item>
          <el-form-item :label="tt('networks.colSubnet')">
            <el-input v-model="form.subnet" class="mono" :placeholder="tt('networks.subnetPlaceholder')" />
          </el-form-item>
        </div>
        <el-collapse>
          <el-collapse-item :title="tt('networks.advancedIpam')">
            <el-form-item :label="tt('netdetail.gateway')">
              <el-input v-model="form.gateway" class="mono" :placeholder="tt('networks.gatewayPlaceholder')" />
            </el-form-item>
            <el-form-item :label="tt('netdetail.ipRange')">
              <el-input v-model="form.ipRange" class="mono" :placeholder="tt('networks.ipRangePlaceholder')" />
            </el-form-item>
            <div class="check-grid">
              <el-checkbox v-model="form.ipv6">{{ tt("networks.enableIpv6") }}</el-checkbox>
              <el-checkbox v-model="form.internal">{{ tt("networks.internal") }}</el-checkbox>
            </div>
          </el-collapse-item>
        </el-collapse>
      </el-form>
      <template #footer>
        <el-button @click="dialog = false">{{ tt("common.cancel") }}</el-button>
        <el-button type="primary" @click="submit">{{ tt("common.create") }}</el-button>
      </template>
    </el-dialog>

    <el-dialog v-model="share.visible" :title="tt('networks.groupsTitle', { name: share.name })" width="420px" append-to-body>
      <p class="hint" style="margin-top: 0">{{ share.system ? tt("networks.groupsHintSystem") : tt("networks.groupsHint") }}</p>
      <el-checkbox-group v-if="s.groups.length" v-model="share.groupIds" class="check-col">
        <el-checkbox v-for="g in s.groups" :key="g.id" :value="g.id">{{ g.name }}</el-checkbox>
      </el-checkbox-group>
      <span v-else class="hint">{{ tt("networks.noGroupsYet") }}</span>
      <template #footer>
        <el-button @click="share.visible = false">{{ tt("common.cancel") }}</el-button>
        <el-button type="primary" @click="submitShare">{{ tt("common.save") }}</el-button>
      </template>
    </el-dialog>

    <network-detail-dialog v-model:visible="detailState.visible" :name="detailState.fullName" :display="detailState.name" />
  </div>
</template>

<script>
import { ElMessage, ElMessageBox } from "element-plus";
import { api } from "@/api";
import { store, isAdmin, canMutate, refreshSection } from "@/store";
import { tt, errText } from "@/i18n";
import NetworkDetailDialog from "@/components/network/NetworkDetailDialog.vue";
import ActionSheet from "@/components/ActionSheet.vue";

export default {
  name: "Networks",
  components: { ActionSheet, NetworkDetailDialog },
  data() {
    return {
      s: store,
      search: "",
      dialog: false,
      sheet: { visible: false, row: null },
      form: { name: "", driver: "bridge", subnet: "", gateway: "", ipRange: "", ipv6: false, internal: false },
      share: { visible: false, fullName: "", name: "", system: false, groupIds: [] },
      detailState: { visible: false, fullName: "", name: "" },
    };
  },
  computed: {
    filtered() {
      const q = this.search.trim().toLowerCase();
      if (!q) return this.s.networks;
      return (this.s.networks || []).filter((n) => String(n.name || "").toLowerCase().includes(q) || String(n.subnet || "").toLowerCase().includes(q));
    },
    sheetSubtitle() {
      const r = this.sheet.row;
      if (!r) return "";
      return `${r.driver || "bridge"} · ${r.subnet || "—"}`;
    },
    sheetItems() {
      const r = this.sheet.row;
      if (!r) return [];
      const items = [{ key: "detail", label: tt("networks.details"), icon: "InfoFilled" }];
      if (isAdmin() && (!r.system || r.name === "bridge")) items.push({ key: "groups", label: tt("networks.groups"), icon: "Share" });
      if (isAdmin() && r.attachable) items.push({ key: "forward", label: r.forward ? tt("networks.forwarding") : tt("networks.forward"), icon: "SwitchButton" });
      if (canMutate() && r.canDelete) items.push({ key: "delete", label: tt("common.delete"), icon: "Delete", danger: true });
      return items;
    },
  },
  methods: {
    async retryLoad() {
      delete store.sectionErrors.networks;
      await refreshSection("networks");
    },
    tt,
    isAdmin,
    canMutate,
    onRowClick(row) {
      if (!store.isMobile) return;
      this.sheet = { visible: true, row };
    },
    onSheetSelect(item) {
      const row = this.sheet.row;
      this.sheet.visible = false;
      if (!row) return;
      if (item.key === "detail") this.detail(row);
      else if (item.key === "groups") this.openShare(row);
      else if (item.key === "forward") this.toggleForward(row);
      else if (item.key === "delete" && canMutate()) this.remove(row);
    },
    groupsCell(n) {
      const groups = n.groups || [];
      if (groups.length) return groups.join(", ");
      if (n.system) return n.name === "bridge" ? tt("networks.everyone") : "—";
      return "—";
    },
    detail(n) {
      this.detailState = { visible: true, fullName: n.fullName || n.name, name: n.name };
    },
    openShare(n) {
      const current = new Set(n.groups || []);
      this.share = {
        visible: true,
        fullName: n.fullName || n.name,
        name: n.name,
        system: !!n.system,
        groupIds: (store.groups || []).filter((g) => current.has(g.name)).map((g) => g.id),
      };
    },
    async submitShare() {
      try {
        await api("/api/networks/access", { method: "POST", body: JSON.stringify({ name: this.share.fullName, groupIds: this.share.groupIds.map(Number) }) });
        await refreshSection("networks");
        this.share.visible = false;
        ElMessage.success(tt("networks.accessUpdated"));
      } catch (err) {
        ElMessage.error(errText(err));
      }
    },
    async toggleForward(n) {
      const forward = !n.forward;
      if (forward) {
        try {
          await ElMessageBox.confirm(tt("networks.forwardConfirm", { name: n.name }), tt("networks.forward"), {
            confirmButtonText: tt("common.confirm"),
            cancelButtonText: tt("common.cancel"),
            type: "warning",
          });
        } catch { return; }
      }
      try {
        const res = await api("/api/networks/forward", {
          method: "POST",
          body: JSON.stringify({ name: n.fullName || n.name, forward }),
        });
        store.forwards = null;
        await refreshSection("networks");
        if (res.warning) {
          ElMessage.warning(tt("networks.forwardSavedWarn", { warn: res.warning }));
        } else {
          ElMessage.success(forward ? tt("networks.forwardOn", { name: n.name }) : tt("networks.forwardOff", { name: n.name }));
        }
      } catch (err) {
        ElMessage.error(errText(err));
      }
    },
    async submit() {
      if (!this.form.name.trim()) return;
      try {
        await api("/api/networks", { method: "POST", body: JSON.stringify({ ...this.form, name: this.form.name.trim() }) });
        await refreshSection("networks");
        this.dialog = false;
        this.form = { name: "", driver: "bridge", subnet: "", gateway: "", ipRange: "", ipv6: false, internal: false };
        ElMessage.success(tt("networks.created"));
      } catch (err) {
        ElMessage.error(errText(err));
      }
    },
    async remove(n) {
      try {
        await ElMessageBox.confirm(tt("networks.deleteConfirm", { name: n.name }), tt("common.delete"), {
          confirmButtonText: tt("common.confirm"),
          cancelButtonText: tt("common.cancel"),
          type: "warning",
        });
      } catch { return; }
      try {
        await api("/api/networks/delete", { method: "POST", body: JSON.stringify({ name: n.fullName || n.name }) });
        await refreshSection("networks");
        ElMessage.success(tt("networks.deleted"));
      } catch (err) {
        ElMessage.error(errText(err));
      }
    },
  },
};
</script>

<style scoped>
.form-row-2 { display: grid; grid-template-columns: repeat(2, minmax(0, 1fr)); gap: 0 12px; }
@media (max-width: 640px) { .form-row-2 { grid-template-columns: 1fr; } }
.net-actions { display: flex; align-items: center; gap: 6px; }
.primary-line { display: flex; align-items: center; gap: 6px; flex-wrap: wrap; }
.net-name { min-width: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; font-weight: 600; }
.check-grid { display: flex; flex-wrap: wrap; gap: 8px 16px; }
.check-col { display: flex; flex-direction: column; gap: 8px; }
</style>
