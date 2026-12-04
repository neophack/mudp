<template>
  <el-dialog :model-value="visible" :title="tt('netdetail.title', { name: display })" width="720px" top="5vh" append-to-body @update:model-value="onVisible">
    <div v-if="!loaded" class="empty-state">{{ tt("common.loadingDots") }}</div>
    <div v-else-if="error" class="error-box">
      <span>✗ {{ error }}</span>
      <el-button size="small" @click="load">{{ tt("common.retry") }}</el-button>
    </div>
    <template v-else>
      <div class="detail-head">
        <div class="spacer"></div>
        <el-button size="small" icon="Refresh" @click="load">{{ tt("action.refresh") }}</el-button>
      </div>
      <dl class="detail">
        <dt>{{ tt("common.name") }}</dt><dd>{{ n.name }}</dd>
        <dt>{{ tt("netdetail.fullName") }}</dt>
        <dd class="mono copy-row">
          <span>{{ n.fullName }}</span>
          <el-button link size="small" icon="CopyDocument" :title="tt('common.copy')" @click="copyVal(n.fullName)" />
        </dd>
        <dt>{{ tt("common.driver") }}</dt><dd>{{ n.driver || "—" }}</dd>
        <dt>{{ tt("netdetail.subnet") }}</dt>
        <dd class="mono copy-row">
          <span>{{ n.subnet || "auto" }}</span>
          <el-button v-if="n.subnet" link size="small" icon="CopyDocument" :title="tt('common.copy')" @click="copyVal(n.subnet)" />
        </dd>
        <dt>{{ tt("netdetail.gateway") }}</dt>
        <dd class="mono copy-row">
          <span>{{ n.gateway || "—" }}</span>
          <el-button v-if="n.gateway" link size="small" icon="CopyDocument" :title="tt('common.copy')" @click="copyVal(n.gateway)" />
        </dd>
        <dt v-if="n.ipRange">{{ tt("netdetail.ipRange") }}</dt><dd v-if="n.ipRange" class="mono">{{ n.ipRange }}</dd>
        <dt>{{ tt("netdetail.ipv6") }}</dt><dd>{{ n.ipv6 ? tt("netdetail.enabled") : tt("netdetail.disabled") }}</dd>
        <dt>{{ tt("networks.badgeInternal") }}</dt><dd>{{ n.internal ? tt("netdetail.internalOn") : tt("netdetail.disabled") }}</dd>
        <dt>{{ tt("netdetail.connectedContainers") }}</dt><dd>{{ tt("netdetail.attached", { n: (n.containers || []).length }) }}</dd>
      </dl>
      <section class="detail-settings">
        <h3>{{ tt("netdetail.connectedContainers") }}</h3>
        <el-table :data="n.containers || []" size="small" :empty-text="tt('netdetail.noContainers')">
          <el-table-column :label="tt('containers.colContainer')">
            <template #default="{ row }">
              <div class="primary-line" :title="row.name">{{ row.name }}</div>
              <div class="secondary-line mono" :title="row.id">{{ row.id.slice(0, 12) }}</div>
            </template>
          </el-table-column>
          <el-table-column :label="tt('netdetail.colIpv4')" width="150">
            <template #default="{ row }">
              <span class="mono copy-row">
                <span>{{ row.ipv4 || "—" }}</span>
                <el-button v-if="row.ipv4" link size="small" icon="CopyDocument" @click="copyVal(row.ipv4)" />
              </span>
            </template>
          </el-table-column>
          <el-table-column :label="tt('netdetail.colIpv6')" width="190">
            <template #default="{ row }">
              <span class="mono copy-row">
                <span class="ellipsis">{{ row.ipv6 || "—" }}</span>
                <el-button v-if="row.ipv6" link size="small" icon="CopyDocument" @click="copyVal(row.ipv6)" />
              </span>
            </template>
          </el-table-column>
          <el-table-column v-if="canMutate()" :label="tt('common.actions')" width="70">
            <template #default="{ row }">
              <el-button link icon="SwitchButton" class="warn-text" :title="tt('netdetail.detach')" @click="detach(row)" />
            </template>
          </el-table-column>
        </el-table>
      </section>
      <section v-if="canMutate() && attachCandidates.length" class="detail-settings">
        <h3>{{ tt("netdetail.attachTitle") }}</h3>
        <div class="attach-row">
          <el-select v-model="attachId" size="small" filterable style="flex: 1">
            <el-option v-for="c in attachCandidates" :key="c.id" :value="c.id" :label="c.name || c.fullName">
              <span>{{ c.name || c.fullName }}</span>
              <span class="hint" style="margin-left: 8px">{{ c.image || c.Image }}</span>
            </el-option>
          </el-select>
          <el-button type="primary" size="small" :loading="attaching" @click="attach">{{ tt("netdetail.attach") }}</el-button>
        </div>
      </section>
    </template>
  </el-dialog>
