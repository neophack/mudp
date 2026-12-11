<template>
  <div class="stack">
    <div class="toolbar">
      <el-input v-model="search" :placeholder="tt('common.search')" prefix-icon="Search" clearable style="width: 260px" />
      <el-tabs v-if="canMutate()" v-model="activeTab" class="inline-tabs" @tab-change="onTabChange">
        <el-tab-pane :label="tt('images.title')" name="managed" />
        <el-tab-pane :label="tt('images.localInventory')" name="local" />
      </el-tabs>
      <div class="spacer"></div>
      <div v-if="isAdmin()" class="page-actions">
        <el-button v-if="activeTab === 'local'" :loading="pruning" @click="pruneImages">{{ tt("volumes.pruneUnused") }}</el-button>
        <el-button v-if="activeTab === 'local'" icon="Refresh" :loading="localLoading" @click="loadLocal">{{ tt("action.refresh") }}</el-button>
        <el-button :title="tt('images.buildTitle')" @click="openBuild">{{ tt("images.build") }}</el-button>
        <el-button :title="tt('images.importTitle')" @click="openImport">{{ tt("images.import") }}</el-button>
        <el-button :title="tt('images.registerTitle')" @click="openRegister">{{ tt("images.register") }}</el-button>
        <el-button type="primary" @click="openPull">{{ tt("images.pull") }}</el-button>
      </div>
    </div>

    <div v-if="s.sectionErrors.images && activeTab === 'managed'" class="card">
      <div class="error-box">
        <span>✗ {{ tt("images.loadFailed") }}</span>
        <el-button size="small" @click="retryLoad">{{ tt("common.retry") }}</el-button>
      </div>
    </div>

    <div v-if="activeTab === 'managed'" class="card">
      <el-table
        :data="filtered"
        size="small"
        :empty-text="isAdmin() ? tt('images.noImagesAdmin') : tt('images.noImages')"
        :row-class-name="s.isMobile ? 'row-tappable' : ''"
        @row-click="onRowClick"
      >
        <el-table-column :label="tt('common.name')" :min-width="s.isMobile ? 150 : 240">
          <template #default="{ row }">
            <div class="primary-line" :title="row.name">
              {{ row.name }}
              <el-tag v-if="row.isStale" size="small" type="warning" :title="tt('images.staleTitle')">{{ tt("images.staleBadge") }}</el-tag>
            </div>
            <div class="secondary-line mono" :title="row.dockerRef">{{ row.dockerRef }}</div>
            <div v-if="row.preset && row.preset.description" class="secondary-line" :title="row.preset.description">{{ row.preset.description }}</div>
          </template>
        </el-table-column>
        <el-table-column v-if="!s.isMobile" :label="tt('images.colSource')" min-width="160">
          <template #default="{ row }"><span class="secondary-line mono" :title="row.sourceRef">{{ row.sourceRef }}</span></template>
        </el-table-column>
        <el-table-column v-if="isAdmin() && !s.isMobile" :label="tt('images.colVisible')" width="130">
          <template #default="{ row }"><span class="secondary-line" :title="(row.groups || []).join(', ')">{{ (row.groups || []).join(", ") || tt("images.allUsers") }}</span></template>
        </el-table-column>
        <el-table-column v-if="!s.isMobile" :label="tt('images.colDefaults')" min-width="210">
          <template #default="{ row }"><span class="secondary-line" :title="presetSummary(row.preset)">{{ presetSummary(row.preset) }}</span></template>
        </el-table-column>
        <el-table-column v-if="!s.isMobile" :label="tt('common.actions')" :width="isAdmin() ? 250 : 120" fixed="right">
          <template #default="{ row }">
            <div class="img-actions">
              <el-button v-if="canMutate()" size="small" type="primary" plain @click.stop="launchContainer(row)">
                <el-icon style="margin-right: 3px"><VideoPlay /></el-icon>{{ tt("action.newContainer").replace(/^\+\s*/, "") }}
              </el-button>
              <template v-if="isAdmin()">
                <el-button v-if="row.isStale" link icon="Refresh" :title="tt('images.reRegisterTitle')" @click.stop="openReRegister(row)" />
                <el-button link icon="Setting" :title="tt('images.presetHint')" @click.stop="openPreset(row)" />
                <el-dropdown trigger="click" @command="(cmd) => runManagedCmd(cmd, row)">
                  <el-button link icon="MoreFilled" @click.stop />
                  <template #dropdown>
                    <el-dropdown-menu>
                      <el-dropdown-item command="retag">{{ tt("images.retag") }}</el-dropdown-item>
                      <el-dropdown-item command="push">{{ tt("images.push") }}</el-dropdown-item>
                      <el-dropdown-item command="export">{{ tt("images.exportTar") }}</el-dropdown-item>
                      <el-dropdown-item command="delete" divided><span class="danger-text">{{ tt("common.delete") }}</span></el-dropdown-item>
                    </el-dropdown-menu>
                  </template>
                </el-dropdown>
              </template>
            </div>
          </template>
        </el-table-column>
      </el-table>
    </div>

    <div v-else class="card">
      <div v-if="localError" class="error-box" style="margin-bottom: 10px">
        <span>✗ {{ localError }}</span>
        <el-button size="small" @click="loadLocal">{{ tt("common.retry") }}</el-button>
      </div>
      <el-table v-loading="localLoading" :data="filteredLocal" size="small" :empty-text="tt('images.noImages')">
        <el-table-column :label="tt('common.name')" min-width="260">
          <template #default="{ row }">
            <div class="tag-list">
              <el-tag v-for="tag in (row.repoTags && row.repoTags.length ? row.repoTags : ['<none>:<none>'])" :key="tag" size="small" class="mono">
                {{ tag }}
              </el-tag>
            </div>
            <div class="secondary-line mono" :title="row.id">{{ shortId(row.id) }}</div>
          </template>
        </el-table-column>
        <el-table-column :label="tt('common.size')" width="110">
          <template #default="{ row }"><span class="tabular">{{ fmtBytes(row.size) }}</span></template>
        </el-table-column>
        <el-table-column :label="tt('details.colCreated')" width="170">
          <template #default="{ row }">{{ row.created ? new Date(row.created * 1000).toLocaleString() : "—" }}</template>
        </el-table-column>
        <el-table-column :label="tt('common.actions')" width="220" fixed="right">
          <template #default="{ row }">
            <div class="img-actions">
              <el-button size="small" :disabled="!primaryRef(row)" @click="openRetag(primaryRef(row))">{{ tt("images.retag") }}</el-button>
              <el-button size="small" :disabled="!primaryRef(row)" @click="pushImage(primaryRef(row))">{{ tt("images.push") }}</el-button>
              <el-button link icon="Download" :title="tt('images.exportTar')" :disabled="!primaryRef(row)" @click="exportImage(primaryRef(row))" />
            </div>
          </template>
        </el-table-column>
      </el-table>
    </div>

    <action-sheet
      v-model:visible="sheet.visible"
      :title="sheet.row?.name || ''"
      :subtitle="sheet.row?.dockerRef || ''"
      :items="sheetItems"
      :columns="4"
      @select="onSheetSelect"
    />

    <create-dialog v-model:visible="createDialog.visible" :initial-image="createDialog.image" />

    <!-- Pull -->
    <el-dialog v-model="dialogs.pull" :title="tt('images.pullTitle')" width="480px" append-to-body>
      <el-form label-position="top">
        <el-form-item :label="tt('images.colSource')" required>
          <el-input v-model="pullForm.sourceRef" :placeholder="tt('images.pullSourcePlaceholder')" />
        </el-form-item>
        <el-form-item :label="tt('common.name')">
          <el-input v-model="pullForm.name" :placeholder="tt('images.pullNamePlaceholder')" />
        </el-form-item>
        <el-form-item :label="tt('images.visibleTo')">
          <el-checkbox-group v-model="pullForm.groupIds" class="check-grid">
            <el-checkbox v-for="g in s.groups" :key="g.id" :value="g.id">{{ g.name }}</el-checkbox>
          </el-checkbox-group>
          <span v-if="!s.groups.length" class="hint">{{ tt("networks.noGroupsYet") }}</span>
        </el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="dialogs.pull = false">{{ tt("common.cancel") }}</el-button>
        <el-button type="primary" @click="submitPull">{{ tt("images.pullPublish") }}</el-button>
      </template>
    </el-dialog>

    <!-- Build -->
    <el-dialog v-model="dialogs.build" :title="tt('images.buildTitle2')" width="600px" append-to-body top="4vh">
      <el-form label-position="top">
        <div class="form-row-2">
          <el-form-item :label="tt('images.tagsPlaceholder')" required>
            <el-input v-model="buildForm.tags" :placeholder="tt('images.tagsPlaceholder')" />
          </el-form-item>
          <el-form-item :label="tt('common.name')">
            <el-input v-model="buildForm.name" :placeholder="tt('images.namePlaceholder2')" />
          </el-form-item>
        </div>
        <el-form-item :label="tt('images.visibleTo')">
          <el-checkbox-group v-model="buildForm.groupIds" class="check-grid">
            <el-checkbox v-for="g in s.groups" :key="g.id" :value="g.id">{{ g.name }}</el-checkbox>
          </el-checkbox-group>
        </el-form-item>
        <el-form-item :label="tt('images.buildArgsPlaceholder')">
          <el-input v-model="buildForm.buildArgs" type="textarea" :rows="2" class="mono" :placeholder="tt('images.buildArgsPlaceholder')" />
        </el-form-item>
        <el-form-item :label="tt('images.dockerfile')" required>
          <el-input v-model="buildForm.dockerfile" type="textarea" :rows="10" class="mono" spellcheck="false" />
        </el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="dialogs.build = false">{{ tt("common.cancel") }}</el-button>
        <el-button type="primary" @click="submitBuild">{{ tt("images.build") }}</el-button>
      </template>
    </el-dialog>

    <!-- Import -->
    <el-dialog v-model="dialogs.import" :title="tt('images.importTitle2')" width="440px" append-to-body>
      <div class="import-file-row">
        <input ref="importPicker" type="file" accept=".tar" hidden @change="onImportPicked" />
        <el-button @click="$refs.importPicker.click()">{{ tt("images.chooseFile") }}</el-button>
        <span class="import-file-name ellipsis" :title="importFile ? importFile.name : ''">{{ importFile ? importFile.name : tt("images.noFileChosen") }}</span>
      </div>
      <p class="hint" style="margin-top: 10px">{{ tt("images.importHint") }}</p>
      <template #footer>
        <el-button @click="dialogs.import = false">{{ tt("common.cancel") }}</el-button>
        <el-button type="primary" @click="submitImport">{{ tt("images.import2") }}</el-button>
      </template>
    </el-dialog>

    <!-- Register -->
    <el-dialog v-model="dialogs.register" :title="tt('images.registerTitle')" width="460px" append-to-body>
      <el-form label-position="top">
        <el-form-item :label="tt('images.registerRefPlaceholder')" required>
          <el-input v-model="registerForm.dockerRef" :placeholder="tt('images.registerRefPlaceholder')" />
        </el-form-item>
        <el-form-item :label="tt('common.name')">
          <el-input v-model="registerForm.name" :placeholder="tt('images.registerNamePlaceholder')" />
        </el-form-item>
        <el-form-item :label="tt('images.visibleTo')">
          <el-checkbox-group v-model="registerForm.groupIds" class="check-grid">
            <el-checkbox v-for="g in s.groups" :key="g.id" :value="g.id">{{ g.name }}</el-checkbox>
          </el-checkbox-group>
        </el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="dialogs.register = false">{{ tt("common.cancel") }}</el-button>
        <el-button type="primary" @click="submitRegister">{{ tt("images.register2") }}</el-button>
      </template>
    </el-dialog>

    <!-- Re-register -->
    <el-dialog v-model="dialogs.reregister" :title="tt('images.reRegisterTitle')" width="440px" append-to-body>
      <p class="hint">{{ tt("images.reRegisterHint", { name: reregisterName }) }}</p>
      <el-input v-model="reregisterForm.name" :placeholder="tt('images.reRegisterNamePlaceholder')" />
      <template #footer>
        <el-button @click="dialogs.reregister = false">{{ tt("common.cancel") }}</el-button>
        <el-button type="primary" @click="submitReRegister">{{ tt("images.reRegister") }}</el-button>
      </template>
    </el-dialog>

    <!-- Retag -->
    <el-dialog v-model="dialogs.retag" :title="tt('images.retag')" width="460px" append-to-body>
      <el-form label-position="top">
        <el-form-item :label="tt('images.colSource')">
          <el-input v-model="retagForm.src" disabled class="mono" />
        </el-form-item>
        <el-form-item :label="tt('images.retagTarget')" required>
          <el-input v-model="retagForm.dst" placeholder="my-repo/app:v1.0" class="mono" />
        </el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="dialogs.retag = false">{{ tt("common.cancel") }}</el-button>
        <el-button type="primary" :loading="retagging" @click="submitRetag">{{ tt("common.confirm") }}</el-button>
      </template>
    </el-dialog>

    <!-- Tabbed Preset Editor -->
    <el-dialog v-model="dialogs.preset" :title="tt('images.titleEdit', { name: presetName })" width="680px" top="3vh" append-to-body>
      <p class="hint" style="margin-top: 0">{{ tt("images.presetHint") }}</p>
      <el-tabs v-model="presetTab" class="page-tabs">
        <el-tab-pane :label="tt('containers.colResources')" name="general">
          <el-form label-position="top">
            <el-form-item :label="tt('images.descPlaceholder')">
              <el-input v-model="presetForm.description" :placeholder="tt('images.descPlaceholder')" />
            </el-form-item>
            <div class="form-row-2">
              <el-form-item :label="tt('images.gpus')">
                <el-select v-model="presetForm.gpus" style="width: 100%">
                  <el-option value="" :label="tt('images.gpusUserDecides')" />
                  <el-option value="none" label="none" />
                  <el-option value="all" label="all" />
                </el-select>
              </el-form-item>
              <el-form-item :label="tt('images.restartPolicy')">
                <el-select v-model="presetForm.restartPolicy" style="width: 100%">
                  <el-option value="" :label="tt('images.gpusUserDecides')" />
                  <el-option value="unless-stopped" label="unless-stopped" />
                  <el-option value="always" label="always" />
                  <el-option value="on-failure" label="on-failure" />
                  <el-option value="no" label="no" />
                </el-select>
              </el-form-item>
            </div>
            <el-form-item :label="tt('images.envLabel')">
              <el-input v-model="presetForm.env" type="textarea" :rows="4" class="mono" spellcheck="false" />
              <div class="env-gen">
                <el-select v-model="envGenType" size="small" style="width: 220px">
                  <el-option value="random_password:16" :label="tt('images.genRandomPassword')" />
                  <el-option value="random_number:6" :label="tt('images.genRandomNumber')" />
                  <el-option value="random_string:12" :label="tt('images.genRandomString')" />
                  <el-option value="sequence:4" :label="tt('images.genSequence')" />
                </el-select>
                <el-button size="small" @click="insertEnvGen">{{ tt("images.genInsert") }}</el-button>
              </div>
              <p class="hint" style="margin: 2px 0 0">{{ tt("images.envGenHint") }}</p>
            </el-form-item>
          </el-form>
        </el-tab-pane>

        <el-tab-pane :label="tt('details.colPorts') + ' & ' + tt('nav.forwards')" name="ports">
          <el-form label-position="top">
            <el-form-item :label="tt('images.portsLabel')">
              <el-input v-model="presetForm.ports" type="textarea" :rows="2" class="mono" spellcheck="false" />
            </el-form-item>
            <div class="option-well">
              <div class="check-grid">
                <el-checkbox v-model="presetForm.forward8080">{{ tt("images.forward8080") }}</el-checkbox>
                <el-checkbox v-model="presetForm.forward8090">{{ tt("images.forward8090") }}</el-checkbox>
              </div>
            </div>
            <el-form-item :label="tt('images.loginHttpsLabel')">
              <p class="hint" style="margin: 0 0 8px">{{ tt("images.loginHttpsHint") }}</p>
              <div class="check-grid">
                <el-checkbox v-model="presetForm.requireLogin8080">{{ tt("images.requireLogin8080") }}</el-checkbox>
                <el-checkbox v-model="presetForm.https8080">{{ tt("images.https8080") }}</el-checkbox>
                <el-checkbox v-model="presetForm.requireLogin8090">{{ tt("images.requireLogin8090") }}</el-checkbox>
                <el-checkbox v-model="presetForm.https8090">{{ tt("images.https8090") }}</el-checkbox>
              </div>
            </el-form-item>
            <el-form-item :label="tt('images.novncPassword8080Label')">
              <div class="two-col">
                <el-input v-model="presetForm.novncPasswordEnv8080" placeholder="VNC_PW" />
                <el-input v-model="presetForm.novncPasswordParam8080" placeholder="password" />
              </div>
              <p class="hint" style="margin: 4px 0 0">{{ tt("images.novncPassword8080Hint") }}</p>
            </el-form-item>
            <el-form-item :label="tt('images.novncPassword8090Label')">
              <div class="two-col">
                <el-input v-model="presetForm.novncPasswordEnv8090" placeholder="JUPYTER_TOKEN" />
                <el-input v-model="presetForm.novncPasswordParam8090" placeholder="tkn" />
              </div>
              <p class="hint" style="margin: 4px 0 0">{{ tt("images.novncPassword8090Hint") }}</p>
            </el-form-item>
          </el-form>
        </el-tab-pane>

        <el-tab-pane :label="tt('nav.networks') + ' & ' + tt('nav.volumes')" name="storage">
          <el-form label-position="top">
            <div class="option-well">
              <div class="check-grid">
                <el-checkbox v-model="presetForm.mountNetdisk">{{ tt("images.presetNetdisk") }}</el-checkbox>
                <el-checkbox v-model="presetForm.mountShm">{{ tt("images.presetShm") }}</el-checkbox>
                <el-checkbox v-model="presetForm.mountSharedDisk">{{ tt("images.presetSharedDisk") }}</el-checkbox>
              </div>
            </div>
            <template v-if="poolNetworks.length">
              <el-form-item :label="tt('images.selectableNetworks')">
                <el-checkbox-group v-model="presetForm.selectableNetworks" class="check-grid">
                  <el-checkbox v-for="n in poolNetworks" :key="n.fullName || n.name" :value="n.fullName || n.name">{{ n.name }}</el-checkbox>
                </el-checkbox-group>
                <p class="hint" style="margin: 4px 0 0">{{ tt("images.selectableNetworksHint") }}</p>
              </el-form-item>
              <el-form-item :label="tt('images.defaultNetworks')">
                <el-checkbox-group v-if="presetForm.selectableNetworks.length" v-model="presetForm.networks" class="check-grid">
                  <el-checkbox v-for="val in presetForm.selectableNetworks" :key="val" :value="val">{{ networkNameOf(val) }}</el-checkbox>
                </el-checkbox-group>
                <p class="hint" style="margin: 4px 0 0">{{ tt("images.defaultNetworksHint") }}</p>
              </el-form-item>
            </template>
          </el-form>
        </el-tab-pane>

        <el-tab-pane :label="tt('images.visibleTo')" name="access">
          <el-form label-position="top">
            <el-form-item :label="tt('images.devices')">
              <el-input v-model="presetForm.devices" type="textarea" :rows="4" class="mono" spellcheck="false" />
            </el-form-item>
            <el-form-item :label="tt('images.cdiDevices')">
              <el-input v-model="presetForm.cdiDevices" type="textarea" :rows="2" class="mono" spellcheck="false" />
            </el-form-item>
            <el-form-item :label="tt('images.visibleTo')">
              <el-checkbox-group v-if="s.groups.length" v-model="presetGroupIds" class="check-grid">
                <el-checkbox v-for="g in s.groups" :key="g.id" :value="g.id">{{ g.name }}</el-checkbox>
              </el-checkbox-group>
              <span v-else class="hint">{{ tt("images.noGroupsHint") }}</span>
              <p class="hint" style="margin: 4px 0 0">{{ tt("images.visibleHint") }}</p>
            </el-form-item>
          </el-form>
        </el-tab-pane>
      </el-tabs>

      <template #footer>
        <el-button @click="dialogs.preset = false">{{ tt("common.cancel") }}</el-button>
        <el-button type="primary" :loading="presetSaving" @click="submitPreset">{{ tt("common.save") }}</el-button>
      </template>
    </el-dialog>

    <el-dialog v-model="dialogs.progress" :title="progressTitle" width="640px" top="5vh" append-to-body>
      <sse-progress :state="progress" @retry="progressRetry" @hide="dialogs.progress = false" />
    </el-dialog>
  </div>
