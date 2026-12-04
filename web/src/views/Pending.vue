<template>
  <section class="pending-wrap">
    <div class="pending-card card">
      <div class="pending-icon"></div>
      <el-tag size="small" type="warning" class="pending-badge">{{ tt("users.rolePending") }}</el-tag>
      <h1>{{ tt("pending.title") }}</h1>
      <p>
        {{ tt("pending.greeting", { name: name }) }}<br />
        {{ tt("pending.hint") }}
      </p>
      <div class="pending-actions">
        <el-button type="primary" plain @click="recheck">{{ tt("action.refresh") }}</el-button>
        <el-button class="ghost-btn" @click="logout">{{ tt("user.logout") }}</el-button>
      </div>
    </div>
  </section>
</template>

<script>
import { api } from "@/api";
import { store, displayName, resetSession } from "@/store";
import { stopJobsPolling } from "@/jobs";
import { tt } from "@/i18n";

export default {
  name: "Pending",
  computed: {
    name() {
      return displayName(store.me);
    },
  },
  methods: {
    tt,
    recheck() {
      window.location.reload();
    },
    async logout() {
      await api("/api/logout", { method: "POST" }).catch(() => {});
      stopJobsPolling();
      resetSession();
      this.$router.push("/login");
    },
  },
};
</script>

<style scoped>
.pending-badge { margin-top: 14px; }
.pending-actions { display: flex; gap: 10px; justify-content: center; flex-wrap: wrap; }
</style>
