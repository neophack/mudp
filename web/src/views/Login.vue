<template>
  <section class="auth-wrap">
    <div class="auth-hero">
      <div class="hero-bg" aria-hidden="true"><span class="g1"></span><span class="g2"></span><span class="g3"></span><span class="g4"></span></div>
      <div class="login-brand">
        <div class="app-icon" aria-hidden="true">
          <img src="/mudp.png" alt="" draggable="false" />
        </div>
        <div class="app-name">{{ s.siteName || "MUDP" }}</div>
        <div class="app-tagline">{{ tt("login.brandSubtitle") }}</div>
        <div class="hero-feats">
          <span v-for="i in 4" :key="i">{{ tt("login.feature" + i) }}</span>
        </div>
      </div>
    </div>

    <div class="auth-pane">
      <form class="auth-card" @submit.prevent="submit">
        <div class="auth-head">
          <h1>{{ tt("login.title") }}</h1>
          <p class="auth-sub">{{ s.siteName || "MUDP" }}</p>
        </div>

        <div class="field-group">
          <label class="field-label" for="login-user">{{ tt("login.username") }}</label>
          <el-input
            id="login-user"
            v-model="form.username"
            name="username"
            :placeholder="tt('login.username')"
            autocomplete="username"
          />
        </div>

        <div class="field-group">
          <label class="field-label" for="login-pass">{{ tt("login.password") }}</label>
          <el-input
            id="login-pass"
            v-model="form.password"
            name="password"
            type="password"
            show-password
            :placeholder="tt('login.password')"
            autocomplete="current-password"
          />
        </div>

        <div class="field-group">
          <label class="field-label" for="login-captcha">{{ tt("login.captcha") }}</label>
          <div class="captcha-row">
            <el-input
              id="login-captcha"
              v-model="form.captcha"
              name="captcha"
              :placeholder="tt('login.captcha')"
              autocomplete="off"
              maxlength="5"
            />
            <button type="button" class="captcha-img" :title="tt('login.captchaRefresh')" @click="loadCaptcha">
              <img v-if="captchaUrl" :src="captchaUrl" alt="captcha" draggable="false" />
              <span v-else class="captcha-loading"></span>
            </button>
          </div>
        </div>

        <el-button type="primary" native-type="submit" :loading="busy" class="auth-submit">{{ tt("login.signIn") }}</el-button>

        <template v-if="feishuOn">
          <div class="login-divider"><span>{{ tt("login.or") }}</span></div>
          <el-button class="login-feishu" @click="feishuLogin">{{ tt("login.feishu") }}</el-button>
        </template>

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
import { tt, setLanguage } from "@/i18n";
import { initI18n, getCurrentLanguage, SUPPORTED_LANGS } from "@/lib/i18n.js";
import { detectClientIP } from "@/lib/publicip.js";
import { resolveNextRedirect } from "@/lib/common.js";
import { afterLogin } from "@/boot";

const PUBLIC_IP_COOKIE = "mudp_pubip";
const PUBLIC_IP_COOKIE_TTL_MIN = 30;

function readPublicIPCookie() {
  const prefix = PUBLIC_IP_COOKIE + "=";
  for (const part of document.cookie.split(";")) {
    const trimmed = part.trim();
    if (trimmed.startsWith(prefix)) {
      try { return decodeURIComponent(trimmed.slice(prefix.length)); }
      catch { return ""; }
    }
  }
  return "";
}

async function probePublicIPCookie() {
  let ip = "";
  try {
    const { public: ips } = await detectClientIP(2500);
    if (ips.length) ip = ips[0];
  } catch { /* WebRTC unavailable or STUN blocked */ }
  if (ip) {
    document.cookie =
      `${PUBLIC_IP_COOKIE}=${encodeURIComponent(ip)}` +
      `; max-age=${PUBLIC_IP_COOKIE_TTL_MIN * 60}` +
      `; path=/; SameSite=Lax`;
  }
}

async function trackLoginView() {
  try {
    const cfg = await api("/api/security/config");
    if (cfg.collectClient !== true) return;
    const hints = collectDeviceHints();
    let ip = readPublicIPCookie();
    if (!ip) {
      try {
        const { public: ips } = await detectClientIP(2500);
        if (ips.length) ip = ips[0];
      } catch { /* ignore */ }
    }
    if (ip) hints.publicIP = ip;
    sendHints(hints);
  } catch { /* best-effort */ }
}