</template>

<script>
import { ElMessage, ElMessageBox } from "element-plus";
import { api, readCSRFCookie, readSSE } from "@/api";
import { store, isAdmin, canMutate, refreshSection } from "@/store";
import { tt, errText } from "@/i18n";
import { registerJob } from "@/jobs";
import SseProgress from "@/components/SseProgress.vue";
import ActionSheet from "@/components/ActionSheet.vue";
import CreateDialog from "@/components/container/CreateDialog.vue";

const SAMPLE_DOCKERFILE = `FROM ubuntu:22.04
RUN apt-get update && apt-get install -y curl
WORKDIR /workspace
`;

const DEFAULT_NVIDIA_DEVICES = [
  "/dev/nvidia0",
  "/dev/nvidia1",
  "/dev/nvidia2",
  "/dev/nvidia3",
  "/dev/nvidiactl",
  "/dev/nvidia-uvm",
  "/dev/nvidia-uvm-tools",
];

function lines(raw) {
  return String(raw || "").split("\n").map((s) => s.trim()).filter(Boolean);
}

function parseKV(raw) {
  const out = {};
  for (const line of String(raw).split("\n")) {
    const [k, ...rest] = line.split("=");
    if (k && rest.length) out[k.trim()] = rest.join("=").trim();
  }
  return out;
}

