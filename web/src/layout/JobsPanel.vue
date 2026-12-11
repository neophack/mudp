<template>
  <el-dialog :model-value="visible" :title="tt('jobs.title')" width="560px" append-to-body @update:model-value="$emit('update:visible', $event)">
    <empty-state v-if="!jobs.length" icon="jobs" :title="tt('jobs.noJobs')" />
    <div v-else class="job-list">
      <div v-for="job in sortedJobs" :key="job.id" class="job-item" :class="job.active ? 'job-active' : 'job-inactive'">
        <div class="job-icon"><v-icon :name="job.kind" /></div>
        <div class="job-body">
          <div class="job-headline">
            <span class="job-name" :title="job.name">{{ job.name }}</span>
            <el-tag size="small" :type="statusTag(job.status)">{{ statusText(job.status) }}</el-tag>
          </div>
          <div class="job-meta">
            <span class="job-kind">{{ kindLabel(job.kind) }}</span>
            <span class="job-time tabular">{{ elapsed(job.startedAt) }}</span>
          </div>
          <div class="job-message hint" :title="job.message">{{ job.message || "—" }}</div>
          <el-progress v-if="job.active && typeof job.progress === 'number' && job.total > 0" :percentage="Math.min(100, job.progress)" :stroke-width="4" :show-text="false" style="margin-top: 6px" />
        </div>
        <div class="job-actions">
          <el-button v-if="!job.active" link class="danger-text" icon="Delete" :title="tt('jobs.removeTitle')" @click="removeJob(job.id)" />
          <el-button v-else-if="job.cancellable !== false" link class="warn-text" :title="tt('jobs.stopTitle')" @click="cancelJob(job.id)">{{ tt("jobs.stop") }}</el-button>
        </div>
      </div>
    </div>
    <template #footer>
      <el-button @click="$emit('update:visible', false)">{{ tt("common.close") }}</el-button>
      <el-button v-if="jobs.some((j) => !j.active)" @click="clearCompletedJobs">{{ tt("jobs.clearCompleted") }}</el-button>
    </template>
  </el-dialog>
</template>

<script>
import { store } from "@/store";
import { tt } from "@/i18n";
import { cancelJob, removeJob, clearCompletedJobs, KIND_LABEL } from "@/jobs";
import { formatElapsed } from "@/utils/format";
import VIcon from "@/components/VIcon.vue";
import EmptyState from "@/components/ui/EmptyState.vue";

const STATUS_KEY = {
  running: "jobs.msgRunning",
  done: "jobs.msgCompleted",
  error: "jobs.msgFailed",
  cancelled: "jobs.msgCancelled",
};

export default {
  name: "JobsPanel",
  components: { VIcon, EmptyState },
  props: {
    visible: { type: Boolean, default: false },
  },
  data() {
    return { now: Date.now() };
  },
  computed: {
    jobs() {
      return store.jobs || [];
    },
    sortedJobs() {
      return this.jobs.slice().sort((a, b) => b.startedAt - a.startedAt);
    },
  },
  watch: {
    visible(open) {
      this.syncTicker(open);
    },
  },
  beforeUnmount() {
    this.syncTicker(false);
  },
  methods: {
    tt,
    cancelJob,
    removeJob,
    clearCompletedJobs,
    syncTicker(open) {
      if (this._tick) {
        clearInterval(this._tick);
        this._tick = null;
      }
      if (open) {
        this.now = Date.now();
        this._tick = setInterval(() => { this.now = Date.now(); }, 1000);
      }
    },
    kindLabel(kind) {
      const key = KIND_LABEL[kind];
      return key ? tt(key) : kind;
    },
    statusTag(status) {
      return status === "running" ? "warning" : status === "done" ? "success" : status === "error" ? "danger" : "info";
    },
    statusText(status) {
      const key = STATUS_KEY[status];
      return key ? tt(key) : status[0].toUpperCase() + status.slice(1);
    },
    elapsed(startedAt) {
      return formatElapsed(startedAt, this.now);
    },
  },
};
</script>
