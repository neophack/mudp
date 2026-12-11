package server

import (
	"bufio"
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha1"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log"
	"net"
	"net/http"
	"net/url"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/go-chi/chi/v5"
	chimw "github.com/go-chi/chi/v5/middleware"

	"mudp/internal/auth"
	"mudp/internal/config"
	"mudp/internal/dockerx"
	"mudp/internal/httpx"
	"mudp/internal/mcp"
	"mudp/internal/middleware"
	"mudp/internal/portfwd"
	"mudp/internal/store"
	"mudp/internal/version"
	"mudp/web"
)

type App struct {
	cfg          config.Config
	db           *store.DB
	docker       *dockerx.Client
	auth         auth.Signer
	mcpHub       *mcp.SSEHub
	lastSnapshot time.Time
	snapshotMu   sync.Mutex
	cacheMu      sync.RWMutex
	refreshMu    sync.Mutex
	// refreshInFlight/refreshPending coalesce background cache refreshes: a
	// burst of mutations (batch create, batch start) collapses into at most
	// one follow-up sweep instead of one full Docker scan per endpoint call.
	refreshInFlight  atomic.Bool
	refreshPending   atomic.Bool
	cachedSystem     dockerx.SystemInfo
	cachedContainers []dockerx.Container
	// cachedBasis holds the host-wide image/volume/network lists from the same
	// sweep, so a non-admin dashboard can derive its per-user scoped counts
	// in memory instead of re-querying Docker on every poll.
	cachedBasis dockerx.ScopeBasis
	cacheAt     time.Time
	registryMu  sync.Mutex
	setupMu     sync.Mutex
	// taskSnapMu/… cache the chunked-upload slice of /api/tasks (see tasks.go).
	taskSnapMu       sync.Mutex
	taskSnapAt       time.Time
	taskSnapCache    []ActiveTask
	backupJobs       *BackupJobRegistry
	activeTasks      *ActiveTaskRegistry
	chunkUploads     *ChunkUploadRegistry
	dirSizeMu        sync.Mutex
	dirSizeCache     map[string]dirSizeEntry
	dirSizeRunning   map[string]bool
	dirSizeSemaphore chan struct{}
	// remoteMCP is the optional second listener that publishes only the MCP
	// endpoints on loopback for a Cloudflare tunnel. See mcp_remote.go.
	remoteMCP remoteMCPState
	// forward relays host ports to container addresses for the networks an
	// administrator marked as needing it, where Docker's own publishing does not
	// work. See portforward.go.
	forward *portfwd.Manager
	// trusted holds the parsed TrustedProxies set so handlers (not just the
	// rate limiter) can resolve the real client IP, including behind a CDN via
	// CF-Connecting-IP / True-Client-IP / X-Real-IP. Set in Routes().
	trusted *middleware.TrustedProxies
	// geoCache / geoCacheMu back the IP→location lookup used by the security
	// monitor. The cache is lazily allocated on first lookup.
	geoCacheMu sync.Mutex
	geoCache   map[string]geoCacheEntry
	// secSettingsMu guards secSettings, the cached security-monitor config read
	// from the DB. Refreshed whenever an admin saves it, so every login reads a
	// single map lookup instead of hitting the DB.
	secSettingsMu sync.RWMutex
	secSettings   store.SecuritySettings
	secLoaded     bool
	// updateMu guards the cached GitHub latest-release lookup served by
	// /api/update/check (see update.go).
	updateMu    sync.Mutex
	updateCache *updateCheckResponse
	updateAt    time.Time
	// processProbe resolves a container's PID→command map for the process
	// watcher (see processes.go). An App field so the watcher logic can be
	// tested without a Docker daemon.
	processProbe func(ctx context.Context, containerID string) (map[string]string, error)
	// procCacheMu/procCache back a short-TTL snapshot of /api/processes, so
	// the page's polling doesn't re-run `docker top` on every running
	// container for every connected client (see processes.go).
	procCacheMu sync.Mutex
	procCache   map[string]procCacheEntry
	// captchas backs the login GIF challenge: id → answer, single-use with a
	// short TTL (see captcha.go).
	captchas *captchaStore
	// restartPrepare releases the HTTP listener so the upgrade flow
	// (selfupgrade.go) can hand the port to the replacement process. Wired by
	// cmd/mudp/main.go.
	restartPrepare func()
	// upgradeMu/upgradePhase/… track the one-click self-upgrade in flight.
	upgradeMu    sync.Mutex
	upgradePhase string
	upgradeMsg   string
	upgradeFrom  string
	upgradeTo    string
	// upgradeRead/Total feed the download progress bar (total 0 = unknown).
	upgradeRead  int64
	upgradeTotal int64
}

type dirSizeEntry struct {
	bytes   int64
	updated time.Time
}

type contextKey string

const userKey contextKey = "user"

// maxWSFrameSize caps the payload of a single WebSocket frame to prevent a
// malicious client from asking the server to allocate arbitrary memory.
const maxWSFrameSize = 1 << 20 // 1 MiB

func New(cfg config.Config, db *store.DB) (*App, error) {
	dc, err := dockerx.NewWithHost(cfg.DockerHost)
	if err != nil {
		return nil, err
	}
	app := &App{
		cfg: cfg, db: db, docker: dc, auth: auth.New(cfg.SessionSecret),
		mcpHub:           mcp.NewSSEHub(),
		backupJobs:       NewBackupJobRegistry(),
		activeTasks:      NewActiveTaskRegistry(),
		chunkUploads:     NewChunkUploadRegistry(),
		captchas:         newCaptchaStore(),
		dirSizeCache:     make(map[string]dirSizeEntry),
		dirSizeRunning:   make(map[string]bool),
		dirSizeSemaphore: make(chan struct{}, 1),
		forward:          portfwd.NewManager(),
	}
	app.processProbe = app.defaultProcessProbe
	// Install the login gate used by RequireLogin forwards. Done here (rather
	// than in Routes) so the gate is in place for the boot-time reconcile and
	// any sync before the first request. The gate re-reads auth config on every
	// connection, so changes take effect without re-installing.
	app.forward.SetAuthGate(app.newForwardAuthGate())
	// Install the self-signed certificate used by HTTPS-terminated forwards
	// (see store.ImagePreset.HTTPS8080/HTTPS8090), same rationale as the auth
	// gate above: in place before the boot-time reconcile runs.
	app.setupForwardTLS()
	// Reflect any operator-configured IP-detection Worker into the CSP so the
	// browser probe is allowed to call it. Re-synced after every settings save.
	app.syncIPWorkerCSP()
	return app, nil
}

// syncIPWorkerCSP publishes the configured worker origin (if any) into the
// middleware's connect-src allowlist. Safe to call repeatedly; an empty or
// non-https URL clears the entry so CSP tightens back to the baseline.
func (a *App) syncIPWorkerCSP() {
	middleware.SetIPWorkerOrigin(a.securitySettings().IPWorkerURL)
}

// Close releases resources held by the app, such as the Docker client, the
// external MCP listener, and the port forwarder.
func (a *App) Close() error {
	a.StopRemoteMCP()
	a.forward.Close()
	if a.docker == nil {
		return nil
	}
	return a.docker.Close()
}

func (a *App) healthz(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"status": "healthy"})
}