</template>

<script>
import { ElMessage, ElMessageBox } from "element-plus";
import { api, copyText } from "@/api";
import { store, canMutate, refreshSection } from "@/store";
import { tt, errText } from "@/i18n";

export default {
  name: "NetworkDetailDialog",
  props: {
    visible: { type: Boolean, default: false },
    name: { type: String, default: "" },
    display: { type: String, default: "" },
  },
  data() {
    return {
      n: null,
      error: "",
      loaded: false,
      attachId: "",
      attaching: false,
      loadSeq: 0,
    };
  },
  computed: {
    attachCandidates() {
      const attached = new Set((this.n?.containers || []).map((c) => c.id));
      return (store.containers || []).filter((c) => c.state === "running" && !attached.has(c.id));
    },
  },
  watch: {
    visible(v) {
      if (v) this.load();
      else this.n = null;
    },
  },
  methods: {
    tt,
    canMutate,
    onVisible(v) {
      this.$emit("update:visible", v);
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
        const n = await api("/api/networks/inspect?name=" + encodeURIComponent(this.name));
        if (seq !== this.loadSeq) return;
        this.n = n;
        this.attachId = this.attachCandidates.length ? this.attachCandidates[0].id : "";
      } catch (err) {
        if (seq !== this.loadSeq) return;
        this.error = err.message;
        this.n = null;
      } finally {
        if (seq === this.loadSeq) this.loaded = true;
      }
    },
    async attach() {
      if (!this.attachId || this.attaching) return;
      this.attaching = true;
      try {
        await api("/api/networks/connect", {
          method: "POST",
          body: JSON.stringify({ name: this.name, containerId: this.attachId }),
        });
        ElMessage.success(tt("netdetail.attachedOk"));
        await refreshSection("containers");
        await this.load();
      } catch (err) {
        ElMessage.error(errText(err));
      } finally {
        this.attaching = false;
      }
    },
    async detach(c) {
      try {
        await ElMessageBox.confirm(tt("netdetail.detachConfirm"), tt("netdetail.detach"), {
          confirmButtonText: tt("common.confirm"),
          cancelButtonText: tt("common.cancel"),
          type: "warning",
        });
      } catch { return; }
      try {
        await api("/api/networks/disconnect", {
          method: "POST",
          body: JSON.stringify({ name: this.name, containerId: c.id }),
        });
        ElMessage.success(tt("netdetail.detachedOk"));
        await refreshSection("containers");
        await this.load();
      } catch (err) {
        ElMessage.error(errText(err));
      }
    },
  },
};
</script>

<style scoped>
.detail-head { display: flex; align-items: center; margin-bottom: 8px; }
dl.detail { display: grid; grid-template-columns: max-content 1fr; gap: 6px 16px; margin: 0 0 14px; font-size: 13px; }
dl.detail dt { color: var(--muted); }
dl.detail dd { margin: 0; word-break: break-word; }
.copy-row { display: inline-flex; align-items: center; gap: 4px; max-width: 100%; }
.detail-settings { margin-bottom: 12px; }
.detail-settings h3 { margin: 0 0 8px; font-size: 13.5px; }
.attach-row { display: flex; gap: 10px; }
</style>
