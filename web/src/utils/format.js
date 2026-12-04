// Shared display-formatting utilities used across multiple views so formatting
// rules (units, flags, CSV quoting, elapsed timers) stay consistent everywhere.

export function fmtMB(mb) {
  const v = Number(mb) || 0;
  if (v <= 0) return "0 MB";
  if (v < 1024) return `${Math.round(v)} MB`;
  return `${(v / 1024).toFixed(1)} GB`;
}

export function countryCodeFlag(code) {
  if (!code || code.length !== 2) return "🌐";
  const A = 0x1f1e6;
  const base = "A".charCodeAt(0);
  const cc = code.toUpperCase();
  return String.fromCodePoint(A + cc.charCodeAt(0) - base, A + cc.charCodeAt(1) - base);
}

export function csvCell(v) {
  const s = String(v ?? "");
  return /[",\n\r]/.test(s) ? '"' + s.replace(/"/g, '""') + '"' : s;
}

export function formatElapsed(startedAt, now = Date.now()) {
  const ts = typeof startedAt === "number" ? startedAt : Date.parse(startedAt);
  if (!Number.isFinite(ts)) return "0s";
  const totalSeconds = Math.max(0, Math.floor((now - ts) / 1000));
  if (totalSeconds < 60) return `${totalSeconds}s`;
  const minutes = Math.floor(totalSeconds / 60);
  if (minutes < 60) return `${minutes}m ${totalSeconds % 60}s`;
  return `${Math.floor(minutes / 60)}h ${minutes % 60}m`;
}