func (a *App) readyz(w http.ResponseWriter, r *http.Request) {
	if err := a.docker.DockerPing(r.Context()); err != nil {
		writeErr(w, http.StatusServiceUnavailable, "docker unavailable")
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ready"})
}

func (a *App) metrics(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/plain; version=0.0.4; charset=utf-8")
	var ms runtime.MemStats
	runtime.ReadMemStats(&ms)
	fmt.Fprintf(w, "# HELP mudp_go_goroutines Number of running goroutines.\n")
	fmt.Fprintf(w, "# TYPE mudp_go_goroutines gauge\n")
	fmt.Fprintf(w, "mudp_go_goroutines %d\n", runtime.NumGoroutine())
	fmt.Fprintf(w, "# HELP mudp_go_memory_bytes_alloc_total Total allocated bytes.\n")
	fmt.Fprintf(w, "# TYPE mudp_go_memory_bytes_alloc_total counter\n")
	fmt.Fprintf(w, "mudp_go_memory_bytes_alloc_total %d\n", ms.TotalAlloc)
	fmt.Fprintf(w, "# HELP mudp_go_memory_bytes_heap_inuse In-use heap bytes.\n")
	fmt.Fprintf(w, "# TYPE mudp_go_memory_bytes_heap_inuse gauge\n")
	fmt.Fprintf(w, "mudp_go_memory_bytes_heap_inuse %d\n", ms.HeapInuse)
}

func (a *App) Routes() http.Handler {
	r := chi.NewRouter()
	r.Use(a.recoverPanic)
	// Inside recoverPanic: panics unwind past this middleware (recorded by
	// recoverPanic itself), while handler-written 5xx responses are recorded
	// here — both land in the aggregated error monitor (errmon.go).
	r.Use(a.recordErrors)
	r.Use(middleware.RequestLogger)
	// Compress the text-heavy responses: the console bundle is ~1.4MB of JS
	// plus JSON APIs, all ~3x smaller over the wire. SSE streams and binary
	// downloads are untouched (their content types are not in the list, and
	// hijacked WebSocket connections never reach the wrapper).
	r.Use(chimw.Compress(5, "text/html", "text/css", "text/javascript", "application/javascript", "application/json", "image/svg+xml"))

	// Rate limiting keys on the client address. Behind a reverse proxy every
	// request would otherwise share the proxy's address and one busy client
	// could 429 everyone else — so the forwarding header is honoured, but only
	// from peers the operator explicitly declared as proxies.
	trusted, err := middleware.ParseTrustedProxies(a.cfg.TrustedProxies)
	if err != nil {
		log.Printf("WARNING: ignoring MUDP_TRUSTED_PROXIES: %v", err)
		trusted, _ = middleware.ParseTrustedProxies("")
	}
	// The same trust set gates HSTS: X-Forwarded-Proto is only believed when
	// the request arrived from one of these peers, so a direct client cannot
	// pin a plaintext host by forging the header (docs/SECURITY-AUDIT.md L-5).
	r.Use(middleware.SecurityHeaders(trusted))
	apiRateLimiter := middleware.DefaultAPIRateLimiter().TrustProxies(trusted)
	loginRateLimiter := middleware.StrictRateLimiter().TrustProxies(trusted)
	// Remember the proxy set so handlers can resolve the real client IP
	// (including CDN headers) for the security monitor.
	a.trusted = trusted
	// Session/CSRF cookie Secure flags go through the same gate as HSTS: only
	// a configured trusted proxy may vouch for X-Forwarded-Proto: https, so a
	// direct client cannot forge its way to a Secure-marked cookie.
	httpx.SetSecureCheck(func(r *http.Request) bool { return middleware.RequestIsSecure(r, trusted) })

	// Liveness/readiness stay open so a load balancer can poll them; they reveal
	// nothing beyond up/down. Metrics expose process internals, so they require
	// an admin session rather than being world-readable on an internet-facing
	// listener.
	r.Get("/healthz", a.healthz)
	r.Get("/readyz", a.readyz)
	r.Handle("/metrics", a.requireRole(rankAdmin, a.metrics))

	// Public auth surface (no session required).
	r.With(loginRateLimiter.Middleware).Get("/api/captcha", a.captchaHandler)
	r.With(loginRateLimiter.Middleware).Get("/api/login", a.login) // POST also handled below
	r.With(loginRateLimiter.Middleware).Post("/api/login", a.login)
	r.Get("/api/me", a.me)
	r.Get("/api/setup/status", a.setupStatus)
	// Same strict limiter as login: this is a public, pre-auth write endpoint
	// that creates the administrator account; the limiter blunts repeated
	// probing of it while the setup window is open.
	r.With(loginRateLimiter.Middleware).Post("/api/setup/init", a.setupInit)
	r.Get("/api/feishu/config", a.feishuConfigPublic)
	r.Get("/api/feishu/login", a.feishuLogin)
	r.Get("/api/feishu/callback", a.feishuCallback)
	// Login-page view tracking for the security monitor. Rides the same
	// strict per-IP limiter as login so the access log can't be inflated.
	r.With(loginRateLimiter.Middleware).Post("/api/login/track", a.accessTrackHandler)
	// Tells the login page whether to collect device hints (collectClient).
	r.Get("/api/security/config", a.securityConfigPublic)
	// Tells the browser whether an operator IP-detection Worker is configured
	// (and its base URL). Public because the IP probe runs before login. Never
	// exposes the worker password/TOTP secret.
	r.Get("/api/security/ipworker", a.ipWorkerConfigPublic)
	// Public share links are unauthenticated by design, so they get the same
	// per-IP throttle as login to blunt share-password brute forcing and
	// unmetered zip-download DoS.
	r.With(loginRateLimiter.Middleware).Get("/api/netdisk/share/public", a.netdiskSharePublic)
	r.With(loginRateLimiter.Middleware).Get("/api/netdisk/share/download", a.netdiskShareDownload)
	r.With(loginRateLimiter.Middleware).Get("/api/netdisk/share/raw", a.netdiskShareRaw)
	r.With(loginRateLimiter.Middleware).Get("/api/netdisk/share/raster", a.netdiskShareRasterFrame)
	r.With(loginRateLimiter.Middleware).Get("/pan/{token}", a.netdiskSharePage)
	r.Handle("/api/dashboard", a.requireRole(rankUser, a.dashboard))
	// Resolves one IP to a location for the dashboard's "your IP" display;
	// proxies the cached GeoIP lookup (ip-api.com is HTTP-only, so the browser
	// can't call it directly from an HTTPS page without mixed-content errors).
	r.Handle("/api/geo", a.requireRole(rankUser, a.geoLookupHandler))

	// Standard MCP OAuth 2.1 discovery and authorization endpoints (RFC 9728,
	// RFC 8414, RFC 7591, RFC 7009) for clients such as Gemini.
	a.registerMCPOAuthRoutes(r, apiRateLimiter, loginRateLimiter)

	// MCP Streamable HTTP endpoint (bearer-token authenticated, independent of
	// the browser session — registered outside the CSRF group on purpose).
	// Still per-IP rate limited: a stolen/guessed token would otherwise allow
	// unlimited-rate exec_command/file calls against the target container.
	r.With(apiRateLimiter.Middleware).Post("/mcp/{token}", a.mcpStreamableHTTP)
	// MCP SSE transport: GET opens the event stream, POST sends JSON-RPC.
	r.With(apiRateLimiter.Middleware).Get("/mcp/{token}/sse", a.mcpSSE)
	r.With(apiRateLimiter.Middleware).Post("/mcp/{token}/messages", a.mcpMessages)
	// MCP direct binary file transfer (streaming, no base64 overhead).
	r.With(apiRateLimiter.Middleware).Get("/mcp/{token}/files", a.mcpFileDownload)
	r.With(apiRateLimiter.Middleware).Put("/mcp/{token}/files", a.mcpFileUpload)
	r.With(apiRateLimiter.Middleware).Post("/mcp/{token}/files", a.mcpFileUpload)

	// Logout stays inside auth+CSRF (docs/SECURITY-AUDIT.md L-1: it is a
	// state-changing route, and leaving it outside let any cross-site form
	// force a victim's logout) but is deliberately NOT behind the pending
	// gate: an un-approvable account must still be able to sign out.
	r.Group(func(r chi.Router) {
		r.Use(apiRateLimiter.Middleware)
		r.Use(a.authMiddleware)
		r.Use(middleware.CSRFProtect)
		r.Post("/api/logout", a.logout)
	})

	// Activated-user business endpoints (any non-pending role).
	r.Group(func(r chi.Router) {
		r.Use(apiRateLimiter.Middleware)
		r.Use(a.authMiddleware)
		r.Use(a.activatedMiddleware)
		r.Use(middleware.CSRFProtect)

		r.Get("/api/containers", a.containers)
		r.Post("/api/containers", a.containers)
		r.Post("/api/containers/create/stream", a.createStream)
		r.Post("/api/containers/action", a.containerAction)
		r.Post("/api/containers/batch", a.containerBatch)
		r.Get("/api/containers/inspect", a.inspectContainer)
		r.Get("/api/containers/inspect/raw", a.inspectContainerRaw)
		r.Get("/api/containers/terminal", a.containerTerminal)
		r.Get("/api/containers/files/list", a.containerFilesList)
		r.Get("/api/containers/files/download", a.containerFilesDownload)
		r.Post("/api/containers/files/copy", a.containerFilesCopy)
		r.Get("/api/images", a.images)
		// Expands an image preset's Env template placeholders (random password/number/
		// string, per-image sequence) into concrete values for the create form. Any
		// activated user can call this (they already see the resolved-free preset via
		// /api/images); editing the preset itself stays admin-only below.
		r.Post("/api/images/preset/resolve", a.imagePresetResolve)
		r.Get("/api/groups", a.groups)
		r.Post("/api/groups", a.groups)
		// Any activated user may switch their own display language; only the
		// admin-wide default (adminLanguageSettings, below) is admin-only.
		r.Get("/api/user/language", a.userLanguage)
		r.Post("/api/user/language", a.userLanguage)
		// Self-service password change. Verifies the current credential, stores
		// the new hash and bumps the session epoch (revoking every other
		// session), then re-issues the caller's own cookie so this browser
		// stays signed in.
		r.Post("/api/user/password", a.userPasswordChange)
		// Self-service shared-disk (共享盘) access preference: read-only vs
		// read-write for the caller's own subfolder, wherever the shared disk
		// is mounted (see User.SharedDiskReadWrite).
		r.Get("/api/user/shareddisk-access", a.sharedDiskAccessSettings)
		r.Post("/api/user/shareddisk-access", a.sharedDiskAccessSettings)
		r.Get("/api/volumes", a.volumes)
		r.Post("/api/volumes", a.volumes)
		r.Post("/api/volumes/delete", a.volumeDelete)
		r.Post("/api/volumes/prune", a.volumePrune)
		r.Get("/api/volumes/files", a.volumeFilesList)
		r.Get("/api/volumes/files/download", a.volumeFilesDownload)
		r.Post("/api/volumes/files/mkdir", a.volumeFilesMkdir)
		r.Post("/api/volumes/files/delete", a.volumeFilesDelete)
		r.Post("/api/volumes/files/rename", a.volumeFilesRename)
		r.Post("/api/volumes/files/upload", a.volumeFilesUpload)
		r.Post("/api/volumes/files/chunk/init", a.volumeChunkInit)
		r.Post("/api/volumes/files/chunk", a.volumeChunk)
		r.Post("/api/volumes/files/chunk/complete", a.volumeChunkComplete)
		r.Post("/api/volumes/files/chunk/abort", a.volumeChunkAbort)
		r.Get("/api/networks", a.networks)
		r.Post("/api/networks", a.networks)
		r.Post("/api/networks/delete", a.networkDelete)
		// Port forwarding for one network, toggled from its row on the Networks
		// page. Admin-only; the handler enforces that.
		r.Post("/api/networks/forward", a.networkForward)
		r.Post("/api/networks/access", a.networkAccess)
		r.Get("/api/networks/inspect", a.networkInspect)
		r.Post("/api/networks/connect", a.networkConnect)
		r.Post("/api/networks/disconnect", a.networkDisconnect)
		r.Get("/api/stacks", a.stacks)
		r.Post("/api/stacks", a.stacks)
		r.Get("/api/stacks/get", a.stackGet)
		r.Post("/api/stacks/delete", a.stackDelete)
		r.Post("/api/stacks/up/stream", a.stackUpStream)
		r.Post("/api/stacks/down/stream", a.stackDownStream)
		r.Get("/api/images/detailed", a.imagesDetailed)
		r.Get("/api/containers/stats/stream", a.containerStatsStream)
		r.Get("/api/containers/logs/stream", a.containerLogsStream)
		r.Post("/api/containers/update", a.containerUpdate)
		r.Post("/api/containers/duplicate", a.containerDuplicate)
		r.Get("/api/resources/history", a.resourceHistory)
		r.Get("/api/netdisk", a.netdiskList)
		r.Post("/api/netdisk/mkdir", a.netdiskMkdir)
		r.Post("/api/netdisk/delete", a.netdiskDelete)
		r.Post("/api/netdisk/rename", a.netdiskRename)
		r.Post("/api/netdisk/copy", a.netdiskCopy)
		r.Post("/api/netdisk/transfer", a.netdiskTransfer)
		r.Post("/api/netdisk/upload", a.netdiskUpload)
		// Large-file chunked/resumable uploads (>= ~1GB): init/create-or-resume,
		// upload one verified chunk, assemble+verify, or abort/clean up.
		r.Post("/api/netdisk/chunk/init", a.netdiskChunkInit)
		r.Post("/api/netdisk/chunk", a.netdiskChunk)
		r.Post("/api/netdisk/chunk/complete", a.netdiskChunkComplete)
		r.Post("/api/netdisk/chunk/abort", a.netdiskChunkAbort)
		r.Get("/api/netdisk/download", a.netdiskDownload)
		r.Get("/api/netdisk/raw", a.netdiskRaw)
		// Server-side YUV/RAW decode -> single-frame JPEG preview (replaces the old
		// client-side WASM decoder; see internal/server/raster.go).
		r.Get("/api/netdisk/raster", a.netdiskRasterFrame)
		r.Get("/api/netdisk/quota", a.netdiskQuota)
		r.Get("/api/netdisk/shares", a.netdiskShares)
		r.Post("/api/netdisk/share", a.netdiskShareCreate)
		r.Post("/api/netdisk/share/delete", a.netdiskShareDelete)
		r.Post("/api/netdisk/share/save", a.netdiskShareSave)
		// Backup: per-user netdisk → group backup disk, plus the live job list
		// and cancel (the jobs themselves run detached from any HTTP request).
		r.Post("/api/netdisk/backup", a.netdiskBackup)
		r.Get("/api/netdisk/backup/browse", a.netdiskBackupBrowse)
		r.Post("/api/netdisk/backup/mkdir", a.netdiskBackupMkdir)
		r.Post("/api/netdisk/backup/delete", a.netdiskBackupDelete)
		r.Post("/api/netdisk/backup/rename", a.netdiskBackupRename)
		r.Post("/api/netdisk/backup/copy", a.netdiskBackupCopy)
		r.Post("/api/netdisk/backup/restore", a.netdiskBackupRestore)
		r.Get("/api/netdisk/backup/download", a.netdiskBackupDownload)
		r.Get("/api/netdisk/backup/raw", a.netdiskBackupRaw)
		r.Get("/api/netdisk/backup/raster", a.netdiskBackupRasterFrame)
		r.Get("/api/backup/jobs", a.backupJobsList)
		r.Post("/api/backup/jobs/cancel", a.backupJobCancel)
		// Shared disk (共享盘): one pool per group; every member gets a
		// subfolder others can view but not modify (admins can manage
		// everyone's). No upload/download/share surface of its own — getting
		// files in or out goes through the same /api/netdisk/transfer
		// endpoint above (fromDisk/toDisk "shareddisk"). Routes and
		// identifiers use "shareddisk"/"SharedDisk" throughout, kept
		// deliberately distinct from the netdisk's own external share-link
		// feature ("share", /api/netdisk/share*) so the two are never confused.
		r.Get("/api/shareddisk", a.sharedDiskBrowse)
		r.Post("/api/shareddisk/mkdir", a.sharedDiskMkdir)
		r.Post("/api/shareddisk/delete", a.sharedDiskDelete)
		r.Post("/api/shareddisk/rename", a.sharedDiskRename)
		r.Get("/api/shareddisk/quota", a.sharedDiskQuota)
		// Long-running bulk file operations (copy/move/transfer/restore/upload)
		// that have been running more than a few seconds, for the caller's own
		// "Background jobs" panel. Not cancellable -- these are visibility only.
		r.Get("/api/tasks", a.userTasks)
		// Hardware monitoring is visible to all activated users (admins see host-wide
		// detail; users see the shared GPU/CPU/memory snapshot of the host they run on).
		r.Get("/api/hardware", a.hardwareSnapshot)
		r.Get("/api/hardware/gpus", a.hardwareGPUList)
		// MCP token management: list/create/delete per-container access tokens
		// for AI tools (Claude Code, Codex, Kimi). The mutating endpoints
		// additionally check canMutate() inside the handler.
		r.Get("/api/mcp/tokens", a.mcpTokenList)
		r.Post("/api/mcp/tokens", a.mcpTokenCreate)
		r.Delete("/api/mcp/tokens/{id}", a.mcpTokenDelete)
		// Mints a fresh cleartext for an existing token, invalidating the old one
		// immediately — lets an owner rotate a leaked/shared token without losing
		// its label, container binding, or expiry.
		r.Post("/api/mcp/tokens/{id}/rotate", a.mcpTokenRotate)
		// Mints a fresh external key — the Authorization: Bearer credential
		// required on the remote (external) listener — without touching the
		// token embedded in the /mcp/{token} URL that LAN clients use.
		r.Post("/api/mcp/tokens/{id}/rotate-external", a.mcpTokenRotateExternal)
		// A token's own tool-call history for the LOG dialog. Owners read their
		// own; the handler enforces ownership server-side for non-admins.
		r.Get("/api/mcp/tokens/{id}/usage", a.mcpTokenUsage)
		// The public hostname (if an admin configured one) so a user can copy an
		// externally reachable link for their own token. Read-only, no secrets.
		r.Get("/api/mcp/remote", a.mcpRemoteInfo)
		// Which networks publish their ports through mudp rather than Docker, so
		// the create wizard can explain what a port mapping will do.
		r.Get("/api/network/forward", a.portForwardInfo)

		// In-app notifications for activated users.
		r.Get("/api/notifications", a.notifications)
		r.Post("/api/notifications/read", a.notificationsRead)
		r.Post("/api/notifications/delete", a.notificationsDelete)
		// The caller's Feishu bot send history (see feishu_notify.go).
		r.Get("/api/me/feishu_messages", a.feishuMessages)
		r.Post("/api/me/feishu_messages/clear", a.feishuMessagesClear)
		// Per-container process listing and exit-watches (see processes.go).
		r.Get("/api/processes", a.processes)
		r.Get("/api/containers/processes", a.containerProcesses)
		r.Post("/api/containers/processes/watch", a.processWatchAdd)
		r.Post("/api/containers/processes/unwatch", a.processWatchDelete)
	})

	// Operator+ : image group visibility (assign images to groups). Pull/build/import are
	// admin-only below; group assignment stays here so operators can still curate
	// which user groups see a given image.
	r.Group(func(r chi.Router) {
		r.Use(apiRateLimiter.Middleware)
		r.Use(a.authMiddleware)
		r.Use(a.activatedMiddleware)
		r.Use(a.minRoleMiddleware(rankOperator))
		r.Use(middleware.CSRFProtect)
		r.Post("/api/images/delete", a.deleteImage)
		r.Post("/api/images/groups", a.setImageGroups)
	})

	// Admin surface.
	r.Group(func(r chi.Router) {
		r.Use(apiRateLimiter.Middleware)
		r.Use(a.authMiddleware)
		r.Use(a.minRoleMiddleware(rankAdmin))
		r.Use(middleware.CSRFProtect)

		// Image lifecycle is admin-only: only admins pull, build, import, tag, push,
		// prune, or configure presets. Users consume the images admins publish.
		r.Post("/api/images/pull", a.pullImage)
		r.Post("/api/images/pull/stream", a.pullImageStream)
		r.Post("/api/images/register", a.imageRegister)
		r.Post("/api/images/reregister", a.imageReRegister)
		r.Post("/api/images/build/stream", a.imageBuildStream)
		r.Post("/api/images/import", a.imageImport)
		r.Get("/api/images/save", a.imageSave)
		r.Post("/api/images/prune", a.imagePrune)
		r.Post("/api/images/tag", a.imageTag)
		r.Post("/api/images/push", a.imagePush)
		r.Post("/api/images/preset", a.imagePreset)
		r.Post("/api/containers/commit", a.containerCommit)

		r.Get("/api/users", a.users)
		r.Post("/api/users", a.users)
		r.Post("/api/users/update", a.userUpdate)
		r.Post("/api/users/delete", a.userDelete)
		r.Post("/api/users/group", a.setUserGroup)
		r.Post("/api/users/approve", a.approveUser)
		r.Post("/api/users/deactivate", a.deactivateUser)
		r.Get("/api/admin/settings/language", a.adminLanguageSettings)
		r.Post("/api/admin/settings/language", a.adminLanguageSettings)
		r.Get("/api/admin/group/language", a.groupLanguage)
		r.Post("/api/admin/group/language", a.groupLanguage)
		r.Get("/api/registries", a.registries)
		r.Post("/api/registries", a.registries)
		r.Post("/api/registries/delete", a.registryDelete)
		r.Post("/api/registries/test", a.registryTest)
		r.Get("/api/admin/usage", a.usage)
		r.Get("/api/admin/audit", a.audit)
		// Security monitor: access log + map points + summary + CSV export.
		r.Get("/api/admin/access/logs", a.accessLogsHandler)
		r.Get("/api/admin/access/geo", a.accessGeoHandler)
		r.Get("/api/admin/access/stats", a.accessStatsHandler)
		r.Get("/api/admin/access/export", a.accessExportHandler)
		// MCP observability: per-token tool-call usage and external-port attack log.
		r.Get("/api/admin/mcp/usage", a.mcpAdminUsage)
		r.Get("/api/admin/mcp/attacks", a.mcpAttackLogs)
		r.Get("/api/admin/mcp/attacks/stats", a.mcpAttackStats)
		// Aggregated map points (access green + attacks yellow/red) for the map.
		r.Get("/api/admin/mcp/map", a.mcpMapPoints)
		// Security monitor configuration (master switch + per-feature toggles).
		r.Get("/api/admin/security/settings", a.securitySettingsHandler)
		r.Post("/api/admin/security/settings", a.securitySettingsHandler)
		// IP-detection Worker deployment aid: serve the (secret-free) Worker
		// source for one-click copy from the settings page.
		r.Get("/api/admin/security/worker-source", a.workerSourceHandler)
		r.Get("/api/settings/feishu", a.feishuSettings)
		r.Post("/api/settings/feishu", a.feishuSettings)
		// Push a test bot message to one user (see feishu_notify.go).
		r.Post("/api/settings/feishu/test", a.feishuNotifyTest)
		r.Get("/api/admin/settings/site", a.siteSettings)
		r.Post("/api/admin/settings/site", a.siteSettings)
		// Compose stacks feature toggle: off by default for regular users
		// (the gate itself lives with the stack handlers in stacks.go).
		r.Get("/api/admin/settings/stacks", a.stacksSetting)
		r.Post("/api/admin/settings/stacks", a.stacksSetting)
		r.Get("/api/admin/settings/capacity", a.userCapacitySettings)
		r.Post("/api/admin/settings/capacity", a.userCapacitySettings)
		r.Get("/api/admin/settings/company", a.companySettings)
		r.Post("/api/admin/settings/company", a.companySettings)
		r.Post("/api/groups/netdisk", a.groupNetdisk)
		r.Post("/api/groups/backup", a.groupBackup)
		r.Post("/api/groups/shareddisk", a.groupSharedDisk)
		r.Get("/api/admin/netdisk/shares", a.netdiskSharesAdmin)
		r.Post("/api/admin/netdisk/shares/delete", a.netdiskSharesDeleteAdmin)
		r.Get("/api/admin/netdisk/usage", a.netdiskUsageAdmin)
		// Long-running task visibility: every user's in-flight bulk file
		// operation (copy/move/transfer/restore/upload, chunked or not) plus
		// running backup jobs, so an admin can confirm nothing will be cut off
		// before restarting the app.
		r.Get("/api/admin/tasks", a.adminTasks)
		// Backup disk management: trigger an all-user backup, read/write the
		// daily schedule. (Per-user backup + job list are user-facing above.)
		r.Post("/api/netdisk/backup/all", a.netdiskBackupAll)
		r.Get("/api/backup/schedule", a.backupScheduleGet)
		r.Post("/api/backup/schedule", a.backupSchedulePost)
		// External MCP access: the loopback port a Cloudflare tunnel maps a public
		// hostname onto, and the safe network that gates it.
		r.Get("/api/admin/mcp/remote", a.mcpRemoteSettings)
		r.Post("/api/admin/mcp/remote", a.mcpRemoteSettings)
		// Port forwarding: the networks whose containers mudp relays host ports
		// for, because Docker cannot publish them on this host, plus the page
		// that lists every running forward and the manual rules an admin adds.
		r.Get("/api/admin/network/forward", a.portForwardSettings)
		r.Post("/api/admin/network/forward", a.portForwardSettings)
		r.Get("/api/admin/forwards", a.forwardsPage)
		r.Post("/api/admin/forwards", a.forwardAdd)
		r.Post("/api/admin/forwards/delete", a.forwardDelete)
		// Forward login-gating: the master switch and console URL used when a
		// forward's rule carries RequireLogin (per-image preset or manual).
		r.Get("/api/admin/forward/auth", a.forwardAuthSettings)
		r.Post("/api/admin/forward/auth", a.forwardAuthSettings)
		// Database housekeeping: per-table disk usage and on-demand log pruning
		// (the allow-list is enforced in the store layer — user tables can never
		// be reached here).
		r.Get("/api/admin/db/usage", a.dbUsage)
		r.Post("/api/admin/db/prune", a.dbPrune)
		r.Get("/api/admin/disks", a.disks)
		r.Get("/api/admin/disks/config", a.diskMountConfigGet)
		r.Post("/api/admin/disks/config", a.diskMountConfigPost)
		r.Post("/api/admin/disks/mount", a.diskMount)
		r.Post("/api/admin/disks/unmount", a.diskUnmount)
		r.Post("/api/admin/backup", a.backupData)
		r.Get("/api/admin/processes", a.adminProcesses)
		// Version / update availability against the project's GitHub releases.
		// Admin-only: same rationale as meUser.Version.
		r.Get("/api/update/check", a.updateCheck)
		// One-click self-upgrade with automatic rollback on a failed start
		// (selfupgrade.go). Same admin-only rationale.
		r.Post("/api/admin/upgrade", a.startUpgrade)
		r.Get("/api/admin/upgrade", a.upgradeStatus)
		// Error monitor: aggregated panics and 5xx responses (errmon.go).
		r.Get("/api/admin/errors", a.errorsList)
		r.Delete("/api/admin/errors/{id}", a.errorDelete)
		r.Post("/api/admin/errors/clear", a.errorsClear)
		r.Get("/api/admin/errors/export", a.errorsExport)
	})

	// Static UI.
	r.Handle("/*", a.staticHandler())
	return r
}

// staticHandler serves the built Vue SPA from the embedded dist/ tree, falling
// back to root-level assets (share.js, share.css, lib/ — the standalone share
// page's helpers) and finally to the SPA's index.html so deep links to client
// routes (e.g. /containers) work.
func (a *App) staticHandler() http.Handler {
	spa, err := fs.Sub(web.Files, "dist")
	if err != nil {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			writeErr(w, http.StatusInternalServerError, "static assets unavailable")
		})
	}
	spaServer := http.FileServer(http.FS(spa))
	rootServer := http.FileServer(http.FS(web.Files))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path := strings.TrimPrefix(r.URL.Path, "/")
		if path != "" {
			if _, err := fs.Stat(spa, path); err == nil {
				// Vite emits content-hashed file names under assets/: they never
				// change for a given URL, so browsers may skip revalidation
				// entirely. index.html and the root files are always revalidated.
				if strings.HasPrefix(path, "assets/") {
					w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
				}
				spaServer.ServeHTTP(w, r)
				return
			}
			if _, err := fs.Stat(web.Files, path); err == nil {
				// Root-level files (share.js, share.css, lib/*) are unhashed and
				// mutable: always revalidate, so a page from an upgraded server
				// never runs against a stale cached helper (e.g. an old
				// videoplayer.js that ignores the newer share.js's callbacks).
				w.Header().Set("Cache-Control", "no-cache")
				rootServer.ServeHTTP(w, r)
				return
			}
		}
		// Let the SPA router handle the client-side route. no-cache: a stale
		// index.html would reference hashed assets that no longer exist after
		// an upgrade.
		w.Header().Set("Cache-Control", "no-cache")
		r.URL.Path = "/"
		spaServer.ServeHTTP(w, r)
	})
}