function presetFormFrom(p = {}) {
  return {
    description: p.description || "",
    gpus: p.gpus || "",
    env: (p.env || []).join("\n"),
    ports: (p.ports || []).join("\n"),
    forward8080: !!p.forward8080,
    forward8090: !!p.forward8090,
    mountNetdisk: !!p.mountNetdisk,
    mountShm: !!p.mountShm,
    mountSharedDisk: !!p.mountSharedDisk,
    requireLogin8080: !!p.requireLogin8080,
    requireLogin8090: !!p.requireLogin8090,
    https8080: !!p.https8080,
    https8090: !!p.https8090,
    novncPasswordEnv8080: p.novncPasswordEnv8080 || "",
    novncPasswordParam8080: p.novncPasswordParam8080 || "",
    novncPasswordEnv8090: p.novncPasswordEnv8090 || "",
    novncPasswordParam8090: p.novncPasswordParam8090 || "",
    selectableNetworks: (p.selectableNetworks || []).slice(),
    networks: (p.networks || []).slice(),
    restartPolicy: p.restartPolicy || "",
    devices: (p.devices && p.devices.length ? p.devices : DEFAULT_NVIDIA_DEVICES).join("\n"),
    cdiDevices: (p.cdiDevices || []).join("\n"),
  };
}

