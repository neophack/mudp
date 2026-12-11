<template>
  <section class="auth-wrap">
    <div class="auth-hero">
      <div class="hero-bg" aria-hidden="true"><span class="g1"></span><span class="g2"></span><span class="g3"></span><span class="g4"></span></div>
      <div class="login-brand">
        <div class="app-icon" aria-hidden="true">
          <img src="/mudp.png" alt="" draggable="false" />
        </div>
        <div class="app-name">MUDP</div>
        <div class="app-tagline">{{ tt("setup.welcome") }}</div>
        <div class="hero-feats">
          <span v-for="i in 4" :key="i">{{ tt("login.feature" + i) }}</span>
        </div>
      </div>
    </div>

    <div class="auth-pane">
      <form class="auth-card" @submit.prevent="submit">
        <div class="auth-head">
          <h1>{{ tt("setup.title") }}</h1>
        </div>

        <div class="setup-section">
          <div class="setup-section-title">{{ tt("users.roleAdminBadge") }}</div>
          <div class="field-group">
            <label class="field-label" for="setup-user">{{ tt("setup.adminUsername") }}</label>
            <el-input id="setup-user" v-model="form.adminUsername" name="adminUsername" placeholder="admin" autocomplete="username" />
          </div>
          <div class="field-group">
            <label class="field-label" for="setup-pass">{{ tt("setup.adminPassword") }}</label>
            <el-input id="setup-pass" v-model="form.adminPassword" name="adminPassword" type="password" show-password :placeholder="tt('setup.adminPwPlaceholder')" autocomplete="new-password" />
          </div>
        </div>

        <div class="setup-section">
          <div class="setup-section-title">{{ tt("settings.siteSettings") }}</div>
          <div class="field-group">
            <label class="field-label" for="setup-site">{{ tt("setup.siteName") }} <span class="hint">{{ tt("setup.siteNameOptional") }}</span></label>
            <el-input id="setup-site" v-model="form.siteName" name="siteName" :placeholder="tt('setup.siteNamePlaceholder')" />
          </div>
          <div class="field-group">
            <label class="field-label" for="setup-path">{{ tt("setup.usersPath") }} <span class="hint">{{ tt("setup.siteNameOptional") }}</span></label>
            <el-input id="setup-path" v-model="form.usersGroupNetdiskPath" name="usersGroupNetdiskPath" :placeholder="tt('setup.usersPathPlaceholder')" />
            <p class="hint" style="margin: 2px 0 0">{{ tt("setup.usersPathHint") }}</p>
          </div>
        </div>

        <el-button type="primary" native-type="submit" :loading="busy" class="auth-submit">{{ tt("setup.complete") }}</el-button>

        <div class="login-lang">
          <button
            v-for="l in langs"
            :key="l"
            type="button"
            class="lang-btn"
            :class="{ active: l === currentLang }"
            @click="switchLang(l)"
          >{{ l === "zh_CN" ? "中文" : "English" }}</button>
        </div>
      </form>
    </div>
  </section>
</template>

<script>
import { ElMessage } from "element-plus";
import { api } from "@/api";
import { store } from "@/store";
import { tt, setLanguage, errText } from "@/i18n";
import { getCurrentLanguage, SUPPORTED_LANGS } from "@/lib/i18n.js";

export default {
  name: "Setup",
  data() {
    return {
      form: {
        adminUsername: "admin",
        adminPassword: "",
        siteName: "",
        usersGroupNetdiskPath: "",
      },
      busy: false,
      currentLang: getCurrentLanguage(),
      langs: SUPPORTED_LANGS,
    };
  },
  methods: {
    tt,
    switchLang(lang) {
      localStorage.setItem("mudp_language", lang);
      setLanguage(lang);
      this.currentLang = getCurrentLanguage();
    },
    async submit() {
      if (this.busy) return;
      if (!this.form.adminUsername.trim() || !this.form.adminPassword) {
        ElMessage.warning(tt("setup.credentialsRequired"));
        return;
      }
      this.busy = true;
      try {
        await api("/api/setup/init", { method: "POST", body: JSON.stringify(this.form) });
        store.setupNeeded = false;
        ElMessage.success(tt("setup.completeToast"));
        this.$router.push("/login");
      } catch (err) {
        ElMessage.error(errText(err));
      } finally {
        this.busy = false;
      }
    },
  },
};
</script>

<style scoped>
.auth-head { text-align: center; margin-bottom: 2px; }
.setup-section { display: flex; flex-direction: column; gap: 12px; padding: 14px 16px; background: var(--surface-subtle); border: 1px solid var(--line); border-radius: var(--radius-card); }
.setup-section-title { font-size: 11.5px; font-weight: 700; text-transform: uppercase; letter-spacing: 0.05em; color: var(--muted); margin-bottom: -2px; }
.field-group { display: flex; flex-direction: column; gap: 6px; }
.field-group .field-label { margin-bottom: 0; }
</style>