function sendHints(hints) {
  if (navigator.sendBeacon) {
    const ok = navigator.sendBeacon(
      "/api/login/track",
      new Blob([JSON.stringify(hints)], { type: "application/json" })
    );
    if (ok) return;
  }
  api("/api/login/track", { method: "POST", body: JSON.stringify(hints) }).catch(() => {});
}

function collectDeviceHints() {
  const hints = {};
  try { hints.timezone = Intl.DateTimeFormat().resolvedOptions().timeZone || ""; } catch { /* ignore */ }
  try { hints.language = navigator.language || ""; } catch { /* ignore */ }
  try { hints.screen = `${window.screen.width}x${window.screen.height}`; } catch { /* ignore */ }
  try { hints.platform = navigator.platform || (navigator.userAgentData && navigator.userAgentData.platform) || ""; } catch { /* ignore */ }
  try { hints.cpuCore = navigator.hardwareConcurrency || 0; } catch { /* ignore */ }
  try { hints.memoryGB = navigator.deviceMemory || 0; } catch { /* ignore */ }
  try { hints.touch = navigator.maxTouchPoints > 0 || "ontouchstart" in window; } catch { hints.touch = false; }
  try { hints.dnt = navigator.doNotTrack === "1" || navigator.doNotTrack === "yes"; } catch { hints.dnt = false; }
  return hints;
}

export default {
  name: "Login",
  data() {
    return {
      s: store,
      form: { username: "", password: "", captcha: "" },
      captchaId: "",
      captchaUrl: "",
      feishuOn: false,
      busy: false,
      currentLang: getCurrentLanguage(),
      langs: SUPPORTED_LANGS,
    };
  },
  beforeUnmount() {
    if (this.captchaUrl) URL.revokeObjectURL(this.captchaUrl);
  },
  async created() {
    initI18n(localStorage.getItem("mudp_language"), null);
    this.currentLang = getCurrentLanguage();
    probePublicIPCookie();
    this.loadCaptcha();
    try {
      this.feishuOn = (await api("/api/feishu/config")).enabled;
      store.feishu = this.feishuOn;
    } catch { /* best-effort */ }
    const feishuError = new URLSearchParams(location.search).get("feishu_error");
    if (feishuError === "capacity") ElMessage.error(tt("login.feishuCapacityFull"));
    else if (feishuError === "company") ElMessage.error(tt("login.feishuCompanyNotAllowed"));
    trackLoginView();
  },
  methods: {
    tt,
    async loadCaptcha() {
      try {
        const res = await fetch("/api/captcha", { cache: "no-store" });
        if (!res.ok) throw new Error("captcha unavailable");
        const blob = await res.blob();
        this.captchaId = res.headers.get("X-Mudp-Captcha-Id") || "";
        if (this.captchaUrl) URL.revokeObjectURL(this.captchaUrl);
        this.captchaUrl = URL.createObjectURL(blob);
        this.form.captcha = "";
      } catch { /* keep the previous image */ }
    },
    switchLang(lang) {
      localStorage.setItem("mudp_language", lang);
      setLanguage(lang);
      this.currentLang = getCurrentLanguage();
    },
    feishuLogin() {
      window.location.href = "/api/feishu/login";
    },
    async submit() {
      if (this.busy) return;
      if (!this.form.username.trim() || !this.form.password) {
        ElMessage.warning(tt("login.badCredentials"));
        return;
      }
      this.busy = true;
      try {
        const login = await api("/api/login", { method: "POST", body: JSON.stringify({ ...this.form, captchaId: this.captchaId }) });
        const dest = await afterLogin(login.user || login, login.csrfToken || "");
        if (dest === "pending") return this.$router.push("/pending");
        const next = new URLSearchParams(location.search).get("next");
        const target = resolveNextRedirect(next, location.origin);
        if (target) {
          window.location.href = target;
          return;
        }
        this.$router.push("/dashboard");
      } catch (err) {
        this.loadCaptcha();
        const known = { "incorrect captcha": "login.captchaError", "invalid username or password": "login.badCredentials" };
        ElMessage.error(known[err.message] ? tt(known[err.message]) : err.message);
      } finally {
        this.busy = false;
      }
    },
  },
};
</script>

<style scoped>
.auth-head { text-align: center; margin-bottom: 6px; }
.auth-sub { margin: 4px 0 0; font-size: 13px; color: var(--muted); }
.field-group { display: flex; flex-direction: column; gap: 6px; }
.field-group .field-label { margin-bottom: 0; }
.login-divider { display: flex; align-items: center; gap: 12px; color: var(--muted); font-size: 12px; margin: 2px 0; }
.login-divider::before, .login-divider::after { content: ""; flex: 1; height: 1px; background: var(--line); }
</style>