export default {
  name: "Images",
  components: { SseProgress, ActionSheet, CreateDialog },
  data() {
    return {
      search: "",
      activeTab: "managed",
      localImages: [],
      localLoading: false,
      localError: "",
      pruning: false,
      s: store,
      presetTab: "general",
      createDialog: { visible: false, image: "" },
      dialogs: { pull: false, build: false, import: false, register: false, reregister: false, retag: false, preset: false, progress: false },
      sheet: { visible: false, row: null },
      pullForm: { sourceRef: "", name: "", groupIds: [] },
      buildForm: { tags: "", name: "", groupIds: [], buildArgs: "", dockerfile: SAMPLE_DOCKERFILE },
      registerForm: { dockerRef: "", name: "", groupIds: [] },
      reregisterForm: { imageId: 0, name: "" },
      retagForm: { src: "", dst: "" },
      retagging: false,
      presetForm: presetFormFrom(),
      envGenType: "random_password:16",
      presetGroupIds: [],
      presetImageId: 0,
      presetName: "",
      presetSaving: false,
      reregisterName: "",
      importFile: null,
      progress: { active: false, label: "", logs: "", error: "", runId: 0 },
      progressRunId: 0,
      progressTitle: "",
      progressKind: "",
      progressRetryFn: null,
    };
  },
  mounted() {
    if (this.$route.query.pull === "1" && isAdmin()) {
      this.openPull();
      this.$router.replace({ name: "images" });
    }
  },
  computed: {
    filtered() {
      const q = this.search.trim().toLowerCase();
      if (!q) return this.s.images;
      return (this.s.images).filter((r) => String(r.name || "").toLowerCase().includes(q) || String(r.displayName || "").toLowerCase().includes(q) || String(r.dockerRef || "").toLowerCase().includes(q));
    },
    filteredLocal() {
      const q = this.search.trim().toLowerCase();
      if (!q) return this.localImages;
      return this.localImages.filter((r) =>
        (r.repoTags || []).some((t) => t.toLowerCase().includes(q)) || String(r.id || "").toLowerCase().includes(q)
      );
    },
    poolNetworks() {
      return (store.networks || []).filter((n) => !n.system);
    },
    sheetItems() {
      const r = this.sheet.row;
      if (!r) return [];
      const items = [];
      if (canMutate()) items.push({ key: "launch", label: tt("action.newContainer").replace(/^\+\s*/, ""), icon: "VideoPlay" });
      if (isAdmin()) {
        if (r.isStale) items.push({ key: "reregister", label: tt("images.reRegister"), icon: "Refresh" });
        items.push(
          { key: "preset", label: tt("images.presetHint"), icon: "Setting" },
          { key: "retag", label: tt("images.retag"), icon: "Edit" },
          { key: "export", label: tt("images.exportTar"), icon: "Download" },
          { key: "delete", label: tt("common.delete"), icon: "Delete", danger: true },
        );
      }
      return items;
    },
  },
  methods: {
    async retryLoad() {
      delete store.sectionErrors.images;
      await refreshSection("images");
    },
    tt,
    isAdmin,
    canMutate,
    onTabChange(name) {
      if (name === "local" && !this.localImages.length) this.loadLocal();
    },
    async loadLocal() {
      this.localLoading = true;
      this.localError = "";
      try {
        const res = await api("/api/images/detailed");
        this.localImages = Array.isArray(res) ? res : [];
      } catch (err) {
        this.localError = errText(err);
      } finally {
        this.localLoading = false;
      }
    },
    shortId(id) {
      return String(id || "").replace(/^sha256:/, "").slice(0, 12);
    },
    primaryRef(row) {
      const tags = row?.repoTags || [];
      const valid = tags.find((t) => t && t !== "<none>:<none>");
      return valid || row?.id || "";
    },
    fmtBytes(n) {
      n = Number(n) || 0;
      if (n < 1024 * 1024) return (n / 1024).toFixed(1) + " KB";
      if (n < 1024 * 1024 * 1024) return (n / 1024 / 1024).toFixed(1) + " MB";
      return (n / 1024 / 1024 / 1024).toFixed(2) + " GB";
    },
    async pruneImages() {
      try {
        await ElMessageBox.confirm(tt("images.pruneConfirm"), tt("volumes.pruneUnused"), {
          confirmButtonText: tt("common.confirm"),
          cancelButtonText: tt("common.cancel"),
          type: "warning",
        });
      } catch { return; }
      this.pruning = true;
      try {
        const res = await api("/api/images/prune", { method: "POST" });
        ElMessage.success(tt("volumes.pruneResult", { n: res.removed || 0, size: this.fmtBytes(res.bytesFreed || 0) }));
        await this.loadLocal();
      } catch (err) {
        ElMessage.error(errText(err));
      } finally {
        this.pruning = false;
      }
    },
    openRetag(src) {
      if (!src) return;
      this.retagForm = { src, dst: src };
      this.dialogs.retag = true;
    },
    async submitRetag() {
      const dst = (this.retagForm.dst || "").trim();
      if (!dst) {
        ElMessage.warning(tt("images.tagRequired"));
        return;
      }
      this.retagging = true;
      try {
        await api("/api/images/tag", {
          method: "POST",
          body: JSON.stringify({ src: this.retagForm.src, dst }),
        });
        this.dialogs.retag = false;
        ElMessage.success(tt("common.saved"));
        if (this.activeTab === "local") await this.loadLocal();
      } catch (err) {
        ElMessage.error(errText(err));
      } finally {
        this.retagging = false;
      }
    },
    exportImage(ref) {
      if (!ref) return;
      window.open(`/api/images/save?ref=${encodeURIComponent(ref)}`, "_blank");
    },
    pushImage(ref) {
      if (!ref) return;
      const job = registerJob({ kind: "image.push", name: ref });
      this.runStream({
        kind: "push",
        title: tt("images.push"),
        label: tt("images.pushing", { name: ref }),
        url: "/api/images/push",
        body: { ref },
        signal: job.signal,
        job,
        onDone: () => {
          this.progress.logs += `[done] ${ref}\n`;
          job.done(ref);
          ElMessage.success(tt("images.pushed"));
        },
      });
    },
    runManagedCmd(cmd, row) {
      if (cmd === "retag") this.openRetag(row.dockerRef);
      else if (cmd === "push") this.pushImage(row.dockerRef);
      else if (cmd === "export") this.exportImage(row.dockerRef);
      else if (cmd === "delete") this.deleteImage(row);
    },
    launchContainer(row) {
      this.createDialog = { visible: true, image: row.name };
    },
    onRowClick(row) {
      if (!store.isMobile) return;
      this.sheet = { visible: true, row };
    },
    onSheetSelect(item) {
      const row = this.sheet.row;
      this.sheet.visible = false;
      if (!row) return;
      if (item.key === "launch") this.launchContainer(row);
      else if (item.key === "reregister") this.openReRegister(row);
      else if (item.key === "preset") this.openPreset(row);
      else if (item.key === "retag") this.openRetag(row.dockerRef);
      else if (item.key === "export") this.exportImage(row.dockerRef);
      else if (item.key === "delete") this.deleteImage(row);
    },
    presetSummary(p) {
      if (!p) return "—";
      const bits = [];
      if (p.gpus) bits.push("GPU:" + p.gpus);
      if ((p.ports || []).length) bits.push("ports:" + p.ports.join(","));
      if ((p.devices || []).length) bits.push("dev:" + p.devices.length);
      if ((p.cdiDevices || []).length) bits.push("cdi:" + p.cdiDevices.length);
      if (p.novncPasswordEnv8080) bits.push("8080:?" + (p.novncPasswordParam8080 || "password") + "=" + p.novncPasswordEnv8080);
      if (p.novncPasswordEnv8090) bits.push("8090:?" + (p.novncPasswordParam8090 || "tkn") + "=" + p.novncPasswordEnv8090);
      const loginPorts = [p.requireLogin8080 && "8080", p.requireLogin8090 && "8090"].filter(Boolean);
      if (loginPorts.length) bits.push("login:" + loginPorts.join(","));
      const httpsPorts = [p.https8080 && "8080", p.https8090 && "8090"].filter(Boolean);
      if (httpsPorts.length) bits.push("https:" + httpsPorts.join(","));
      return bits.length ? bits.join(" · ") : "—";
    },
    networkNameOf(val) {
      const n = (store.networks || []).find((x) => (x.fullName || x.name) === val);
      return n ? n.name : val;
    },
    openPull() {
      this.pullForm = { sourceRef: "", name: "", groupIds: [] };
      this.dialogs.pull = true;
    },
    openBuild() {
      this.buildForm = { tags: "", name: "", groupIds: [], buildArgs: "", dockerfile: SAMPLE_DOCKERFILE };
      this.dialogs.build = true;
    },
    openImport() {
      this.importFile = null;
      if (this.$refs.importPicker) this.$refs.importPicker.value = "";
      this.dialogs.import = true;
    },
    openRegister() {
      this.registerForm = { dockerRef: "", name: "", groupIds: [] };
      this.dialogs.register = true;
    },
    openReRegister(image) {
      let suggested = "";
      if (image.sourceRef) {
        const base = String(image.sourceRef).split("/").pop().split(":")[0];
        suggested = /^[0-9a-f]{12,}$/i.test(base) ? "" : base;
      }
      this.reregisterForm = { imageId: image.id, name: suggested };
      this.reregisterName = image.name;
      this.dialogs.reregister = true;
    },
    openPreset(image) {
      const p = image.preset || {};
      this.presetTab = "general";
      this.presetImageId = image.id;
      this.presetName = image.name;
      this.presetGroupIds = (store.groups || []).filter((g) => (image.groups || []).includes(g.name)).map((g) => g.id);
      this.presetForm = presetFormFrom(p);
      this.dialogs.preset = true;
    },
    insertEnvGen() {
      this.presetForm.env = (this.presetForm.env ? this.presetForm.env + "\n" : "") + "{{" + this.envGenType + "}}";
    },
    async submitPreset() {
      const f = this.presetForm;
      if (f.selectableNetworks.length && f.networks.some((n) => !f.selectableNetworks.includes(n))) {
        ElMessage.error(tt("images.defaultNetworkNotSelectable"));
        return;
      }
      const preset = {
        description: (f.description || "").trim(),
        gpus: (f.gpus || "").trim(),
        env: lines(f.env),
        ports: lines(f.ports),
        forward8080: f.forward8080 || undefined,
        forward8090: f.forward8090 || undefined,
        mountNetdisk: f.mountNetdisk || undefined,
        mountShm: f.mountShm || undefined,
        mountSharedDisk: f.mountSharedDisk || undefined,
        requireLogin8080: f.requireLogin8080 || undefined,
        requireLogin8090: f.requireLogin8090 || undefined,
        https8080: f.https8080 || undefined,
        https8090: f.https8090 || undefined,
        novncPasswordEnv8080: (f.novncPasswordEnv8080 || "").trim(),
        novncPasswordParam8080: (f.novncPasswordParam8080 || "").trim(),
        novncPasswordEnv8090: (f.novncPasswordEnv8090 || "").trim(),
        novncPasswordParam8090: (f.novncPasswordParam8090 || "").trim(),
        selectableNetworks: f.selectableNetworks,
        networks: f.networks,
        restartPolicy: (f.restartPolicy || "").trim(),
        devices: lines(f.devices),
        cdiDevices: lines(f.cdiDevices),
      };
      this.presetSaving = true;
      try {
        await Promise.all([
          api("/api/images/preset", { method: "POST", body: JSON.stringify({ imageId: Number(this.presetImageId), preset }) }),
          api("/api/images/groups", { method: "POST", body: JSON.stringify({ imageId: Number(this.presetImageId), groupIds: this.presetGroupIds.map(Number) }) }),
        ]);
        this.dialogs.preset = false;
        await refreshSection("images");
        ElMessage.success(tt("images.presetUpdated"));
      } catch (err) {
        ElMessage.error(errText(err));
      } finally {
        this.presetSaving = false;
      }
    },
    async deleteImage(image) {
      try {
        await ElMessageBox.confirm(tt("images.deleteConfirm"), tt("common.delete"), {
          confirmButtonText: tt("common.confirm"),
          cancelButtonText: tt("common.cancel"),
          type: "warning",
        });
      } catch { return; }
      try {
        await api("/api/images/delete", {
          method: "POST",
          body: JSON.stringify({ imageId: Number(image.id), dockerRef: image.dockerRef }),
        });
        await refreshSection("images");
        ElMessage.success(tt("images.imageDeleted"));
      } catch (err) {
        ElMessage.error(errText(err));
      }
    },
    async submitRegister() {
      const payload = {
        dockerRef: this.registerForm.dockerRef.trim(),
        name: this.registerForm.name.trim(),
        groupIds: this.registerForm.groupIds.map(Number),
      };
      if (!payload.dockerRef) {
        ElMessage.warning(tt("images.tagRequired"));
        return;
      }
      try {
        await api("/api/images/register", { method: "POST", body: JSON.stringify(payload) });
        this.dialogs.register = false;
        await refreshSection("images");
        ElMessage.success(tt("images.imageRegistered"));
      } catch (err) {
        ElMessage.error(errText(err));
      }
    },
    async submitReRegister() {
      const name = this.reregisterForm.name.trim();
      if (!name) {
        ElMessage.warning(tt("images.reRegisterNameRequired"));
        return;
      }
      try {
        await api("/api/images/reregister", {
          method: "POST",
          body: JSON.stringify({ imageId: Number(this.reregisterForm.imageId), name }),
        });
        this.dialogs.reregister = false;
        await refreshSection("images");
        ElMessage.success(tt("images.imageReRegistered"));
      } catch (err) {
        ElMessage.error(errText(err));
      }
    },
    onImportPicked(e) {
      this.importFile = e.target.files[0] || null;
    },
    submitImport() {
      if (!this.importFile) {
        ElMessage.warning(tt("images.selectTar"));
        return;
      }
      this.streamImport(this.importFile);
    },
    async runStream({ kind, title, label, url, body, signal, job, onDone, retry }) {
      if (this.progress.active) {
        job.cancel();
        ElMessage.warning(tt("images.streamBusy"));
        return;
      }
      const runId = ++this.progressRunId;
      this.progress = { active: true, label, logs: "", error: "", runId };
      this.progressTitle = title;
      this.progressKind = kind;
      this.progressRetryFn = retry || null;
      this.dialogs.progress = true;
      try {
        const headers = { Accept: "text/event-stream", "X-CSRF-Token": readCSRFCookie() || store.csrfToken || "" };
        if (body !== undefined && !(body instanceof File)) headers["Content-Type"] = "application/json";
        const res = await fetch(url, {
          method: "POST",
          credentials: "same-origin",
          headers,
          body: body === undefined ? undefined : body instanceof File ? body : JSON.stringify(body),
          signal,
        });
        if (!res.ok) {
          const data = await res.json().catch(() => ({}));
          this.progress.error = data.error || tt("create.requestFailed", { status: res.status });
          this.progress.active = false;
          job.error(this.progress.error);
          ElMessage.error(this.progress.error);
          return;
        }
        await readSSE(res, (event, data) => {
          if (event === "progress") {
            const line = data.message || "";
            this.progress.logs += line + "\n";
            job.log(line);
          } else if (event === "error") {
            this.progress.error = data.message || tt("images.pullFailed");
            this.progress.logs += `[error] ${this.progress.error}\n`;
            this.progress.active = false;
            job.error(this.progress.error);
            ElMessage.error(this.progress.error);
          } else if (event === "done") {
            this.progress.active = false;
            if (onDone) onDone(data);
            refreshSection("images");
            setTimeout(() => {
              if (this.progress.runId === runId) this.dialogs.progress = false;
            }, 800);
          } else if (event === "cancelled") {
            this.progress.active = false;
            this.progress.logs += `[cancelled] ${data.message || ""}\n`;
            job.cancel();
          }
        });
      } catch (err) {
        this.progress.active = false;
        if (job.signal.aborted) {
          this.progress.error = tt("create.cancelled");
          job.cancel();
        } else {
          this.progress.error = err.message;
          job.error(err.message);
        }
        this.progress.logs += `[error] ${this.progress.error}\n`;
        ElMessage.error(this.progress.error);
      }
    },
    progressRetry() {
      if (this.progressRetryFn) this.progressRetryFn();
      else this.dialogs.progress = false;
    },
    submitPull() {
      const payload = {
        sourceRef: this.pullForm.sourceRef.trim(),
        name: this.pullForm.name.trim(),
        groupIds: this.pullForm.groupIds.map(Number),
      };
      if (!payload.sourceRef) {
        ElMessage.warning(tt("images.refRequired"));
        return;
      }
      this.dialogs.pull = false;
      const job = registerJob({ kind: "image.pull", name: payload.sourceRef });
      this.runStream({
        kind: "pull",
        title: tt("images.pullTitle"),
        label: tt("images.pulling", { name: payload.sourceRef }),
        url: "/api/images/pull/stream",
        body: payload,
        signal: job.signal,
        job,
        onDone: (data) => {
          this.progress.logs += `[done] ${tt("images.publishedAs", { ref: data.dockerRef })}\n`;
          job.done(tt("images.publishedAs", { ref: data.dockerRef }));
          ElMessage.success(tt("images.imagePulled"));
        },
        retry: () => this.openPull(),
      });
    },
    submitBuild() {
      const payload = {
        tags: String(this.buildForm.tags || "").split(",").map((s) => s.trim()).filter(Boolean),
        name: (this.buildForm.name || "").trim(),
        groupIds: this.buildForm.groupIds.map(Number),
        buildArgs: parseKV(this.buildForm.buildArgs || ""),
        dockerfile: this.buildForm.dockerfile,
      };
      if (payload.tags.length === 0 || !payload.dockerfile) {
        ElMessage.warning(tt("images.tagsRequired"));
        return;
      }
      this.dialogs.build = false;
      const name = payload.tags.join(", ");
      const job = registerJob({ kind: "image.build", name });
      this.runStream({
        kind: "build",
        title: tt("images.buildTitle2"),
        label: tt("images.building", { name }),
        url: "/api/images/build/stream",
        body: payload,
        signal: job.signal,
        job,
        onDone: (data) => {
          const tagList = (data.tags || []).join(", ");
          this.progress.logs += `[done] ${tt("images.built", { tags: tagList })}\n`;
          job.done(tt("images.built", { tags: tagList }));
          ElMessage.success(tt("images.imageBuilt"));
        },
        retry: () => this.openBuild(),
      });
    },
    streamImport(file) {
      this.dialogs.import = false;
      const job = registerJob({ kind: "image.import", name: file.name });
      this.runStream({
        kind: "import",
        title: tt("images.importTitle2"),
        label: tt("images.importing"),
        url: "/api/images/import",
        body: file,
        signal: job.signal,
        job,
        onDone: () => {
          this.progress.logs += `[done] ${tt("images.imageLoaded")}\n`;
          job.done(tt("images.imageLoaded"));
          ElMessage.success(tt("images.imageImported"));
        },
      });
    },
  },
};
</script>

<style scoped>
.inline-tabs :deep(.el-tabs__header) { margin: 0; }
.inline-tabs :deep(.el-tabs__nav-wrap::after) { display: none; }
.tag-list { display: flex; flex-wrap: wrap; gap: 4px; margin-bottom: 2px; }
.form-row-2 { display: grid; grid-template-columns: repeat(2, minmax(0, 1fr)); gap: 0 12px; }
@media (max-width: 640px) { .form-row-2 { grid-template-columns: 1fr; } }
.img-actions { display: flex; align-items: center; gap: 6px; }
.check-grid { display: flex; flex-wrap: wrap; gap: 8px 16px; }
.option-well { background: var(--surface-subtle); border: 1px solid var(--line); border-radius: var(--radius-ctrl); padding: 12px 14px; margin-bottom: 14px; }
.env-gen { display: flex; gap: 8px; align-items: center; margin: 8px 0 4px; }
.two-col { display: flex; gap: 8px; width: 100%; }
.import-file-row { display: flex; align-items: center; gap: 10px; }
.import-file-name { color: var(--muted); font-size: 13px; min-width: 0; }
</style>