// authMiddleware loads the session user into the request context, or rejects.
func (a *App) authMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		uid, epoch, ok := a.auth.UserID(r)
		if !ok {
			writeErr(w, http.StatusUnauthorized, "login required")
			return
		}
		u, err := a.db.UserByID(uid)
		// A stale epoch means the credential this cookie was minted from has
		// since been changed or reset — treat it exactly like a missing one.
		if err != nil || u.Disabled || u.SessionEpoch != epoch {
			writeErr(w, http.StatusUnauthorized, "login required")
			return
		}
		// Sliding session: active clients (e.g. a long upload) are never
		// logged out mid-task by the fixed 24h expiry.
		if a.auth.Renew(w, r) {
			middleware.RenewCSRF(w, r)
		}
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), userKey, u)))
	})
}

// activatedMiddleware blocks pending Feishu users from business endpoints.
func (a *App) activatedMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if isPending(currentUser(r)) {
			writeJSON(w, http.StatusForbidden, map[string]any{"error": "account pending approval", "pending": true})
			return
		}
		next.ServeHTTP(w, r)
	})
}

// minRoleMiddleware enforces a minimum role rank.
func (a *App) minRoleMiddleware(minRank int) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if roleRank(currentUser(r).Role) < minRank {
				writeErr(w, http.StatusForbidden, "insufficient privileges")
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

func (a *App) login(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeErr(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	// Resolve the caller once: every login attempt (success or failure) is
	// recorded for the security monitor. We read the username here so failed
	// attempts carry which account was being targeted.
	ci := a.collectClient(r)
	var req struct {
		Username  string `json:"username"`
		Password  string `json:"password"`
		CaptchaID string `json:"captchaId"`
		Captcha   string `json:"captcha"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	// Captcha is checked before the password so bots burn the challenge (and
	// the rate-limit budget) without ever probing credentials. Verification
	// consumes the challenge either way, so the client refreshes on any failure.
	if !a.captchas.verify(req.CaptchaID, req.Captcha) {
		a.recordAccess(ci, store.AccessEventLoginFailed, req.Username, "incorrect captcha", false)
		writeErr(w, http.StatusUnauthorized, "incorrect captcha")
		return
	}
	u, err := a.db.Authenticate(req.Username, req.Password)
	if err != nil {
		// Record the failed attempt. The password is never persisted — only the
		// targeted username and the failure reason.
		a.recordAccess(ci, store.AccessEventLoginFailed, req.Username, err.Error(), false)
		writeErr(w, http.StatusUnauthorized, err.Error())
		return
	}
	a.recordAccess(ci, store.AccessEventLoginSuccess, u.Username, "", true)
	a.auth.Set(w, r, u.ID, u.SessionEpoch)
	if netdiskPath, err := a.db.NetdiskPathForUser(u.ID); err == nil && netdiskPath != "" {
		_ = EnsureUserNetdiskDir(netdiskPath, u.Username, fmt.Sprintf("%d", u.ID), u.DisplayName)
	}
	csrfToken, err := middleware.CSRFToken(w, r)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "failed to create session")
		return
	}
	// Same shape as /api/me: the login form sets state.me from this response
	// directly and never calls /api/me, so a bare user row here would leave the
	// console missing every derived field until the next page reload.
	writeJSON(w, http.StatusOK, map[string]any{"user": a.meResponse(u, csrfToken), "csrfToken": csrfToken})
}

func (a *App) logout(w http.ResponseWriter, r *http.Request) {
	// Revoking server-side matters: clearing only the calling browser's cookie
	// would leave a captured copy authenticating until its expiry even though
	// the user logged out. Bumping the epoch kills every outstanding cookie
	// for the account, including other devices.
	if uid, _, ok := a.auth.UserID(r); ok {
		if err := a.db.BumpSessionEpoch(uid); err != nil {
			http.Error(w, "logout failed", http.StatusInternalServerError)
			return
		}
	}
	a.auth.Clear(w, r)
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

// meUser is the console's view of the signed-in account: the stored user row
// plus everything the UI needs that is derived rather than stored. It is what
// the frontend keeps in state.me.
type meUser struct {
	*store.User
	// Pending drives the waiting-for-approval screen.
	Pending         bool   `json:"pending"`
	CSRFToken       string `json:"csrfToken,omitempty"`
	DefaultLanguage string `json:"defaultLanguage"`
	GroupLanguage   string `json:"groupLanguage,omitempty"`
	// Version is the running build identifier. Admin-only: the build version
	// (and the update check built on it) is platform information, so it is
	// empty for every non-admin role.
	Version string `json:"version"`
	// Whether the backup/shared disks even have a group-configured root, so
	// the netdisk UI can hide those modes (and their copy/move destinations,
	// settings card and create-wizard checkbox) entirely instead of offering
	// something that only errors once opened.
	BackupConfigured     bool `json:"backupConfigured"`
	SharedDiskConfigured bool `json:"sharedDiskConfigured"`
	// Whether compose stacks are open to this account: always true for
	// admins, otherwise the admin toggle (stacksSetting). The sidebar uses
	// it to hide the Stacks entry entirely while the feature is closed.
	StacksEnabled bool `json:"stacksEnabled"`
}

// meResponse builds the state.me payload for u. Both /api/me and /api/login
// go through it: logging in from the login form sets state.me straight from
// the login response without ever calling /api/me, so anything computed in
// only one of the two is silently missing until the user reloads the page.
// The running version is admin-only: non-admins get an empty string (see
// meUser.Version).
func (a *App) meResponse(u *store.User, csrfToken string) meUser {
	var groupLanguage string
	if u.Group != "" {
		groupLanguage = a.getGroupLanguage(u.Group)
	}
	backupPath, _ := a.db.BackupPathForUser(u.ID)
	_, sharedDiskPath, _ := a.sharedDiskGroup(u)
	var currentVersion string
	if u.Role == "admin" {
		currentVersion = version.Version
	}
	return meUser{
		User:                 u,
		Pending:              isPending(u),
		CSRFToken:            csrfToken,
		DefaultLanguage:      a.cfg.DefaultLanguage,
		GroupLanguage:        groupLanguage,
		Version:              currentVersion,
		BackupConfigured:     backupPath != "",
		SharedDiskConfigured: sharedDiskPath != "",
		StacksEnabled:        a.stacksAllowed(u),
	}
}

func (a *App) me(w http.ResponseWriter, r *http.Request) {
	uid, epoch, ok := a.auth.UserID(r)
	if !ok {
		writeJSON(w, http.StatusOK, map[string]any{"authenticated": false})
		return
	}
	u, err := a.db.UserByID(uid)
	// Same epoch discipline as authMiddleware: a cookie minted from a since-
	// revoked credential reports unauthenticated, so the SPA re-routes to the
	// login form instead of loading a console whose every request would 401.
	if err != nil || u.Disabled || u.SessionEpoch != epoch {
		writeJSON(w, http.StatusOK, map[string]any{"authenticated": false})
		return
	}
	// A session can outlive its CSRF cookie (cleared by the browser, or issued
	// before the cookie had an explicit expiry). The session is still valid, so
	// re-issue rather than hand back an empty token: otherwise the console loads
	// normally and every state-changing request 403s "CSRF token missing" until
	// the user happens to log out and back in.
	csrfToken := middleware.CSRFTokenFromRequest(r)
	if csrfToken == "" {
		if fresh, err := middleware.CSRFToken(w, r); err == nil {
			csrfToken = fresh
		}
	}
	writeJSON(w, http.StatusOK, a.meResponse(u, csrfToken))
}

// isPending reports whether a user is still awaiting admin approval: a non-admin
// whose group is (still) the holding "pending" group.
func isPending(u *store.User) bool {
	if u == nil || u.Role == "admin" {
		return false
	}
	return u.Group == store.PendingGroup
}

// getGroupLanguage retrieves the language preference for a specific group by name
func (a *App) getGroupLanguage(groupName string) string {
	groups, err := a.db.Groups()
	if err != nil {
		return ""
	}
	for _, g := range groups {
		if g.Name == groupName {
			return g.Language
		}
	}
	return ""
}

func (a *App) users(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		users, err := a.db.Users()
		respond(w, users, err)
	case http.MethodPost:
		var req struct {
			Username          string `json:"username"`
			Password          string `json:"password"`
			Role              string `json:"role"`
			GroupID           int64  `json:"groupId"`
			ContainerCap      int    `json:"containerCap"`
			NetdiskQuotaBytes int64  `json:"netdiskQuotaBytes"`
		}
		if err := decodeJSON(r, &req); err != nil {
			writeErr(w, http.StatusBadRequest, err.Error())
			return
		}
		if req.Role == "" {
			req.Role = "user"
		}
		if !store.ValidRole(req.Role) {
			writeErr(w, http.StatusBadRequest, "invalid role")
			return
		}
		if req.Username == "" || req.Password == "" {
			writeErr(w, http.StatusBadRequest, "username and password are required")
			return
		}
		if err := a.db.CreateUser(req.Username, req.Password, req.Role, req.GroupID, req.ContainerCap, req.NetdiskQuotaBytes); err != nil {
			writeErr(w, http.StatusBadRequest, err.Error())
			return
		}
		a.record(r, "user.create", req.Username)
		writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
	default:
		writeErr(w, http.StatusMethodNotAllowed, "method not allowed")
	}
}

func (a *App) groups(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		groups, err := a.db.Groups()
		respond(w, groups, err)
	case http.MethodPost:
		if roleRank(currentUser(r).Role) < rankAdmin {
			writeErr(w, http.StatusForbidden, "only admins may create groups")
			return
		}
		var req struct {
			Name string `json:"name"`
		}
		if err := decodeJSON(r, &req); err != nil || strings.TrimSpace(req.Name) == "" {
			writeErr(w, http.StatusBadRequest, "group name is required")
			return
		}
		a.record(r, "group.create", req.Name)
		respond(w, map[string]bool{"ok": true}, a.db.CreateGroup(strings.TrimSpace(req.Name)))
	default:
		writeErr(w, http.StatusMethodNotAllowed, "method not allowed")
	}
}

func (a *App) images(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeErr(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	u := currentUser(r)
	imgs, err := a.db.ImagesForUser(u.ID, u.Role == "admin")
	if err != nil {
		respond(w, nil, err)
		return
	}
	// Enrich each row with isStale: an image whose display name is a raw Docker
	// image ID (registered/committed by id) is flagged so the UI can show a
	// re-register affordance. Wrapped in a local struct to keep the dockerx
	// dependency out of store.Image.
	out := make([]map[string]any, 0, len(imgs))
	for _, im := range imgs {
		row := map[string]any{
			"id":        im.ID,
			"name":      im.DisplayName,
			"dockerRef": im.DockerRef,
			"sourceRef": im.SourceRef,
			"groups":    im.Groups,
			"createdAt": im.CreatedAt,
			"isStale":   dockerx.IsRawImageID(im.DisplayName),
		}
		if im.Preset != nil {
			row["preset"] = im.Preset
		}
		out = append(out, row)
	}
	writeJSON(w, http.StatusOK, out)
}

type pullRequest struct {
	SourceRef   string
	DisplayName string
	GroupIDs    []int64
}

func parsePullRequest(r *http.Request) (pullRequest, error) {
	var req struct {
		SourceRef   string  `json:"sourceRef"`
		DisplayName string  `json:"name"`
		GroupIDs    []int64 `json:"groupIds"`
	}
	if err := decodeJSON(r, &req); err != nil {
		return pullRequest{}, err
	}
	req.DisplayName = dockerx.PublicImageName(req.DisplayName)
	if req.DisplayName == "" {
		req.DisplayName = dockerx.PublicImageName(req.SourceRef)
	}
	if req.SourceRef == "" || req.DisplayName == "" {
		return pullRequest{}, errors.New("source image is required")
	}
	return pullRequest{SourceRef: req.SourceRef, DisplayName: req.DisplayName, GroupIDs: req.GroupIDs}, nil
}

// publishPulledImage persists a freshly pulled image and applies group visibility.
func (a *App) publishPulledImage(ctx context.Context, req pullRequest, adminID int64) (string, error) {
	ref, err := a.docker.PullAndTag(ctx, req.SourceRef, req.DisplayName)
	if err != nil {
		return "", err
	}
	if err := a.db.SaveImage(req.DisplayName, ref, req.SourceRef); err != nil {
		return ref, err
	}
	if len(req.GroupIDs) > 0 {
		imgs, _ := a.db.ImagesForUser(adminID, true)
		for _, img := range imgs {
			if img.DisplayName == req.DisplayName {
				_ = a.db.SetImageGroups(img.ID, req.GroupIDs)
				break
			}
		}
	}
	return ref, nil
}

func (a *App) pullImage(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeErr(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	req, err := parsePullRequest(r)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Minute)
	defer cancel()
	ref, err := a.publishPulledImage(ctx, req, currentUser(r).ID)
	if err == nil {
		a.record(r, "image.pull", req.SourceRef)
	}
	respond(w, map[string]string{"dockerRef": ref}, err)
}

// pullImageStream pulls an image while streaming registry progress over SSE.
func (a *App) pullImageStream(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeErr(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	req, err := parsePullRequest(r)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}

	flusher, _ := w.(http.Flusher)
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	w.Header().Set("X-Accel-Buffering", "no")
	w.WriteHeader(http.StatusOK)
	if flusher != nil {
		flusher.Flush()
	}

	send := func(event string, payload any) {
		body, _ := json.Marshal(payload)
		fmt.Fprintf(w, "event: %s\ndata: %s\n\n", event, body)
		if flusher != nil {
			flusher.Flush()
		}
	}
	send("progress", map[string]string{"message": "Pulling " + req.SourceRef})

	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Minute)
	defer cancel()
	go func() {
		<-r.Context().Done()
		cancel()
	}()

	progress := func(line string) {
		if line != "" {
			send("progress", map[string]string{"message": line})
		}
	}
	ref, err := a.docker.PullAndTagProgress(ctx, req.SourceRef, req.DisplayName, progress)
	if err != nil {
		send("error", map[string]string{"message": err.Error()})
		return
	}
	if err := a.db.SaveImage(req.DisplayName, ref, req.SourceRef); err != nil {
		send("error", map[string]string{"message": err.Error()})
		return
	}
	if len(req.GroupIDs) > 0 {
		imgs, _ := a.db.ImagesForUser(currentUser(r).ID, true)
		for _, img := range imgs {
			if img.DisplayName == req.DisplayName {
				_ = a.db.SetImageGroups(img.ID, req.GroupIDs)
				break
			}
		}
	}
	a.record(r, "image.pull", req.SourceRef)
	send("done", map[string]string{"dockerRef": ref, "name": req.DisplayName})
}

func (a *App) setImageGroups(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeErr(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	var req struct {
		ImageID  int64   `json:"imageId"`
		GroupIDs []int64 `json:"groupIds"`
	}
	if err := decodeJSON(r, &req); err != nil || req.ImageID == 0 {
		writeErr(w, http.StatusBadRequest, "image id is required")
		return
	}
	if err := a.db.SetImageGroups(req.ImageID, req.GroupIDs); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	name := fmt.Sprintf("image#%d", req.ImageID)
	if img, err := a.db.ImageByID(req.ImageID); err == nil {
		name = img.DisplayName
	}
	a.record(r, "image.groups", name)
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (a *App) deleteImage(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeErr(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	var req struct {
		ImageID   int64  `json:"imageId"`
		DockerRef string `json:"dockerRef"`
	}
	if err := decodeJSON(r, &req); err != nil || req.ImageID == 0 || strings.TrimSpace(req.DockerRef) == "" {
		writeErr(w, http.StatusBadRequest, "image id and docker ref are required")
		return
	}
	if err := a.docker.RemoveManagedImage(r.Context(), strings.TrimSpace(req.DockerRef)); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	a.record(r, "image.delete", req.DockerRef)
	respond(w, map[string]bool{"ok": true}, a.db.DeleteImage(req.ImageID))
}

func (a *App) containers(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	switch r.Method {
	case http.MethodGet:
		writeJSON(w, http.StatusOK, a.runtimeContainers(u.Username, u.Role == "admin"))
	case http.MethodPost:
		if !canMutate(u) {
			writeErr(w, http.StatusForbidden, "read-only role cannot create containers")
			return
		}
		var req createRequest
		if err := decodeJSON(r, &req); err != nil {
			writeErr(w, http.StatusBadRequest, err.Error())
			return
		}
		opts, err := a.validateCreate(r.Context(), u, &req)
		if err != nil {
			status := http.StatusBadRequest
			if errors.Is(err, errForbiddenImage) {
				status = http.StatusForbidden
			}
			writeErr(w, status, err.Error())
			return
		}
		id, err := a.docker.CreateContainer(r.Context(), opts)
		if err == nil {
			a.triggerRuntimeCacheRefresh()
		}
		respond(w, map[string]string{"id": id}, err)
	default:
		writeErr(w, http.StatusMethodNotAllowed, "method not allowed")
	}
}

type createRequest struct {
	Name         string   `json:"name"`
	Image        string   `json:"image"`
	Env          []string `json:"env"`
	GPUs         string   `json:"gpus"`
	Forward8080  bool     `json:"forward8080"`
	Forward8090  bool     `json:"forward8090"`
	PortsRaw     string   `json:"ports"`
	MountsRaw    string   `json:"mounts"`
	Networks     []string `json:"networks"`
	MountNetdisk *bool    `json:"mountNetdisk"`
	MountShm     *bool    `json:"mountShm"`
	// MountSharedDisk requests the shared-disk (共享盘) bind offered by the
	// image preset (see store.ImagePreset.MountSharedDisk). Only honored when
	// the selected image's preset has opted in — see validateCreate. Named
	// "SharedDisk" throughout, not "Share", to stay distinct from the
	// netdisk's own external share-link feature. Whether each mounted folder
	// ends up read-only or read-write is not part of this request — it's the
	// folder owner's own persistent preference (see
	// User.SharedDiskReadWrite / sharedDiskMountsFor).
	MountSharedDisk *bool    `json:"mountSharedDisk"`
	RestartPolicy   string   `json:"restartPolicy"`
	Devices         []string `json:"devices"`
	CDIDevices      []string `json:"cdiDevices"`
	// Advanced create fields (all optional). Command/Entrypoint are space-split
	// from a single string by the frontend; the backend tolerates either form.
	Command    string            `json:"command"`
	Entrypoint string            `json:"entrypoint"`
	WorkingDir string            `json:"workingDir"`
	Hostname   string            `json:"hostname"`
	RunUser    string            `json:"runUser"`
	NanoCPUs   int64             `json:"nanoCpus"`
	MemoryMB   int64             `json:"memoryMb"`
	PidsLimit  int64             `json:"pidsLimit"`
	Sysctls    map[string]string `json:"sysctls"`
	CapAdd     []string          `json:"capAdd"`
	CapDrop    []string          `json:"capDrop"`
	Labels     map[string]string `json:"labels"`
}

var errForbiddenImage = errors.New("image not visible")

// presetDevices returns the device and CDI-device lists an image's admin-defined
// preset grants. A nil preset grants nothing.
func presetDevices(p *store.ImagePreset) (devices, cdiDevices []string) {
	if p == nil {
		return nil, nil
	}
	return append([]string(nil), p.Devices...), append([]string(nil), p.CDIDevices...)
}

// presetNoVNCPasswordEnv8080 returns the env var name an image preset flagged
// as its 8080 auto-login secret source. A nil preset flags nothing.
func presetNoVNCPasswordEnv8080(p *store.ImagePreset) string {
	if p == nil {
		return ""
	}
	return strings.TrimSpace(p.NoVNCPasswordEnv8080)
}

// presetNoVNCPasswordParam8080 returns the query parameter name an image
// preset chose for its 8080 auto-login secret (e.g. "password"). A nil
// preset, or one that left it unset, flags nothing — the caller falls back
// to dockerx.DefaultNoVNCParam8080.
func presetNoVNCPasswordParam8080(p *store.ImagePreset) string {
	if p == nil {
		return ""
	}
	return strings.TrimSpace(p.NoVNCPasswordParam8080)
}

// presetNoVNCPasswordEnv8090 returns the env var name an image preset flagged
// as its 8090 auto-login secret source. A nil preset flags nothing.
func presetNoVNCPasswordEnv8090(p *store.ImagePreset) string {
	if p == nil {
		return ""
	}
	return strings.TrimSpace(p.NoVNCPasswordEnv8090)
}

// presetNoVNCPasswordParam8090 returns the query parameter name an image
// preset chose for its 8090 auto-login secret (e.g. "tkn"). A nil preset, or
// one that left it unset, flags nothing — the caller falls back to
// dockerx.DefaultNoVNCParam8090.
func presetNoVNCPasswordParam8090(p *store.ImagePreset) string {
	if p == nil {
		return ""
	}
	return strings.TrimSpace(p.NoVNCPasswordParam8090)
}

// presetBool resolves one of an image preset's pointer-typed booleans
// (RequireLogin8080, HTTPS8090, ...) to a concrete value, treating both "no
// preset" and "field left unset" as false.
func presetBool(b *bool) bool {
	return b != nil && *b
}

// appendUnique appends the entries of extra that base does not already contain,
// so merging a preset with an admin's explicit list doesn't duplicate devices.
func appendUnique(base, extra []string) []string {
	seen := make(map[string]bool, len(base))
	for _, v := range base {
		seen[v] = true
	}
	for _, v := range extra {
		v = strings.TrimSpace(v)
		if v == "" || seen[v] {
			continue
		}
		seen[v] = true
		base = append(base, v)
	}
	return base
}

// allowedNetworksForImage narrows the set of networks a user may attach for a
// given image. If the image's preset defines a SelectableNetworks candidate
// pool, only the attachable networks that also appear in that pool are kept; an
// empty pool (or a nil preset) returns attachable unchanged. Network names are
// trimmed before matching so a stray space in the preset can't silently hide an
// otherwise-valid network.
func allowedNetworksForImage(p *store.ImagePreset, attachable []string) []string {
	if p == nil || len(p.SelectableNetworks) == 0 {
		return attachable
	}
	pool := make(map[string]bool, len(p.SelectableNetworks))
	for _, n := range p.SelectableNetworks {
		pool[strings.TrimSpace(n)] = true
	}
	out := make([]string, 0, len(attachable))
	for _, n := range attachable {
		if pool[n] {
			out = append(out, n)
		}
	}
	return out
}

// presetForContainer looks up the admin-defined preset of the image a container
// was built from, so the post-create edit path (containerUpdate) can apply the
// same SelectableNetworks restriction as the create path. A container whose
// image has since been deleted, or whose image carried no preset, yields nil —
// the caller then treats that as "no restriction". Errors are swallowed to nil
// for the same reason attachableNetworks swallows them: a lookup failure must
// not break the edit, it only relaxes the narrowing.
func (a *App) presetForContainer(ctx context.Context, u *store.User, id string) *store.ImagePreset {
	items, err := a.docker.ListContainers(ctx, u.Username, u.Role == store.RoleAdmin, a.forwardNetworks())
	if err != nil {
		return nil
	}
	var imageName string
	for _, c := range items {
		if c.ID == id || strings.HasPrefix(c.ID, id) {
			imageName = c.Image
			break
		}
	}
	if imageName == "" {
		return nil
	}
	img, err := a.db.ImageByDisplayNameForUser(imageName, u.ID, u.Role == store.RoleAdmin)
	if err != nil {
		return nil
	}
	return img.Preset
}

// currentNetworkNames returns the full Docker network names a container is
// presently attached to. Used by containerUpdate so a network the container
// already joined is permitted to remain even if it falls outside the image's
// selectable pool — the pool restricts new attachments, not retroactive
// detaches. Errors swallow to nil: a lookup failure only loosens the narrowing.
func (a *App) currentNetworkNames(ctx context.Context, id string) []string {
	info, err := a.docker.Inspect(ctx, id)
	if err != nil {
		return nil
	}
	out := make([]string, 0, len(info.Networks))
	for _, n := range info.Networks {
		if n.Name != "" {
			out = append(out, n.Name)
		}
	}
	return out
}

// checkContainerCap refuses one more container for a non-admin already at
// their cap. Every path that creates a container must call it.
func (a *App) checkContainerCap(ctx context.Context, u *store.User) error {
	if u.Role == "admin" {
		return nil
	}
	existing, err := a.docker.ListContainers(ctx, u.Username, false, a.forwardNetworks())
	if err != nil {
		return err
	}
	if len(existing) >= u.ContainerCap {
		return errors.New("container limit reached")
	}
	return nil
}

// validateCreate normalises a create request and resolves the image + scripts.
// It does not perform the docker create; callers do that themselves so the SSE
// handler can stream progress.
func (a *App) validateCreate(ctx context.Context, u *store.User, req *createRequest) (dockerx.CreateOptions, error) {
	req.Name = strings.TrimSpace(req.Name)
	req.Image = strings.TrimSpace(req.Image)
	if req.Name == "" || req.Image == "" {
		return dockerx.CreateOptions{}, errors.New("name and image are required")
	}
	if err := a.checkContainerCap(ctx, u); err != nil {
		return dockerx.CreateOptions{}, err
	}
	img, err := a.db.ImageByDisplayNameForUser(req.Image, u.ID, u.Role == "admin")
	if err != nil {
		return dockerx.CreateOptions{}, errForbiddenImage
	}
	// Host devices reach outside the container (a raw block device is host-wide),
	// so they are never taken from the client for a non-admin. They are not
	// rejected either: the create wizard legitimately echoes back the image's
	// admin-defined preset so GPU device nodes stay attached. Resolve them from
	// the preset server-side and let only admins pass extra devices through.
	devices, cdiDevices := presetDevices(img.Preset)
	if u.Role == "admin" {
		devices = appendUnique(devices, req.Devices)
		cdiDevices = appendUnique(cdiDevices, req.CDIDevices)
	}
	// Capabilities and sysctls (e.g. CapAdd:["SYS_ADMIN"]) have no preset source
	// and are host-wide, security-sensitive knobs — admins only, same as the rest
	// of the privileged image/host lifecycle surface.
	if u.Role != "admin" && (len(req.CapAdd) > 0 || len(req.Sysctls) > 0) {
		return dockerx.CreateOptions{}, errors.New("capabilities and sysctls require admin privileges")
	}
	mountNetdisk := true
	if req.MountNetdisk != nil {
		mountNetdisk = *req.MountNetdisk
	}
	mountShm := true
	if req.MountShm != nil {
		mountShm = *req.MountShm
	}
	netdiskPath := ""
	if mountNetdisk {
		root, err := a.db.NetdiskPathForUser(u.ID)
		if err != nil {
			return dockerx.CreateOptions{}, err
		}
		if root != "" {
			path, err := a.ensureUserNetdisk(u, root)
			if err != nil {
				return dockerx.CreateOptions{}, err
			}
			netdiskPath = path
		}
	}
	// Shared-disk (共享盘) mounting is offered on every container, mirroring
	// MountNetdisk above: the shared disk is a general-purpose group folder,
	// not something tied to a particular image, so the request alone decides
	// whether to bind it. An image preset may still pre-check the option in the
	// UI as a convenience, but that is not enforced here. Whether each folder
	// ends up read-only or read-write is not a per-container choice — it
	// follows that folder owner's own SharedDiskReadWrite preference (an
	// admin's container is the one exception: always read-write) — see
	// sharedDiskMountsFor.
	// A group with no shared-disk root configured has nothing to bind: skip
	// silently rather than failing the whole create, mirroring how mountNetdisk
	// above simply leaves netdiskPath empty. The UI hides the checkbox in that
	// case (see /api/me sharedDiskConfigured), so this only catches a stale
	// form or a hand-rolled request.
	mountSharedDisk := req.MountSharedDisk != nil && *req.MountSharedDisk
	var sharedDiskMounts []dockerx.SharedDiskMount
	if mountSharedDisk {
		_, root, err := a.sharedDiskGroup(u)
		if err != nil {
			return dockerx.CreateOptions{}, err
		}
		if root != "" {
			mounts, err := a.sharedDiskMountsFor(u)
			if err != nil {
				return dockerx.CreateOptions{}, err
			}
			sharedDiskMounts = mounts
		}
	}
	return dockerx.CreateOptions{
		Username: u.Username, Name: req.Name, ImageRef: img.DockerRef, ImageName: img.DisplayName,
		// An image preset may define a candidate pool of networks (SelectableNetworks)
		// that narrows what a user can pick for this image. Intersect that pool with
		// the networks the user can actually attach, so a request that names anything
		// outside the intersection is rejected by validateNetworkAttachment below —
		// the same enforcement path used when there is no preset. An empty pool keeps
		// the full attachable list, preserving the pre-preset behaviour.
		AllowedNetworks: allowedNetworksForImage(img.Preset, a.attachableNetworks(ctx, u)),
		// Which networks mudp forwards for is an administrator's setting about
		// the host, never anything the request can influence.
		ForwardNetworks: a.forwardNetworks(),
		// Login-gating and HTTPS forwarding are image-level admin decisions, read
		// from the preset and never from the request, so a user cannot lift the
		// gate off (or add a TLS listener to) a forwarded port of an image the
		// admin configured. Per-port: 8080 and 8090 are independent.
		RequireLogin8080: img.Preset != nil && presetBool(img.Preset.RequireLogin8080),
		RequireLogin8090: img.Preset != nil && presetBool(img.Preset.RequireLogin8090),
		HTTPS8080:        img.Preset != nil && presetBool(img.Preset.HTTPS8080),
		HTTPS8090:        img.Preset != nil && presetBool(img.Preset.HTTPS8090),
		// Which env var (if any) holds the 8080/8090 auto-login secret, and
		// which query parameter it is appended as, are image-level admin
		// decisions, read from the preset and never from the request, for the
		// same reason as RequireLogin8080/8090 above.
		NoVNCPasswordEnv8080:   presetNoVNCPasswordEnv8080(img.Preset),
		NoVNCPasswordParam8080: presetNoVNCPasswordParam8080(img.Preset),
		NoVNCPasswordEnv8090:   presetNoVNCPasswordEnv8090(img.Preset),
		NoVNCPasswordParam8090: presetNoVNCPasswordParam8090(img.Preset),
		Env:                    normalizeEnv(req.Env), GPUs: req.GPUs,
		Forward8080: req.Forward8080, Forward8090: req.Forward8090,
		Ports: splitLines(req.PortsRaw), PortPrefix: u.PortPrefix, Mounts: splitLines(req.MountsRaw),
		Networks: req.Networks, MountNetdisk: mountNetdisk, MountShm: mountShm, NetdiskPath: netdiskPath,
		MountSharedDisk: mountSharedDisk, SharedDiskMounts: sharedDiskMounts,
		Devices: devices, CDIDevices: cdiDevices,
		RestartPolicy: req.RestartPolicy,
		// Advanced fields. Command/Entrypoint accept a shell-style string (split
		// into argv) for ergonomics in the wizard; empty means "use image default".
		Command:    shellSplit(req.Command),
		Entrypoint: shellSplit(req.Entrypoint),
		WorkingDir: req.WorkingDir, Hostname: req.Hostname, RunUser: req.RunUser,
		NanoCPUs: req.NanoCPUs, MemoryMB: req.MemoryMB, PidsLimit: req.PidsLimit,
		Sysctls: req.Sysctls, CapAdd: req.CapAdd, CapDrop: req.CapDrop, Labels: req.Labels,
	}, nil
}

// createStream runs container creation while streaming progress events over
// Server-Sent Events. On failure the partial container is removed.
func (a *App) createStream(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeErr(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	u := currentUser(r)
	if !canMutate(u) {
		writeErr(w, http.StatusForbidden, "read-only role cannot create containers")
		return
	}
	var req createRequest
	if err := decodeJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	opts, err := a.validateCreate(r.Context(), u, &req)
	if err != nil {
		status := http.StatusBadRequest
		if errors.Is(err, errForbiddenImage) {
			status = http.StatusForbidden
		}
		writeErr(w, status, err.Error())
		return
	}

	flusher, _ := w.(http.Flusher)
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	w.Header().Set("X-Accel-Buffering", "no")
	w.WriteHeader(http.StatusOK)
	if flusher != nil {
		flusher.Flush()
	}

	var sendMu sync.Mutex
	send := func(event string, payload any) {
		body, _ := json.Marshal(payload)
		sendMu.Lock()
		defer sendMu.Unlock()
		fmt.Fprintf(w, "event: %s\ndata: %s\n\n", event, body)
		if flusher != nil {
			flusher.Flush()
		}
	}

	progress := func(stage, msg string) {
		send("progress", map[string]any{"stage": stage, "message": msg, "ts": time.Now().Unix()})
	}
	opts.Progress = progress

	ctx, cancel := context.WithCancel(r.Context())
	defer cancel()

	// Detect client disconnect.
	notifyCtx := r.Context()
	go func() {
		<-notifyCtx.Done()
		cancel()
	}()

	// Keep the SSE connection alive through reverse proxies during long-running
	// operations (e.g., fused image builds).
	sseKeepalive(ctx, send)

	id, err := a.docker.CreateContainer(ctx, opts)
	if err != nil {
		send("error", map[string]string{"message": err.Error()})
		return
	}
	progress("refresh", "Refreshing container list…")
	a.refreshRuntimeCache(ctx)
	send("done", map[string]string{"id": id})
}

// sseKeepalive sends periodic ping events on an SSE stream so reverse proxies
// and browsers do not close idle long-running connections.
func sseKeepalive(ctx context.Context, send func(event string, payload any)) {
	go func() {
		ticker := time.NewTicker(15 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				send("ping", map[string]int64{"ts": time.Now().Unix()})
			}
		}
	}()
}

func (a *App) containerAction(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeErr(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	u := currentUser(r)
	var req struct {
		ID     string `json:"id"`
		Action string `json:"action"`
		Tail   int    `json:"tail"`
	}
	if err := decodeJSON(r, &req); err != nil || req.ID == "" {
		writeErr(w, http.StatusBadRequest, "id and action are required")
		return
	}
	if !a.containerOwnedBy(r.Context(), u, req.ID) {
		writeErr(w, http.StatusForbidden, "container is not yours")
		return
	}
	if req.Action == "logs" {
		tail := req.Tail
		if tail <= 0 {
			tail = 300
		}
		text, err := a.docker.Logs(r.Context(), req.ID, tail)
		respond(w, map[string]string{"logs": text}, err)
		return
	}
	// Mutating container actions (start/stop/restart/remove) require a mutating role.
	if !canMutate(u) {
		writeErr(w, http.StatusForbidden, "read-only role cannot modify containers")
		return
	}
	// Resolve the audit target before the action: after a remove the container
	// (and its name/owner labels) no longer exists.
	target := a.containerAuditTarget(r.Context(), req.ID)
	if err := a.docker.Action(r.Context(), req.ID, req.Action); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	if req.Action == "remove" {
		a.evictCachedContainers(req.ID)
	} else {
		a.updateCachedContainerState(req.ID, req.Action)
	}
	// The optimistic cache update above already reflects the new state, so the
	// response returns immediately; the real sweep (sizes, ports, IP changes)
	// continues in the background and reconciles any drift.
	a.triggerRuntimeCacheRefresh()
	a.record(r, "container."+req.Action, target)
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

// updateCachedContainerState optimistically rewrites a cached container's
// state after a successful start/stop/restart/pause/unpause, so the next list
// request reflects the action without waiting for a full Docker sweep. The
// background refresh that every action triggers reconciles status text, ports
// and sizes moments later.
func (a *App) updateCachedContainerState(id, action string) {
	state := map[string]string{
		"start": "running", "restart": "running", "unpause": "running",
		"stop": "exited", "pause": "paused",
	}[action]
	if state == "" {
		return
	}
	a.cacheMu.Lock()
	defer a.cacheMu.Unlock()
	for i := range a.cachedContainers {
		c := &a.cachedContainers[i]
		if c.ID == id || strings.HasPrefix(c.ID, id) {
			c.State = state
			// A stopped container reports no memory; a started one gets its
			// figure back with the background sweep.
			if state != "running" {
				c.MemoryMB = 0
			}
		}
	}
}

// containerAuditTarget renders a container for audit logs as "name (owner)",
// resolving the owning account to its display name. It falls back to the raw
// id when the container is missing or not mudp-managed.
func (a *App) containerAuditTarget(ctx context.Context, id string) string {
	name := a.docker.ContainerName(ctx, id)
	if name == "" {
		name = id
	}
	if owner := a.userDisplayName(a.docker.ManagedOwner(ctx, id)); owner != "" {
		return fmt.Sprintf("%s (%s)", name, owner)
	}
	return name
}

// batchAuditTargets resolves "name (owner)" audit labels for many container
// IDs in one pass over the runtime cache, instead of the per-ID inspect +
// user-lookup round-trips containerAuditTarget does. IDs missing from the
// cache (created after the last refresh, or already gone) fall back to the
// live per-ID resolution.
func (a *App) batchAuditTargets(ctx context.Context, ids []string) map[string]string {
	out := make(map[string]string, len(ids))
	byID := make(map[string]dockerx.Container)
	for _, c := range a.runtimeContainers("", true) {
		byID[c.ID] = c
	}
	owners := map[string]string{}
	for _, id := range ids {
		id = strings.TrimSpace(id)
		c, ok := byID[id]
		if !ok {
			for full, cc := range byID {
				if strings.HasPrefix(full, id) {
					c, ok = cc, true
					break
				}
			}
		}
		if !ok {
			out[id] = a.containerAuditTarget(ctx, id)
			continue
		}
		name := c.Name
		if name == "" {
			name = c.ID
		}
		display, seen := owners[c.Owner]
		if !seen {
			display = a.userDisplayName(c.Owner)
			owners[c.Owner] = display
		}
		if display != "" {
			out[id] = fmt.Sprintf("%s (%s)", name, display)
		} else {
			out[id] = name
		}
	}
	return out
}

// containerOwnedBy reports whether the given user may touch a container. Admins
// own everything; others must own the matching container.
func (a *App) containerOwnedBy(ctx context.Context, u *store.User, id string) bool {
	if u.Role == "admin" {
		return true
	}
	// Fast path: ownership comes from immutable labels the 15s runtime cache
	// already holds, so the cache answers with no Docker round-trip. This runs
	// on every SSE log/stats connection, terminal and file-browser request;
	// only a cache miss (e.g. a container created after the last refresh)
	// falls back to a live list.
	for _, c := range a.runtimeContainers(u.Username, false) {
		if strings.HasPrefix(c.ID, id) || c.ID == id {
			return true
		}
	}
	items, err := a.docker.ListContainers(ctx, u.Username, false, a.forwardNetworks())
	if err != nil {
		return false
	}
	for _, c := range items {
		if strings.HasPrefix(c.ID, id) || c.ID == id {
			return true
		}
	}
	return false
}

// ownedContainerIDs returns the set of container IDs the user owns, with one
// Docker list call. Used by batch operations to authorize many IDs at once
// instead of calling containerOwnedBy (which lists per ID) in a loop. Admins
// receive nil, meaning "all IDs are owned"; callers must then nil-check.
func (a *App) ownedContainerIDs(ctx context.Context, u *store.User) (map[string]bool, error) {
	if u.Role == "admin" {
		return nil, nil
	}
	items, err := a.docker.ListContainers(ctx, u.Username, false, a.forwardNetworks())
	if err != nil {
		return nil, err
	}
	set := make(map[string]bool, len(items))
	for _, c := range items {
		set[c.ID] = true
	}
	return set, nil
}

// idOwnedBy reports whether id (or a prefix of one) is in the owned set. When
// owned is nil (admin), everything is owned.
func idOwnedBy(owned map[string]bool, id string) bool {
	id = strings.TrimSpace(id)
	if id == "" {
		return false
	}
	if owned == nil {
		return true
	}
	if owned[id] {
		return true
	}
	// Prefix matches (the list endpoint returns full IDs; callers may send short).
	for full := range owned {
		if strings.HasPrefix(full, id) {
			return true
		}
	}
	return false
}

// containerBatch applies a single mutating action to many containers. The
// caller must pass a mutating role. Authorization is one list call per request
// (not per ID): we resolve the owned-ID set once and only act on members.
func (a *App) containerBatch(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeErr(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	u := currentUser(r)
	if !canMutate(u) {
		writeErr(w, http.StatusForbidden, "read-only role cannot modify containers")
		return
	}
	var req struct {
		IDs    []string `json:"ids"`
		Action string   `json:"action"`
	}
	if err := decodeJSON(r, &req); err != nil || len(req.IDs) == 0 || req.Action == "" {
		writeErr(w, http.StatusBadRequest, "ids and action are required")
		return
	}
	owned, err := a.ownedContainerIDs(r.Context(), u)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	type batchFailure struct {
		ID    string `json:"id"`
		Error string `json:"error"`
	}
	targets := a.batchAuditTargets(r.Context(), req.IDs)
	var ok, failed []string
	var okTargets []string
	var failures []batchFailure
	for _, id := range req.IDs {
		id = strings.TrimSpace(id)
		if id == "" {
			failures = append(failures, batchFailure{ID: id, Error: "id is required"})
			failed = append(failed, id)
			continue
		}
		if !idOwnedBy(owned, id) {
			failures = append(failures, batchFailure{ID: id, Error: "container is not yours"})
			failed = append(failed, id)
			continue
		}
		// Resolved up front (before the action): a removed container is gone.
		target := targets[id]
		if err := a.docker.Action(r.Context(), id, req.Action); err != nil {
			failures = append(failures, batchFailure{ID: id, Error: err.Error()})
			failed = append(failed, id)
			continue
		}
		if req.Action == "remove" {
			a.evictCachedContainers(id)
		} else {
			a.updateCachedContainerState(id, req.Action)
		}
		ok = append(ok, id)
		okTargets = append(okTargets, target)
	}
	// State is already reflected optimistically (or evicted for removes); the
	// coalesced background sweep reconciles ports/sizes/status text.
	a.triggerRuntimeCacheRefresh()
	if len(ok) > 0 {
		a.record(r, "container.batch."+req.Action, strings.Join(okTargets, ", "))
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": ok, "failed": failed, "failures": failures})
}

// inspectContainerRaw returns Docker's full JSON inspect document for a
// container. Read-only (no mutation gate) but still ownership-guarded.
func (a *App) inspectContainerRaw(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeErr(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	u := currentUser(r)
	id := r.URL.Query().Get("id")
	if id == "" {
		writeErr(w, http.StatusBadRequest, "id is required")
		return
	}
	if !a.containerOwnedBy(r.Context(), u, id) {
		writeErr(w, http.StatusForbidden, "container is not yours")
		return
	}
	raw, err := a.docker.InspectRaw(r.Context(), id)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(raw)
}

// containerDuplicate clones an existing container's configuration into a new
// (stopped) container under the same owner. The original is left untouched.
func (a *App) containerDuplicate(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeErr(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	u := currentUser(r)
	if !canMutate(u) {
		writeErr(w, http.StatusForbidden, "read-only role cannot create containers")
		return
	}
	var req struct {
		ID   string `json:"id"`
		Name string `json:"name"`
	}
	if err := decodeJSON(r, &req); err != nil || req.ID == "" || strings.TrimSpace(req.Name) == "" {
		writeErr(w, http.StatusBadRequest, "id and name are required")
		return
	}
	if !a.containerOwnedBy(r.Context(), u, req.ID) {
		writeErr(w, http.StatusForbidden, "container is not yours")
		return
	}
	if err := a.checkContainerCap(r.Context(), u); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	id, err := a.docker.DuplicateContainer(r.Context(), req.ID, strings.TrimSpace(req.Name), u.Username, u.PortPrefix, a.attachableNetworks(r.Context(), u), a.forwardNetworks())
	if err == nil {
		a.record(r, "container.duplicate", req.Name)
	}
	respond(w, map[string]string{"id": id}, err)
}

// containerCommit captures a container's filesystem into a new image and
// registers it in the mudp catalog. Admin-only, matching the rest of the image
// lifecycle (pull/build/import are admin-only).
func (a *App) containerCommit(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeErr(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	// Committing creates a new managed image (a shared, host-wide resource), so
	// it is admin-only — matching the docstring and the frontend's isAdmin() gate.
	// Without this check any mutating role could commit any mudp-managed
	// container (CommitContainer only enforces managedGuard, not ownership).
	u := currentUser(r)
	if u == nil || roleRank(u.Role) < rankAdmin {
		writeErr(w, http.StatusForbidden, "admin role required to commit containers")
		return
	}
	var req struct {
		ID      string `json:"id"`
		Name    string `json:"name"`
		Tag     string `json:"tag"`
		Comment string `json:"comment"`
	}
	if err := decodeJSON(r, &req); err != nil || req.ID == "" || strings.TrimSpace(req.Name) == "" {
		writeErr(w, http.StatusBadRequest, "id and name are required")
		return
	}
	// Ownership: admins own everything, but still enforce the managed/owned guard
	// so a stray ID can't commit a non-mudp container.
	if !a.containerOwnedBy(r.Context(), u, req.ID) {
		writeErr(w, http.StatusForbidden, "container is not yours")
		return
	}
	name := dockerx.PublicImageName(req.Name)
	if name == "" {
		writeErr(w, http.StatusBadRequest, "invalid image name")
		return
	}
	tag := strings.TrimSpace(req.Tag)
	if tag == "" {
		tag = "latest"
	}
	ref, err := a.docker.CommitContainer(r.Context(), req.ID, name, tag, req.Comment)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	if err := a.db.SaveImage(name, ref, "committed from "+req.ID); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	a.record(r, "container.commit", name)
	writeJSON(w, http.StatusOK, map[string]string{"dockerRef": ref, "name": name})
}

// feishu returns an OAuth client built from the stored admin config, or nil when
// Feishu login is disabled or unconfigured.
func (a *App) feishu() (*auth.FeishuClient, error) {
	cfg, err := a.db.FeishuConfig()
	if err != nil {
		return nil, err
	}
	if !cfg.Enabled || cfg.AppID == "" || cfg.AppSecret == "" {
		return nil, nil
	}
	return auth.NewFeishuClient(cfg.AppID, cfg.AppSecret), nil
}

// feishuConfigPublic tells the login page whether to show the Feishu button.
// It never reveals the secret.
func (a *App) feishuConfigPublic(w http.ResponseWriter, r *http.Request) {
	cfg, err := a.db.FeishuConfig()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"enabled": cfg.Enabled && cfg.AppID != "" && cfg.AppSecret != ""})
}

// feishuSettings lets an admin read/write the Feishu OAuth configuration.
func (a *App) feishuSettings(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	if u == nil || roleRank(u.Role) < rankAdmin {
		writeErr(w, http.StatusForbidden, "insufficient privileges")
		return
	}

	switch r.Method {
	case http.MethodGet:
		cfg, err := a.db.FeishuConfig()
		respond(w, cfg, err)
	case http.MethodPost:
		var req store.FeishuConfig
		if err := decodeJSON(r, &req); err != nil {
			writeErr(w, http.StatusBadRequest, err.Error())
			return
		}
		// Treat a blank app secret on save as "keep existing".
		if strings.TrimSpace(req.AppSecret) == "" {
			existing, _ := a.db.FeishuConfig()
			req.AppSecret = existing.AppSecret
		}
		respond(w, map[string]bool{"ok": true}, a.db.SaveFeishuConfig(req))
	default:
		writeErr(w, http.StatusMethodNotAllowed, "method not allowed")
	}
}

// feishuLogin redirects the user to Feishu's consent screen.
func (a *App) feishuLogin(w http.ResponseWriter, r *http.Request) {
	fc, err := a.feishu()
	if err != nil || fc == nil {
		writeErr(w, http.StatusBadRequest, "feishu login is not configured")
		return
	}
	redirect := a.feishuRedirectURL(r)
	state, err := a.feishuState(w, r)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	http.Redirect(w, r, fc.AuthorizeURL(redirect, state), http.StatusFound)
}

// feishuCallback handles the OAuth redirect, exchanging the code for a token and
// then either logging in an existing user or creating a pending one.
func (a *App) feishuCallback(w http.ResponseWriter, r *http.Request) {
	fc, err := a.feishu()
	if err != nil || fc == nil {
		writeErr(w, http.StatusBadRequest, "feishu login is not configured")
		return
	}
	if err := a.feishuStateVerify(r); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid state: "+err.Error())
		return
	}
	// Clear the one-time OAuth state cookie so it cannot be replayed.
	http.SetCookie(w, &http.Cookie{
		Name: feishuStateCookie, Value: "", Path: "/",
		MaxAge: -1, HttpOnly: true, Secure: httpx.IsSecureRequest(r), SameSite: http.SameSiteLaxMode,
	})
	code := r.URL.Query().Get("code")
	if code == "" {
		writeErr(w, http.StatusBadRequest, "missing code")
		return
	}
	accessToken, err := fc.ExchangeCode(r.Context(), code)
	if err != nil {
		writeErr(w, http.StatusBadGateway, err.Error())
		return
	}
	fu, err := fc.UserInfo(r.Context(), accessToken)
	if err != nil {
		writeErr(w, http.StatusBadGateway, err.Error())
		return
	}
	// Enforce the optional company restriction before creating or updating
	// any user record. Feishu identifies a company by tenant_key, not the
	// human-readable tenant name.
	if allowed, _ := a.db.AllowedTenantKey(); strings.TrimSpace(allowed) != "" {
		if !strings.EqualFold(strings.TrimSpace(fu.TenantKey), allowed) {
			a.recordAccess(a.collectClient(r), store.AccessEventLoginFailed, fu.Username(), "tenant not allowed", false)
			http.Redirect(w, r, "/?feishu_error=company", http.StatusFound)
			return
		}
	}
	u, err := a.db.UserByFeishu(fu.OpenID)
	newUser := false
	if err != nil {
		if !errors.Is(err, sql.ErrNoRows) {
			// A genuine database failure is not "no such user": creating
			// here would only hit the unique open_id index and mask the
			// real problem.
			writeErr(w, http.StatusInternalServerError, err.Error())
			return
		}
		// First login: create the user in the pending group.
		u, err = a.db.CreateFeishuUserWithProfile(fu)
		if err != nil {
			if errors.Is(err, store.ErrUserCapacityFull) {
				http.Redirect(w, r, "/?feishu_error=capacity", http.StatusFound)
				return
			}
			writeErr(w, http.StatusInternalServerError, err.Error())
			return
		}
		newUser = true
	} else {
		// Refresh cached Feishu profile on every login so the dashboard card
		// reflects the latest name/avatar/department info.
		if err := a.db.UpdateFeishuProfile(u.ID, fu); err != nil {
			log.Printf("WARNING: failed to update Feishu profile for user %d: %v", u.ID, err)
		}
		// Re-read the user so the session carries the updated fields.
		u, err = a.db.UserByID(u.ID)
		if err != nil {
			writeErr(w, http.StatusInternalServerError, err.Error())
			return
		}
	}
	if newUser {
		a.notifyAdminsPendingUser(u)
	}
	if u.Disabled {
		a.recordAccess(a.collectClient(r), store.AccessEventLoginFailed, u.Username, "user is disabled", false)
		writeErr(w, http.StatusForbidden, "user is disabled")
		return
	}
	now := time.Now().Format(time.RFC3339)
	_, _ = a.db.Exec(`update users set last_login_at=? where id=?`, now, u.ID)
	a.recordAccess(a.collectClient(r), store.AccessEventLoginSuccess, u.Username, "feishu sso", true)
	a.auth.Set(w, r, u.ID, u.SessionEpoch)
	if netdiskPath, err := a.db.NetdiskPathForUser(u.ID); err == nil && netdiskPath != "" {
		_ = EnsureUserNetdiskDir(netdiskPath, u.Username, fmt.Sprintf("%d", u.ID), u.DisplayName)
	}
	if _, err := middleware.CSRFToken(w, r); err != nil {
		writeErr(w, http.StatusInternalServerError, "failed to create session")
		return
	}
	http.Redirect(w, r, "/", http.StatusFound)
}

func (a *App) feishuRedirectURL(r *http.Request) string {
	// The scheme runs through the same trusted-proxy gate as cookie Secure
	// flags and HSTS (middleware.RequestIsSecure): a direct client must not be
	// able to flip the redirect_uri scheme with a spoofed X-Forwarded-Proto.
	// The Host header is inherently client-controlled at the HTTP layer;
	// deployments behind a proxy that validates Host are fine, and an admin
	// who needs a fixed callback can front the console with one.
	scheme := "http"
	if middleware.RequestIsSecure(r, a.trusted) {
		scheme = "https"
	}
	host := r.Host
	return fmt.Sprintf("%s://%s/api/feishu/callback", scheme, host)
}

const feishuStateCookie = "mudp_feishu_state"

func (a *App) feishuState(w http.ResponseWriter, r *http.Request) (string, error) {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	raw := hex.EncodeToString(b)
	sig := feishuStateSig(a.cfg.SessionSecret, raw)
	value := raw + "." + sig
	http.SetCookie(w, &http.Cookie{
		Name: feishuStateCookie, Value: value, Path: "/",
		MaxAge: 600, HttpOnly: true, Secure: httpx.IsSecureRequest(r), SameSite: http.SameSiteLaxMode,
	})
	return raw, nil
}

func (a *App) feishuStateVerify(r *http.Request) error {
	c, err := r.Cookie(feishuStateCookie)
	if err != nil {
		return err
	}
	parts := strings.SplitN(c.Value, ".", 2)
	if len(parts) != 2 {
		return errors.New("malformed state cookie")
	}
	got := r.URL.Query().Get("state")
	if got == "" || got != parts[0] {
		return errors.New("state mismatch")
	}
	if !hmac.Equal([]byte(parts[1]), []byte(feishuStateSig(a.cfg.SessionSecret, parts[0]))) {
		return errors.New("state signature invalid")
	}
	return nil
}

func feishuStateSig(secret, state string) string {
	m := hmac.New(sha256.New, []byte(secret))
	m.Write([]byte(state))
	return hex.EncodeToString(m.Sum(nil))
}

// setUserGroup lets an admin assign a user's single group (used to approve
// Feishu users out of the pending group and to move users between groups).
func (a *App) setUserGroup(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeErr(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	var req struct {
		UserID  int64 `json:"userId"`
		GroupID int64 `json:"groupId"`
	}
	if err := decodeJSON(r, &req); err != nil || req.UserID == 0 || req.GroupID == 0 {
		writeErr(w, http.StatusBadRequest, "userId and groupId are required")
		return
	}
	before, _ := a.db.UserByID(req.UserID)
	wasPending := before != nil && isPending(before)
	if err := a.db.SetUserGroup(req.UserID, req.GroupID); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	after, _ := a.db.UserByID(req.UserID)
	if after != nil {
		a.record(r, "user.groups", targetName(after))
		if wasPending && !isPending(after) {
			a.notifyUserApproved(after.ID, after.Group)
			// Clear the hard-disable flag so an approved user is fully restored.
			// See approveUser for the rationale (legacy data may carry disabled=1).
			disabledOff := false
			_ = a.db.UpdateUser(req.UserID, "", "", 0, nil, &disabledOff)
			after, _ = a.db.UserByID(req.UserID)
		}
		// Ensure user netdisk directories and shortcuts/symlinks are created
		if netdiskPath, err := a.db.NetdiskPathForUser(after.ID); err == nil && netdiskPath != "" {
			_ = EnsureUserNetdiskDir(netdiskPath, after.Username, fmt.Sprintf("%d", after.ID), after.DisplayName)
		}
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (a *App) inspectContainer(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeErr(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	u := currentUser(r)
	id := r.URL.Query().Get("id")
	if id == "" {
		writeErr(w, http.StatusBadRequest, "id is required")
		return
	}
	if !a.containerOwnedBy(r.Context(), u, id) {
		writeErr(w, http.StatusForbidden, "container is not yours")
		return
	}
	info, err := a.docker.Inspect(r.Context(), id)
	respond(w, info, err)
}

// containerTerminal upgrades to a raw TCP WebSocket-like connection and bridges
// it to an interactive exec session inside the container.
func (a *App) containerTerminal(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeErr(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	u := currentUser(r)
	if !canMutate(u) {
		writeErr(w, http.StatusForbidden, "read-only role cannot open a terminal")
		return
	}
	id := r.URL.Query().Get("id")
	if id == "" {
		writeErr(w, http.StatusBadRequest, "id is required")
		return
	}
	if !a.containerOwnedBy(r.Context(), u, id) {
		writeErr(w, http.StatusForbidden, "container is not yours")
		return
	}
	// A WebSocket handshake is a GET, so the CSRF middleware exempts it, and the
	// same-origin policy does not apply to WebSocket connections. Without an
	// Origin check the only thing standing between a hostile page and a shell in
	// the visitor's container is the session cookie's SameSite=Lax attribute —
	// an implicit dependency that would break the moment the cookie is relaxed
	// to SameSite=None for a cross-subdomain or reverse-proxy deployment.
	if !sameOriginWS(r) {
		writeErr(w, http.StatusForbidden, "cross-origin websocket rejected")
		return
	}

	hj, ok := w.(http.Hijacker)
	if !ok {
		writeErr(w, http.StatusInternalServerError, "hijacking not supported")
		return
	}
	conn, bufRW, err := hj.Hijack()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	defer conn.Close()

	// Perform the WebSocket handshake manually so we don't pull in a dependency.
	key := r.Header.Get("Sec-WebSocket-Key")
	if key == "" {
		// The connection is about to close; a write failure here is not actionable.
		_ = writeWSMessage(conn, wsText, []byte("missing websocket key"))
		return
	}
	if err := wsHandshake(bufRW, key); err != nil {
		// The handshake failed; tell the client instead of dropping silently.
		_, _ = conn.Write([]byte("HTTP/1.1 500 Internal Server Error\r\nConnection: close\r\nContent-Length: 0\r\n\r\n"))
		return
	}

	cols, rows := wsSize(r.URL.Query().Get("cols"), r.URL.Query().Get("rows"))
	exec, err := a.docker.ExecAttach(r.Context(), id, rows, cols)
	if err != nil {
		// The connection is about to close; a write failure here is not actionable.
		_ = writeWSMessage(conn, wsText, []byte("Failed to open terminal: "+err.Error()))
		return
	}
	defer exec.Hijacked.Close()

	pumpTerminal(r.Context(), a.docker, conn, bufRW, exec)
}

func (a *App) usage(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, buildUsage(r, a))
}

// containerUpdate edits a managed container's restart policy and/or attached
// networks after creation. Only a mutating role may call it; the caller must
// own the container (admins own everything).
func (a *App) containerUpdate(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeErr(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	u := currentUser(r)
	if !canMutate(u) {
		writeErr(w, http.StatusForbidden, "read-only role cannot modify containers")
		return
	}
	var req struct {
		ID            string   `json:"id"`
		RestartPolicy *string  `json:"restartPolicy"`
		Networks      []string `json:"networks"`
	}
	if err := decodeJSON(r, &req); err != nil || req.ID == "" {
		writeErr(w, http.StatusBadRequest, "id is required")
		return
	}
	if !a.containerOwnedBy(r.Context(), u, req.ID) {
		writeErr(w, http.StatusForbidden, "container is not yours")
		return
	}
	// UpdateContainerSettings connects the requested networks as given, so the
	// permission check has to happen here: without it this endpoint would be a
	// way around every grant the create path enforces. The image's preset also
	// narrows the allowed pool, so a user can't side-step a SelectableNetworks
	// restriction by editing an already-running container's networks.
	preset := a.presetForContainer(r.Context(), u, req.ID)
	// The selectable pool constrains which networks may be NEWLY attached, but a
	// network the container already joined (perhaps before the pool was tightened)
	// is allowed to stay — otherwise saving an unrelated change like the restart
	// policy would silently detach it. Those current networks are folded into the
	// allow list here, so only genuinely-unreachable additions are rejected.
	currentNets := a.currentNetworkNames(r.Context(), req.ID)
	allowed := allowedNetworksForImage(preset, a.attachableNetworks(r.Context(), u))
	networks, err := a.resolveNetworksAgainst(r.Context(), u, req.Networks, append(allowed, currentNets...))
	if err != nil {
		writeErr(w, http.StatusForbidden, err.Error())
		return
	}
	if err := a.docker.UpdateContainerSettings(r.Context(), req.ID, req.RestartPolicy, networks); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	a.record(r, "container.update", a.containerAuditTarget(r.Context(), req.ID))
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func currentUser(r *http.Request) *store.User {
	u, _ := r.Context().Value(userKey).(*store.User)
	return u
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

// classifyErr maps an error message to a stable frontend code, so the console
// can localize the common failure modes instead of showing raw Docker/OS
// English. Unmatched messages carry no code and are shown verbatim.
func classifyErr(msg string) string {
	lower := strings.ToLower(msg)
	switch {
	case strings.Contains(lower, "docker unavailable"), strings.Contains(lower, "cannot connect to the docker daemon"), strings.Contains(lower, "is not running"):
		return "docker_unavailable"
	case strings.Contains(lower, "not your container"), strings.Contains(lower, "not yours"), strings.Contains(lower, "only the owner"):
		return "not_owner"
	case strings.Contains(lower, "exceed netdisk quota"), strings.Contains(lower, "exceeds netdisk quota"):
		return "quota_exceeded"
	case strings.Contains(lower, "deadline exceeded"), strings.Contains(lower, "timed out"), strings.Contains(lower, "timeout"):
		return "timeout"
	}
	return ""
}

func writeErr(w http.ResponseWriter, status int, msg string) {
	payload := map[string]string{"error": msg}
	if code := classifyErr(msg); code != "" {
		payload["code"] = code
	}
	writeJSON(w, status, payload)
}

func respond(w http.ResponseWriter, v any, err error) {
	if err != nil {
		code := http.StatusInternalServerError
		if errors.Is(err, context.DeadlineExceeded) {
			code = http.StatusGatewayTimeout
		}
		writeErr(w, code, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, v)
}

func normalizeEnv(in []string) []string {
	var out []string
	for _, item := range in {
		item = strings.TrimSpace(item)
		if item != "" && strings.Contains(item, "=") {
			out = append(out, item)
		}
	}
	return out
}

func splitLines(s string) []string {
	s = strings.ReplaceAll(s, ",", "\n")
	lines := strings.Split(s, "\n")
	var out []string
	for _, line := range lines {
		if strings.TrimSpace(line) != "" {
			out = append(out, strings.TrimSpace(line))
		}
	}
	return out
}

// shellSplit splits a command string into argv tokens, honoring single and
// double quotes and backslash escapes. It is intentionally a small subset of
// POSIX shell rules — enough for the create wizard's command/entrypoint fields.
// Returns nil for empty input so the image default is preserved.
func shellSplit(s string) []string {
	s = strings.TrimSpace(s)
	if s == "" {
		return nil
	}
	var out []string
	var cur strings.Builder
	inSingle, inDouble := false, false
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case c == '\\' && i+1 < len(s):
			// Escape next char (inside double quotes, only honored before
			// $ ` " \ — but for our purposes pass it through literally).
			cur.WriteByte(s[i+1])
			i++
		case c == '\'' && !inDouble:
			inSingle = !inSingle
		case c == '"' && !inSingle:
			inDouble = !inDouble
		case (c == ' ' || c == '\t' || c == '\n') && !inSingle && !inDouble:
			if cur.Len() > 0 {
				out = append(out, cur.String())
				cur.Reset()
			}
		default:
			cur.WriteByte(c)
		}
	}
	if cur.Len() > 0 {
		out = append(out, cur.String())
	}
	return out
}

func parseID(s string) int64 {
	id, _ := strconv.ParseInt(s, 10, 64)
	return id
}

// --- minimal WebSocket helpers (client frames only; server frames are masked-optional per RFC 6455) ---

const (
	wsContinuation = 0x0
	wsText         = 0x1
	wsBinary       = 0x2
	wsClose        = 0x8
	wsPing         = 0x9
	wsPong         = 0xA
)

var wsGUID = "258EAFA5-E914-47DA-95CA-C5AB0DC85B11"

// sameOriginWS reports whether a WebSocket upgrade came from the page the
// server itself serves. A browser always sends Origin on a WebSocket handshake,
// so a present-but-different value is a cross-site attempt and is refused. An
// absent header means a non-browser client (CLI tooling, health checks), which
// carries no ambient cookie authority and is allowed through.
func sameOriginWS(r *http.Request) bool {
	origin := strings.TrimSpace(r.Header.Get("Origin"))
	if origin == "" {
		return true
	}
	u, err := url.Parse(origin)
	if err != nil || u.Host == "" {
		return false
	}
	return strings.EqualFold(u.Host, r.Host)
}

// wsHandshake completes the RFC 6455 server opening handshake on a hijacked conn.
func wsHandshake(bufRW *bufio.ReadWriter, key string) error {
	sum := sha1.Sum([]byte(key + wsGUID))
	accept := base64.StdEncoding.EncodeToString(sum[:])
	resp := "HTTP/1.1 101 Switching Protocols\r\n" +
		"Upgrade: websocket\r\n" +
		"Connection: Upgrade\r\n" +
		"Sec-WebSocket-Accept: " + accept + "\r\n\r\n"
	if _, err := bufRW.WriteString(resp); err != nil {
		return err
	}
	return bufRW.Flush()
}

// wsSize parses the optional cols/rows query params for the terminal pty.
func wsSize(colsStr, rowsStr string) (uint, uint) {
	cols, _ := strconv.ParseUint(colsStr, 10, 32)
	rows, _ := strconv.ParseUint(rowsStr, 10, 32)
	if cols == 0 {
		cols = 80
	}
	if rows == 0 {
		rows = 24
	}
	return uint(cols), uint(rows)
}

// writeWSMessage writes a single (unmasked) server-to-client text/binary frame.
func writeWSMessage(conn net.Conn, opcode byte, payload []byte) error {
	var header [2]byte
	header[0] = 0x80 | opcode // FIN bit set.
	masked := false
	header[1] = byte(maskedBit(masked))
	payloadLen := len(payload)
	switch {
	case payloadLen < 126:
		header[1] |= byte(payloadLen)
		if _, err := conn.Write(header[:]); err != nil {
			return err
		}
	case payloadLen < 65536:
		header[1] |= 126
		if _, err := conn.Write(header[:]); err != nil {
			return err
		}
		var ext [2]byte
		ext[0] = byte(payloadLen >> 8)
		ext[1] = byte(payloadLen)
		if _, err := conn.Write(ext[:]); err != nil {
			return err
		}
	default:
		header[1] |= 127
		if _, err := conn.Write(header[:]); err != nil {
			return err
		}
		var ext [8]byte
		for i := 0; i < 8; i++ {
			ext[7-i] = byte(payloadLen >> (8 * uint(i)))
		}
		if _, err := conn.Write(ext[:]); err != nil {
			return err
		}
	}
	_, err := conn.Write(payload)
	return err
}

func maskedBit(masked bool) int {
	if masked {
		return 0x80
	}
	return 0
}

// readWSFrame reads one client frame (handles fragmentation + masks). Returns
// the opcode of the frame and its reassembled payload.
func readWSFrame(r io.Reader) (opcode byte, payload []byte, err error) {
	var header [2]byte
	if _, err := io.ReadFull(r, header[:]); err != nil {
		return 0, nil, err
	}
	opcode = header[0] & 0x0F
	masked := header[1]&0x80 != 0
	length := int(header[1] & 0x7F)
	switch length {
	case 126:
		var ext [2]byte
		if _, err := io.ReadFull(r, ext[:]); err != nil {
			return 0, nil, err
		}
		length = int(ext[0])<<8 | int(ext[1])
	case 127:
		var ext [8]byte
		if _, err := io.ReadFull(r, ext[:]); err != nil {
			return 0, nil, err
		}
		length64 := int64(0)
		for i := 0; i < 8; i++ {
			length64 = length64<<8 | int64(ext[i])
		}
		if length64 > int64(maxWSFrameSize) {
			return 0, nil, fmt.Errorf("websocket frame too large")
		}
		length = int(length64)
	}
	if length > maxWSFrameSize {
		return 0, nil, fmt.Errorf("websocket frame too large")
	}
	var mask [4]byte
	if masked {
		if _, err := io.ReadFull(r, mask[:]); err != nil {
			return 0, nil, err
		}
	}
	payload = make([]byte, length)
	if length > 0 {
		if _, err := io.ReadFull(r, payload); err != nil {
			return 0, nil, err
		}
	}
	if masked {
		for i := range payload {
			payload[i] ^= mask[i%4]
		}
	}
	return opcode, payload, nil
}

// pumpTerminal bridges a WebSocket connection to an exec hijacked session.
// Messages use a tiny JSON protocol: {type:"stdin",data} | {type:"resize",cols,rows}
// outbound, and raw exec bytes are forwarded as text frames.
func pumpTerminal(ctx context.Context, dc *dockerx.Client, conn net.Conn, bufRW *bufio.ReadWriter, exec dockerx.ExecConn) {
	const idleTimeout = 5 * time.Minute
	closeBoth := func() {
		_ = conn.Close()
		_ = exec.Hijacked.Conn.Close()
	}
	done := make(chan struct{})
	defer close(done)
	defer closeBoth()

	// exec -> websocket
	go func() {
		defer func() { _ = writeWSMessage(conn, wsClose, nil) }()
		fw := &deadlineFrameWriter{conn: conn, timeout: 30 * time.Second}
		_, _ = io.Copy(fw, exec.Hijacked.Reader)
		select {
		case <-done:
		default:
		}
	}()

	// websocket -> exec
	for {
		if err := conn.SetReadDeadline(time.Now().Add(idleTimeout)); err != nil {
			return
		}
		select {
		case <-ctx.Done():
			return
		default:
		}
		opcode, payload, err := readWSFrame(bufRW.Reader)
		if err != nil {
			return
		}
		switch opcode {
		case wsPing:
			_ = writeWSMessage(conn, wsPong, payload)
			continue
		case wsClose:
			return
		}
		if len(payload) == 0 {
			continue
		}
		var msg struct {
			Type string `json:"type"`
			Data string `json:"data"`
			Cols uint   `json:"cols"`
			Rows uint   `json:"rows"`
		}
		if opcode == wsText && json.Unmarshal(payload, &msg) == nil {
			switch msg.Type {
			case "resize":
				_ = dc.ResizeExec(ctx, exec.ExecID, msg.Rows, msg.Cols)
				continue
			case "stdin":
				_ = exec.Hijacked.Conn.SetWriteDeadline(time.Now().Add(30 * time.Second))
				_, _ = exec.Hijacked.Conn.Write([]byte(msg.Data))
				continue
			}
		}
		// Fall back: treat raw bytes as stdin (works with binary terminals too).
		_ = exec.Hijacked.Conn.SetWriteDeadline(time.Now().Add(30 * time.Second))
		_, _ = exec.Hijacked.Conn.Write(payload)
	}
}

// deadlineFrameWriter wraps a net.Conn and sets a write deadline before each
// WebSocket frame, preventing a slow/absent client from blocking the exec pump.
type deadlineFrameWriter struct {
	conn    net.Conn
	timeout time.Duration
}

func (f *deadlineFrameWriter) Write(p []byte) (int, error) {
	if err := f.conn.SetWriteDeadline(time.Now().Add(f.timeout)); err != nil {
		return 0, err
	}
	if err := writeWSMessage(f.conn, wsText, p); err != nil {
		return 0, err
	}
	return len(p), nil
}
