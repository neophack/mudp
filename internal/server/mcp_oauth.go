package server

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"html/template"
	"io"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/go-chi/chi/v5"

	"mudp/internal/middleware"
	"mudp/internal/store"
)

const (
	mcpOAuthCodeTTL       = 5 * time.Minute
	mcpOAuthFormTTL       = 15 * time.Minute
	mcpOAuthAccessTTL     = 24 * time.Hour
	mcpOAuthRefreshTTL    = 90 * 24 * time.Hour
	mcpOAuthDefaultScope  = "mcp"
	mcpOAuthMaxBodyBytes  = 64 << 10 // 64 KiB
	mcpOAuthMaxRedirects  = 20
	mcpOAuthMaxClientName = 128
)

// registerMCPOAuthRoutes mounts the standard MCP OAuth 2.1 discovery and
// authorization endpoints (RFC 9728, RFC 8414, RFC 7591, RFC 7009, OAuth 2.1 +
// PKCE S256). Called on both the external MCP listener and the main console
// listener so clients like Gemini can discover and authenticate against either.
func (a *App) registerMCPOAuthRoutes(r chi.Router, apiLimiter, strictLimiter *middleware.RateLimiter) {
	// Discovery metadata (public, CORS-enabled).
	r.Get("/.well-known/oauth-protected-resource", a.mcpOAuthProtectedResourceMetadata)
	r.Get("/.well-known/oauth-protected-resource/*", a.mcpOAuthProtectedResourceMetadata)
	r.Options("/.well-known/oauth-protected-resource", a.mcpOAuthPreflight)
	r.Options("/.well-known/oauth-protected-resource/*", a.mcpOAuthPreflight)

	r.Get("/.well-known/oauth-authorization-server", a.mcpOAuthServerMetadata)
	r.Get("/.well-known/oauth-authorization-server/*", a.mcpOAuthServerMetadata)
	r.Get("/.well-known/openid-configuration", a.mcpOAuthServerMetadata)
	r.Options("/.well-known/oauth-authorization-server", a.mcpOAuthPreflight)
	r.Options("/.well-known/oauth-authorization-server/*", a.mcpOAuthPreflight)
	r.Options("/.well-known/openid-configuration", a.mcpOAuthPreflight)

	// Dynamic Client Registration (RFC 7591).
	r.With(strictLimiter.Middleware).Post("/oauth/register", a.mcpOAuthRegister)
	r.Options("/oauth/register", a.mcpOAuthPreflight)

	// Authorization & consent screen (OAuth 2.1 Authorization Code + PKCE).
	r.With(apiLimiter.Middleware).Get("/oauth/authorize", a.mcpOAuthAuthorizeGet)
	r.With(strictLimiter.Middleware).Post("/oauth/authorize", a.mcpOAuthAuthorizePost)

	// Token exchange & refresh (OAuth 2.1).
	r.With(apiLimiter.Middleware).Post("/oauth/token", a.mcpOAuthToken)
	r.Options("/oauth/token", a.mcpOAuthPreflight)

	// Token revocation (RFC 7009).
	r.With(apiLimiter.Middleware).Post("/oauth/revoke", a.mcpOAuthRevoke)
	r.Options("/oauth/revoke", a.mcpOAuthPreflight)
}

func setMCPOAuthCORS(w http.ResponseWriter) {
	w.Header().Set("Access-Control-Allow-Origin", "*")
	w.Header().Set("Access-Control-Allow-Methods", "GET, POST, OPTIONS")
	w.Header().Set("Access-Control-Allow-Headers", "Authorization, Content-Type, MCP-Protocol-Version")
}

func (a *App) mcpOAuthPreflight(w http.ResponseWriter, r *http.Request) {
	setMCPOAuthCORS(w)
	w.WriteHeader(http.StatusNoContent)
}

// mcpOAuthBaseURL returns the public origin (scheme + host, no trailing slash)
// advertised in OAuth metadata and WWW-Authenticate challenges.
func (a *App) mcpOAuthBaseURL(r *http.Request) string {
	if isRemoteMCP(r) && a.db != nil {
		if cfg, err := a.db.MCPRemoteConfig(); err == nil && cfg.BaseURL() != "" {
			return strings.TrimRight(cfg.BaseURL(), "/")
		}
	}
	scheme := "http"
	if isRemoteMCP(r) {
		if middleware.RequestIsSecure(r, loopbackTrusted) {
			scheme = "https"
		}
	} else if middleware.RequestIsSecure(r, a.trusted) {
		scheme = "https"
	}
	host := r.Host
	if host == "" {
		host = "localhost"
	}
	return scheme + "://" + host
}

// writeMCPUnauthorized writes a 401 response carrying the RFC 9728
// WWW-Authenticate header so MCP clients (including Gemini) automatically
// discover the server's OAuth 2.1 endpoints.
func (a *App) writeMCPUnauthorized(w http.ResponseWriter, r *http.Request, msg string, invalidToken bool) {
	base := a.mcpOAuthBaseURL(r)
	metaURL := base + "/.well-known/oauth-protected-resource"
	if strings.HasPrefix(r.URL.Path, "/mcp/") {
		metaURL += r.URL.Path
	}
	header := fmt.Sprintf(`Bearer realm="mudp-mcp", resource_metadata=%q`, metaURL)
	if invalidToken {
		header += `, error="invalid_token"`
	}
	w.Header().Set("WWW-Authenticate", header)
	writeErr(w, http.StatusUnauthorized, msg)
}

// verifyMCPBearer validates an Authorization: Bearer credential against either
// the token's static external key or a non-expired OAuth 2.1 access token bound
// to this MCP token.
func (a *App) verifyMCPBearer(bearer string, tok mcpTokenResolved) bool {
	if bearer == "" {
		return false
	}
	hash := sha256Hex(bearer)
	if tok.externalKeyHash != "" && subtle.ConstantTimeCompare([]byte(hash), []byte(tok.externalKeyHash)) == 1 {
		return true
	}
	if a.db == nil {
		return false
	}
	ot, err := a.db.MCPOAuthTokenByAccessHash(hash)
	if err != nil {
		return false
	}
	if ot.AccessExpired() {
		return false
	}
	return ot.MCPTokenID == tok.ID
}

// --- Discovery Metadata (RFC 9728 & RFC 8414) ---

// mcpOAuthProtectedResourceMetadata serves RFC 9728 Protected Resource Metadata.
//
// GET /.well-known/oauth-protected-resource
// GET /.well-known/oauth-protected-resource/mcp/{token}[/sse]
func (a *App) mcpOAuthProtectedResourceMetadata(w http.ResponseWriter, r *http.Request) {
	setMCPOAuthCORS(w)
	base := a.mcpOAuthBaseURL(r)
	const prefix = "/.well-known/oauth-protected-resource"
	suffix := strings.TrimPrefix(r.URL.Path, prefix)
	resource := base
	if suffix != "" && suffix != "/" {
		if !strings.HasPrefix(suffix, "/") {
			suffix = "/" + suffix
		}
		resource = base + suffix
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, map[string]any{
		"resource":                 resource,
		"authorization_servers":    []string{base},
		"scopes_supported":         []string{mcpOAuthDefaultScope},
		"bearer_methods_supported": []string{"header"},
	})
}

// mcpOAuthServerMetadata serves RFC 8414 Authorization Server Metadata (and
// OpenID Connect Discovery fallback for clients that check it).
//
// GET /.well-known/oauth-authorization-server
// GET /.well-known/openid-configuration
func (a *App) mcpOAuthServerMetadata(w http.ResponseWriter, r *http.Request) {
	setMCPOAuthCORS(w)
	base := a.mcpOAuthBaseURL(r)
	w.Header().Set("Cache-Control", "public, max-age=300")
	writeJSON(w, http.StatusOK, map[string]any{
		"issuer":                                base,
		"authorization_endpoint":                base + "/oauth/authorize",
		"token_endpoint":                        base + "/oauth/token",
		"registration_endpoint":                 base + "/oauth/register",
		"revocation_endpoint":                   base + "/oauth/revoke",
		"response_types_supported":              []string{"code"},
		"grant_types_supported":                 []string{"authorization_code", "refresh_token"},
		"token_endpoint_auth_methods_supported": []string{"none", "client_secret_post", "client_secret_basic"},
		"code_challenge_methods_supported":      []string{"S256"},
		"scopes_supported":                      []string{mcpOAuthDefaultScope},
	})
}

// --- Dynamic Client Registration (RFC 7591) ---

func (a *App) mcpOAuthRegister(w http.ResponseWriter, r *http.Request) {
	setMCPOAuthCORS(w)
	if a.db == nil {
		writeOAuthErr(w, http.StatusInternalServerError, "server_error", "storage unavailable")
		return
	}
	var req struct {
		ClientName              string   `json:"client_name"`
		RedirectURIs            []string `json:"redirect_uris"`
		GrantTypes              []string `json:"grant_types"`
		ResponseTypes           []string `json:"response_types"`
		TokenEndpointAuthMethod string   `json:"token_endpoint_auth_method"`
	}
	body, err := io.ReadAll(io.LimitReader(r.Body, mcpOAuthMaxBodyBytes+1))
	if err != nil || len(body) > mcpOAuthMaxBodyBytes {
		writeOAuthErr(w, http.StatusBadRequest, "invalid_client_metadata", "request body too large or unreadable")
		return
	}
	if err := json.Unmarshal(body, &req); err != nil {
		writeOAuthErr(w, http.StatusBadRequest, "invalid_client_metadata", "invalid JSON payload")
		return
	}
	if len(req.RedirectURIs) == 0 || len(req.RedirectURIs) > mcpOAuthMaxRedirects {
		writeOAuthErr(w, http.StatusBadRequest, "invalid_redirect_uri", "redirect_uris must contain between 1 and 20 URIs")
		return
	}
	cleanRedirects := make([]string, 0, len(req.RedirectURIs))
	for _, raw := range req.RedirectURIs {
		raw = strings.TrimSpace(raw)
		if !validOAuthRedirectURI(raw) {
			writeOAuthErr(w, http.StatusBadRequest, "invalid_redirect_uri", "redirect_uri must be https or loopback http with no fragment")
			return
		}
		cleanRedirects = append(cleanRedirects, raw)
	}

	authMethod := strings.TrimSpace(req.TokenEndpointAuthMethod)
	if authMethod == "" {
		authMethod = "none"
	}
	switch authMethod {
	case "none", "client_secret_post", "client_secret_basic":
	default:
		writeOAuthErr(w, http.StatusBadRequest, "invalid_client_metadata", "unsupported token_endpoint_auth_method")
		return
	}

	clientName := strings.TrimSpace(req.ClientName)
	if clientName == "" {
		clientName = "MCP Client"
	}
	if runes := []rune(clientName); len(runes) > mcpOAuthMaxClientName {
		clientName = string(runes[:mcpOAuthMaxClientName])
	}

	grantTypes := req.GrantTypes
	if len(grantTypes) == 0 {
		grantTypes = []string{"authorization_code", "refresh_token"}
	}
	responseTypes := req.ResponseTypes
	if len(responseTypes) == 0 {
		responseTypes = []string{"code"}
	}

	clientIDSuffix, err := randomHex(16)
	if err != nil {
		writeOAuthErr(w, http.StatusInternalServerError, "server_error", "failed to generate client_id")
		return
	}
	clientID := "mudp_" + clientIDSuffix

	var clientSecret, clientSecretHash string
	if authMethod != "none" {
		clientSecret, err = randomHex(32)
		if err != nil {
			writeOAuthErr(w, http.StatusInternalServerError, "server_error", "failed to generate client_secret")
			return
		}
		clientSecretHash = sha256Hex(clientSecret)
	}

	now := time.Now()
	client := store.MCPOAuthClient{
		ClientID:                clientID,
		ClientSecretHash:        clientSecretHash,
		ClientName:              clientName,
		RedirectURIs:            cleanRedirects,
		GrantTypes:              grantTypes,
		ResponseTypes:           responseTypes,
		TokenEndpointAuthMethod: authMethod,
		CreatedAt:               now.Format(time.RFC3339),
	}
	if err := a.db.CreateMCPOAuthClient(client); err != nil {
		writeOAuthErr(w, http.StatusInternalServerError, "server_error", "failed to persist client")
		return
	}

	resp := map[string]any{
		"client_id":                  client.ClientID,
		"client_id_issued_at":        now.Unix(),
		"client_name":                client.ClientName,
		"redirect_uris":              client.RedirectURIs,
		"grant_types":                client.GrantTypes,
		"response_types":             client.ResponseTypes,
		"token_endpoint_auth_method": client.TokenEndpointAuthMethod,
	}
	if clientSecret != "" {
		resp["client_secret"] = clientSecret
		resp["client_secret_expires_at"] = 0
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusCreated, resp)
}

// validOAuthRedirectURI enforces OAuth 2.1 redirect URI rules: only HTTPS URLs
// or loopback HTTP URLs (localhost, 127.0.0.1, ::1), with no fragment.
func validOAuthRedirectURI(raw string) bool {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme == "" || u.Host == "" || u.Fragment != "" {
		return false
	}
	switch strings.ToLower(u.Scheme) {
	case "https":
		return true
	case "http":
		host := strings.ToLower(u.Hostname())
		if host == "localhost" {
			return true
		}
		if ip := net.ParseIP(host); ip != nil && ip.IsLoopback() {
			return true
		}
		return false
	default:
		return false
	}
}

// --- Authorization & Consent Endpoint (OAuth 2.1 + PKCE) ---

type oauthAuthorizeParams struct {
	ClientID            string
	RedirectURI         string
	ResponseType        string
	Scope               string
	State               string
	CodeChallenge       string
	CodeChallengeMethod string
	Resource            string
}

// createPreRegisteredOAuthClient mints a confidential OAuth 2.1 client
// (client_id + client_secret) bound to a specific MCP token at token creation
// time, so users can paste the credentials directly into clients like Gemini.
func (a *App) createPreRegisteredOAuthClient(mcpTokenID int64, name string) (clientID, clientSecret string, err error) {
	idSuffix, err := randomHex(16)
	if err != nil {
		return "", "", err
	}
	clientID = "mudp_" + idSuffix
	clientSecret, err = randomHex(32)
	if err != nil {
		return "", "", err
	}
	name = strings.TrimSpace(name)
	if name == "" {
		name = "mudp MCP Client"
	}
	if runes := []rune(name); len(runes) > mcpOAuthMaxClientName {
		name = string(runes[:mcpOAuthMaxClientName])
	}
	client := store.MCPOAuthClient{
		ClientID:                clientID,
		ClientSecretHash:        sha256Hex(clientSecret),
		ClientName:              name,
		MCPTokenID:              mcpTokenID,
		RedirectURIs:            []string{},
		GrantTypes:              []string{"authorization_code", "refresh_token"},
		ResponseTypes:           []string{"code"},
		TokenEndpointAuthMethod: "client_secret_post",
		CreatedAt:               time.Now().Format(time.RFC3339),
	}
	if err := a.db.CreateMCPOAuthClient(client); err != nil {
		return "", "", err
	}
	return clientID, clientSecret, nil
}

func (a *App) validateAuthorizeRequest(p oauthAuthorizeParams) (store.MCPOAuthClient, string, bool) {
	if a.db == nil {
		return store.MCPOAuthClient{}, "authorization service unavailable", false
	}
	if p.ClientID == "" || p.RedirectURI == "" {
		return store.MCPOAuthClient{}, "client_id and redirect_uri are required", false
	}
	client, err := a.db.MCPOAuthClientByID(p.ClientID)
	if err != nil {
		return store.MCPOAuthClient{}, "unknown client_id", false
	}
	// Pre-registered token-bound clients (created alongside an MCP token) do
	// not know the caller's callback URL ahead of time, so they accept any
	// valid HTTPS or loopback HTTP redirect_uri (still shown on the consent
	// screen and bound to the authorization code). Dynamically registered
	// clients must match one of their registered redirect_uris verbatim.
	if client.MCPTokenID > 0 && len(client.RedirectURIs) == 0 {
		if !validOAuthRedirectURI(p.RedirectURI) {
			return store.MCPOAuthClient{}, "redirect_uri must be https or loopback http with no fragment", false
		}
		return client, "", true
	}
	matched := false
	for _, allowed := range client.RedirectURIs {
		if allowed == p.RedirectURI {
			matched = true
			break
		}
	}
	if !matched {
		return store.MCPOAuthClient{}, "redirect_uri is not registered for this client", false
	}
	return client, "", true
}

func setOAuthAuthorizeCSP(w http.ResponseWriter, redirectURI string) {
	// Chromium checks CSP form-action on 302 redirects after a POST form
	// submission; SecurityHeaders sets form-action 'self', which would block
	// redirecting back to https://oauth-redirect.googleusercontent.com/...
	formAction := "'self'"
	if u, err := url.Parse(redirectURI); err == nil && u.Scheme != "" && u.Host != "" {
		formAction += " " + u.Scheme + "://" + u.Host
	}
	w.Header().Set("Content-Security-Policy",
		"default-src 'none'; style-src 'unsafe-inline'; script-src 'none'; object-src 'none'; base-uri 'none'; frame-ancestors 'none'; form-action "+formAction)
}

func oauthPKCEValid(client store.MCPOAuthClient, challenge, method string) bool {
	if challenge != "" {
		return method == "S256"
	}
	// Public clients must always use PKCE S256 (OAuth 2.1); confidential
	// clients with a client_secret may omit PKCE if the caller doesn't send it.
	return client.ClientSecretHash != ""
}

func (a *App) mcpOAuthAuthorizeGet(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	p := oauthAuthorizeParams{
		ClientID:            strings.TrimSpace(q.Get("client_id")),
		RedirectURI:         strings.TrimSpace(q.Get("redirect_uri")),
		ResponseType:        strings.TrimSpace(q.Get("response_type")),
		Scope:               strings.TrimSpace(q.Get("scope")),
		State:               q.Get("state"),
		CodeChallenge:       strings.TrimSpace(q.Get("code_challenge")),
		CodeChallengeMethod: strings.TrimSpace(q.Get("code_challenge_method")),
		Resource:            strings.TrimSpace(q.Get("resource")),
	}
	client, errMsg, ok := a.validateAuthorizeRequest(p)
	if !ok {
		setOAuthAuthorizeCSP(w, "")
		renderOAuthErrorPage(w, http.StatusBadRequest, errMsg)
		return
	}
	if p.ResponseType != "code" {
		redirectOAuthError(w, r, p.RedirectURI, "unsupported_response_type", "response_type must be code", p.State)
		return
	}
	if !oauthPKCEValid(client, p.CodeChallenge, p.CodeChallengeMethod) {
		redirectOAuthError(w, r, p.RedirectURI, "invalid_request", "PKCE S256 code_challenge is required", p.State)
		return
	}
	if p.Scope == "" {
		p.Scope = mcpOAuthDefaultScope
	}

	csrfToken, err := a.issueOAuthFormToken(p)
	if err != nil {
		setOAuthAuthorizeCSP(w, "")
		renderOAuthErrorPage(w, http.StatusInternalServerError, "failed to initialize authorization session")
		return
	}

	var (
		tokInfo     *mcpTokenResolved
		resourceErr string
	)
	if rawTok := extractMCPTokenFromResource(p.Resource); rawTok != "" {
		tok, reason := a.resolveMCPTokenForOAuth(r.Context(), r, rawTok)
		if reason != "" {
			resourceErr = reason
		} else {
			tokInfo = &tok
		}
	} else if client.MCPTokenID > 0 {
		tok, reason := a.resolveMCPTokenByIDForOAuth(r.Context(), r, client.MCPTokenID)
		if reason != "" {
			resourceErr = reason
		} else {
			tokInfo = &tok
		}
	}

	setOAuthAuthorizeCSP(w, p.RedirectURI)
	renderOAuthConsentPage(w, http.StatusOK, oauthConsentData{
		ClientName:   client.ClientName,
		RedirectHost: hostOf(p.RedirectURI),
		Params:       p,
		CSRFToken:    csrfToken,
		Token:        tokInfo,
		NeedMCPToken: tokInfo == nil && client.MCPTokenID == 0,
		Error:        resourceErr,
	})
}

func (a *App) mcpOAuthAuthorizePost(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		setOAuthAuthorizeCSP(w, "")
		renderOAuthErrorPage(w, http.StatusBadRequest, "invalid form submission")
		return
	}
	p := oauthAuthorizeParams{
		ClientID:            strings.TrimSpace(r.PostFormValue("client_id")),
		RedirectURI:         strings.TrimSpace(r.PostFormValue("redirect_uri")),
		ResponseType:        strings.TrimSpace(r.PostFormValue("response_type")),
		Scope:               strings.TrimSpace(r.PostFormValue("scope")),
		State:               r.PostFormValue("state"),
		CodeChallenge:       strings.TrimSpace(r.PostFormValue("code_challenge")),
		CodeChallengeMethod: strings.TrimSpace(r.PostFormValue("code_challenge_method")),
		Resource:            strings.TrimSpace(r.PostFormValue("resource")),
	}
	client, errMsg, ok := a.validateAuthorizeRequest(p)
	if !ok {
		setOAuthAuthorizeCSP(w, "")
		renderOAuthErrorPage(w, http.StatusBadRequest, errMsg)
		return
	}
	setOAuthAuthorizeCSP(w, p.RedirectURI)

	if p.ResponseType != "code" || !oauthPKCEValid(client, p.CodeChallenge, p.CodeChallengeMethod) {
		redirectOAuthError(w, r, p.RedirectURI, "invalid_request", "invalid authorization parameters", p.State)
		return
	}
	if p.Scope == "" {
		p.Scope = mcpOAuthDefaultScope
	}

	if !a.verifyOAuthFormToken(r.PostFormValue("csrf_token"), p) {
		renderOAuthErrorPage(w, http.StatusForbidden, "invalid or expired authorization form; please retry from your MCP client")
		return
	}

	if strings.EqualFold(strings.TrimSpace(r.PostFormValue("action")), "deny") {
		redirectOAuthError(w, r, p.RedirectURI, "access_denied", "user denied the authorization request", p.State)
		return
	}

	reRender := func(msg string, tok *mcpTokenResolved) {
		csrfToken, _ := a.issueOAuthFormToken(p)
		renderOAuthConsentPage(w, http.StatusUnauthorized, oauthConsentData{
			ClientName:   client.ClientName,
			RedirectHost: hostOf(p.RedirectURI),
			Params:       p,
			CSRFToken:    csrfToken,
			Token:        tok,
			NeedMCPToken: tok == nil && client.MCPTokenID == 0,
			Error:        msg,
		})
	}

	var (
		tok    mcpTokenResolved
		reason string
	)
	rawTok := extractMCPTokenFromResource(p.Resource)
	if rawTok == "" {
		rawTok = extractMCPTokenInput(r.PostFormValue("mcp_token"))
	}
	if rawTok != "" {
		tok, reason = a.resolveMCPTokenForOAuth(r.Context(), r, rawTok)
	} else if client.MCPTokenID > 0 {
		tok, reason = a.resolveMCPTokenByIDForOAuth(r.Context(), r, client.MCPTokenID)
	} else {
		reRender("MCP token is required.", nil)
		return
	}
	if reason != "" {
		if isRemoteMCP(r) {
			a.recordMcpAttack(r, "oauth authorize: "+reason)
		}
		reRender(reason, nil)
		return
	}

	externalKey := strings.TrimSpace(r.PostFormValue("external_key"))
	username := strings.TrimSpace(r.PostFormValue("username"))
	password := r.PostFormValue("password")

	if err := a.authenticateOAuthConsent(client, tok, externalKey, username, password); err != nil {
		if isRemoteMCP(r) {
			a.recordMcpAttack(r, "oauth authorize: "+err.Error())
		}
		reRender(err.Error(), &tok)
		return
	}

	code, err := randomHex(32)
	if err != nil {
		renderOAuthErrorPage(w, http.StatusInternalServerError, "failed to generate authorization code")
		return
	}
	now := time.Now()
	oauthCode := store.MCPOAuthCode{
		CodeHash:            sha256Hex(code),
		ClientID:            client.ClientID,
		MCPTokenID:          tok.ID,
		RedirectURI:         p.RedirectURI,
		CodeChallenge:       p.CodeChallenge,
		CodeChallengeMethod: p.CodeChallengeMethod,
		Scope:               p.Scope,
		Resource:            p.Resource,
		ExpiresAt:           now.Add(mcpOAuthCodeTTL).Format(time.RFC3339),
		CreatedAt:           now.Format(time.RFC3339),
	}
	if err := a.db.CreateMCPOAuthCode(oauthCode); err != nil {
		renderOAuthErrorPage(w, http.StatusInternalServerError, "failed to store authorization code")
		return
	}
	_ = a.db.PruneExpiredMCPOAuth()

	u, _ := url.Parse(p.RedirectURI)
	q := u.Query()
	q.Set("code", code)
	if p.State != "" {
		q.Set("state", p.State)
	}
	u.RawQuery = q.Encode()
	http.Redirect(w, r, u.String(), http.StatusFound)
}

func (a *App) authenticateOAuthConsent(client store.MCPOAuthClient, tok mcpTokenResolved, externalKey, username, password string) error {
	if externalKey != "" {
		hash := sha256Hex(externalKey)
		if tok.externalKeyHash != "" && subtle.ConstantTimeCompare([]byte(hash), []byte(tok.externalKeyHash)) == 1 {
			return nil
		}
		if client.MCPTokenID == tok.ID && client.ClientSecretHash != "" &&
			subtle.ConstantTimeCompare([]byte(hash), []byte(client.ClientSecretHash)) == 1 {
			return nil
		}
		if tok.externalKeyHash == "" && (client.MCPTokenID != tok.ID || client.ClientSecretHash == "") {
			return errors.New("no key is configured for this token; sign in with your mudp username and password")
		}
		return errors.New("invalid key")
	}
	if username != "" || password != "" {
		if username == "" || password == "" {
			return errors.New("both username and password are required")
		}
		u, err := a.db.Authenticate(username, password)
		if err != nil {
			return errors.New("invalid username or password")
		}
		if u.Disabled || isPending(u) || !canMutate(u) {
			return errors.New("account is not permitted to authorize MCP access")
		}
		if u.Role != store.RoleAdmin && u.ID != tok.OwnerID {
			return errors.New("you do not own this MCP token")
		}
		return nil
	}
	return errors.New("enter your OAuth Client Secret / External Key, or mudp username and password")
}

// resolveMCPTokenForOAuth resolves a raw MCP token and applies the same
// container, owner, and (on remote) safe-network checks as resolveMcpContainer.
func (a *App) resolveMCPTokenForOAuth(ctx context.Context, r *http.Request, rawToken string) (mcpTokenResolved, string) {
	tok, err := a.resolveMCPToken(rawToken)
	if err != nil {
		return mcpTokenResolved{}, "invalid or expired MCP token"
	}
	return a.validateMCPTokenForOAuth(ctx, r, tok)
}

func (a *App) resolveMCPTokenByIDForOAuth(ctx context.Context, r *http.Request, mcpTokenID int64) (mcpTokenResolved, string) {
	t, err := a.db.MCPTokenByID(mcpTokenID)
	if err != nil || t.Expired() {
		return mcpTokenResolved{}, "invalid or expired MCP token"
	}
	tok := mcpTokenResolved{
		ID:              t.ID,
		ContainerID:     t.ContainerID,
		ContainerName:   t.ContainerName,
		OwnerID:         t.OwnerID,
		Label:           t.Label,
		externalKeyHash: t.ExternalKeyHash,
	}
	return a.validateMCPTokenForOAuth(ctx, r, tok)
}

func (a *App) validateMCPTokenForOAuth(ctx context.Context, r *http.Request, tok mcpTokenResolved) (mcpTokenResolved, string) {
	if a.docker != nil {
		if owner := a.docker.ManagedOwner(ctx, tok.ContainerID); owner == "" {
			return mcpTokenResolved{}, "container is no longer managed"
		}
	}
	owner, err := a.db.UserByID(tok.OwnerID)
	if err != nil || owner == nil || owner.Disabled || isPending(owner) || !canMutate(owner) {
		return mcpTokenResolved{}, "token owner is no longer permitted"
	}
	if isRemoteMCP(r) && a.docker != nil {
		if ok, reason := a.remoteMCPAllowed(ctx, tok.ContainerID); !ok {
			return mcpTokenResolved{}, reason
		}
	}
	return tok, ""
}

// --- Token Endpoint (OAuth 2.1 authorization_code + refresh_token) ---

func (a *App) mcpOAuthToken(w http.ResponseWriter, r *http.Request) {
	setMCPOAuthCORS(w)
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Pragma", "no-cache")

	if a.db == nil {
		writeOAuthErr(w, http.StatusInternalServerError, "server_error", "storage unavailable")
		return
	}

	params, err := parseOAuthFormOrJSON(r)
	if err != nil {
		writeOAuthErr(w, http.StatusBadRequest, "invalid_request", err.Error())
		return
	}

	client, err := a.authenticateOAuthClient(r, params)
	if err != nil {
		w.Header().Set("WWW-Authenticate", `Basic realm="mudp-oauth"`)
		writeOAuthErr(w, http.StatusUnauthorized, "invalid_client", err.Error())
		return
	}

	grantType := params.Get("grant_type")
	switch grantType {
	case "authorization_code":
		a.mcpOAuthTokenExchangeCode(w, r, client, params)
	case "refresh_token":
		a.mcpOAuthTokenRefresh(w, r, client, params)
	default:
		writeOAuthErr(w, http.StatusBadRequest, "unsupported_grant_type", "grant_type must be authorization_code or refresh_token")
	}
}

func (a *App) mcpOAuthTokenExchangeCode(w http.ResponseWriter, r *http.Request, client store.MCPOAuthClient, params url.Values) {
	code := strings.TrimSpace(params.Get("code"))
	redirectURI := strings.TrimSpace(params.Get("redirect_uri"))
	codeVerifier := strings.TrimSpace(params.Get("code_verifier"))
	resource := strings.TrimSpace(params.Get("resource"))
	if code == "" || redirectURI == "" {
		writeOAuthErr(w, http.StatusBadRequest, "invalid_request", "code and redirect_uri are required")
		return
	}

	stored, err := a.db.ConsumeMCPOAuthCode(sha256Hex(code))
	if err != nil || stored.Expired() {
		writeOAuthErr(w, http.StatusBadRequest, "invalid_grant", "authorization code is invalid or expired")
		return
	}
	if stored.ClientID != client.ClientID || stored.RedirectURI != redirectURI {
		writeOAuthErr(w, http.StatusBadRequest, "invalid_grant", "authorization code does not match client or redirect_uri")
		return
	}
	if stored.CodeChallenge != "" {
		if !verifyPKCES256(codeVerifier, stored.CodeChallenge) {
			writeOAuthErr(w, http.StatusBadRequest, "invalid_grant", "PKCE code_verifier verification failed")
			return
		}
	} else if client.ClientSecretHash == "" {
		writeOAuthErr(w, http.StatusBadRequest, "invalid_grant", "PKCE code_verifier is required")
		return
	}
	if resource != "" && stored.Resource != "" && !oauthResourceMatches(resource, stored.Resource) {
		writeOAuthErr(w, http.StatusBadRequest, "invalid_target", "resource parameter does not match authorized resource")
		return
	}
	if err := a.verifyMCPTokenActiveByID(r.Context(), r, stored.MCPTokenID); err != nil {
		writeOAuthErr(w, http.StatusBadRequest, "invalid_grant", err.Error())
		return
	}

	accessToken, err := randomHex(32)
	if err != nil {
		writeOAuthErr(w, http.StatusInternalServerError, "server_error", "failed to generate access token")
		return
	}
	refreshToken, err := randomHex(32)
	if err != nil {
		writeOAuthErr(w, http.StatusInternalServerError, "server_error", "failed to generate refresh token")
		return
	}

	now := time.Now()
	tokRow := store.MCPOAuthToken{
		AccessTokenHash:  sha256Hex(accessToken),
		RefreshTokenHash: sha256Hex(refreshToken),
		ClientID:         client.ClientID,
		MCPTokenID:       stored.MCPTokenID,
		Scope:            stored.Scope,
		Resource:         stored.Resource,
		AccessExpiresAt:  now.Add(mcpOAuthAccessTTL).Format(time.RFC3339),
		RefreshExpiresAt: now.Add(mcpOAuthRefreshTTL).Format(time.RFC3339),
		CreatedAt:        now.Format(time.RFC3339),
	}
	if _, err := a.db.CreateMCPOAuthToken(tokRow); err != nil {
		writeOAuthErr(w, http.StatusInternalServerError, "server_error", "failed to store oauth token")
		return
	}
	_ = a.db.PruneExpiredMCPOAuth()

	writeJSON(w, http.StatusOK, map[string]any{
		"access_token":  accessToken,
		"token_type":    "Bearer",
		"expires_in":    int(mcpOAuthAccessTTL.Seconds()),
		"refresh_token": refreshToken,
		"scope":         stored.Scope,
	})
}

func (a *App) mcpOAuthTokenRefresh(w http.ResponseWriter, r *http.Request, client store.MCPOAuthClient, params url.Values) {
	refreshToken := strings.TrimSpace(params.Get("refresh_token"))
	if refreshToken == "" {
		writeOAuthErr(w, http.StatusBadRequest, "invalid_request", "refresh_token is required")
		return
	}
	stored, err := a.db.MCPOAuthTokenByRefreshHash(sha256Hex(refreshToken))
	if err != nil || stored.RefreshExpired() {
		writeOAuthErr(w, http.StatusBadRequest, "invalid_grant", "refresh token is invalid or expired")
		return
	}
	if stored.ClientID != client.ClientID {
		writeOAuthErr(w, http.StatusBadRequest, "invalid_grant", "refresh token does not belong to this client")
		return
	}
	if err := a.verifyMCPTokenActiveByID(r.Context(), r, stored.MCPTokenID); err != nil {
		_ = a.db.RevokeMCPOAuthTokenByHash(stored.RefreshTokenHash)
		writeOAuthErr(w, http.StatusBadRequest, "invalid_grant", err.Error())
		return
	}

	newAccessToken, err := randomHex(32)
	if err != nil {
		writeOAuthErr(w, http.StatusInternalServerError, "server_error", "failed to generate access token")
		return
	}
	now := time.Now()
	newAccessExp := now.Add(mcpOAuthAccessTTL).Format(time.RFC3339)
	newRefreshExp := now.Add(mcpOAuthRefreshTTL).Format(time.RFC3339)
	if err := a.db.RefreshMCPOAuthToken(stored.ID, sha256Hex(newAccessToken), newAccessExp, newRefreshExp); err != nil {
		writeOAuthErr(w, http.StatusInternalServerError, "server_error", "failed to refresh token")
		return
	}

	// Persistent linking: return the exact same refresh_token while extending
	// its expiry on the server, as recommended by Gemini's OAuth 2.1 guide.
	writeJSON(w, http.StatusOK, map[string]any{
		"access_token":  newAccessToken,
		"token_type":    "Bearer",
		"expires_in":    int(mcpOAuthAccessTTL.Seconds()),
		"refresh_token": refreshToken,
		"scope":         stored.Scope,
	})
}

func (a *App) verifyMCPTokenActiveByID(ctx context.Context, r *http.Request, mcpTokenID int64) error {
	tok, err := a.db.MCPTokenByID(mcpTokenID)
	if err != nil || tok.Expired() {
		return errors.New("underlying MCP token is no longer valid")
	}
	owner, err := a.db.UserByID(tok.OwnerID)
	if err != nil || owner == nil || owner.Disabled || isPending(owner) || !canMutate(owner) {
		return errors.New("token owner is no longer permitted")
	}
	if a.docker != nil {
		if managedOwner := a.docker.ManagedOwner(ctx, tok.ContainerID); managedOwner == "" {
			return errors.New("container is no longer managed")
		}
		if isRemoteMCP(r) {
			if ok, reason := a.remoteMCPAllowed(ctx, tok.ContainerID); !ok {
				return errors.New(reason)
			}
		}
	}
	return nil
}

// --- Revocation Endpoint (RFC 7009) ---

func (a *App) mcpOAuthRevoke(w http.ResponseWriter, r *http.Request) {
	setMCPOAuthCORS(w)
	w.Header().Set("Cache-Control", "no-store")
	if a.db == nil {
		w.WriteHeader(http.StatusOK)
		return
	}
	params, err := parseOAuthFormOrJSON(r)
	if err == nil {
		if token := strings.TrimSpace(params.Get("token")); token != "" {
			_ = a.db.RevokeMCPOAuthTokenByHash(sha256Hex(token))
		}
	}
	w.WriteHeader(http.StatusOK)
}

// --- Helpers ---

func (a *App) authenticateOAuthClient(r *http.Request, params url.Values) (store.MCPOAuthClient, error) {
	clientID, clientSecret, hasBasic := r.BasicAuth()
	if !hasBasic {
		clientID = strings.TrimSpace(params.Get("client_id"))
		clientSecret = params.Get("client_secret")
	}
	if clientID == "" {
		return store.MCPOAuthClient{}, errors.New("client_id is required")
	}
	client, err := a.db.MCPOAuthClientByID(clientID)
	if err != nil {
		return store.MCPOAuthClient{}, errors.New("unknown client")
	}
	if client.ClientSecretHash != "" {
		if clientSecret == "" || subtle.ConstantTimeCompare([]byte(sha256Hex(clientSecret)), []byte(client.ClientSecretHash)) != 1 {
			return store.MCPOAuthClient{}, errors.New("invalid client credentials")
		}
	}
	return client, nil
}

func verifyPKCES256(verifier, challenge string) bool {
	if len(verifier) < 43 || len(verifier) > 128 || challenge == "" {
		return false
	}
	sum := sha256.Sum256([]byte(verifier))
	computed := base64.RawURLEncoding.EncodeToString(sum[:])
	return subtle.ConstantTimeCompare([]byte(computed), []byte(challenge)) == 1
}

func oauthResourceMatches(a, b string) bool {
	return strings.TrimRight(a, "/") == strings.TrimRight(b, "/")
}

func parseOAuthFormOrJSON(r *http.Request) (url.Values, error) {
	body, err := io.ReadAll(io.LimitReader(r.Body, mcpOAuthMaxBodyBytes+1))
	if err != nil {
		return nil, errors.New("unable to read request body")
	}
	if len(body) > mcpOAuthMaxBodyBytes {
		return nil, errors.New("request body too large")
	}
	ct := strings.ToLower(strings.TrimSpace(r.Header.Get("Content-Type")))
	if strings.HasPrefix(ct, "application/json") {
		var m map[string]any
		if err := json.Unmarshal(body, &m); err != nil {
			return nil, errors.New("invalid JSON body")
		}
		vals := url.Values{}
		for k, v := range m {
			if s, ok := v.(string); ok {
				vals.Set(k, s)
			}
		}
		return vals, nil
	}
	vals, err := url.ParseQuery(string(body))
	if err != nil {
		return nil, errors.New("invalid form body")
	}
	return vals, nil
}

func extractMCPTokenFromResource(resource string) string {
	resource = strings.TrimSpace(resource)
	if resource == "" {
		return ""
	}
	u, err := url.Parse(resource)
	if err != nil {
		return ""
	}
	const prefix = "/mcp/"
	if !strings.HasPrefix(u.Path, prefix) {
		return ""
	}
	rest := strings.TrimPrefix(u.Path, prefix)
	if slash := strings.IndexByte(rest, '/'); slash >= 0 {
		rest = rest[:slash]
	}
	return strings.TrimSpace(rest)
}

func extractMCPTokenInput(input string) string {
	input = strings.TrimSpace(input)
	if input == "" {
		return ""
	}
	if strings.Contains(input, "://") || strings.HasPrefix(input, "/mcp/") {
		if tok := extractMCPTokenFromResource(input); tok != "" {
			return tok
		}
	}
	return input
}

func hostOf(rawURL string) string {
	u, err := url.Parse(rawURL)
	if err != nil {
		return rawURL
	}
	return u.Host
}

func randomHex(nBytes int) (string, error) {
	b := make([]byte, nBytes)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

var (
	mcpOAuthFallbackOnce   sync.Once
	mcpOAuthFallbackSecret []byte
)

func (a *App) oauthFormSecret() []byte {
	if a.cfg.SessionSecret != "" {
		return []byte(a.cfg.SessionSecret)
	}
	mcpOAuthFallbackOnce.Do(func() {
		b := make([]byte, 32)
		_, _ = rand.Read(b)
		mcpOAuthFallbackSecret = b
	})
	return mcpOAuthFallbackSecret
}

func (a *App) signOAuthFormToken(exp, nonce string, p oauthAuthorizeParams) string {
	m := hmac.New(sha256.New, a.oauthFormSecret())
	m.Write([]byte("mudp-oauth-consent\x00"))
	m.Write([]byte(exp))
	m.Write([]byte{0})
	m.Write([]byte(nonce))
	m.Write([]byte{0})
	m.Write([]byte(p.ClientID))
	m.Write([]byte{0})
	m.Write([]byte(p.RedirectURI))
	m.Write([]byte{0})
	m.Write([]byte(p.State))
	m.Write([]byte{0})
	m.Write([]byte(p.CodeChallenge))
	return hex.EncodeToString(m.Sum(nil))
}

// issueOAuthFormToken mints a stateless HMAC-signed form token bound to the
// OAuth authorization parameters. Avoiding browser cookies prevents failures in
// embedded WebViews, third-party-cookie-blocked browsers, multi-tab flows, and
// reverse proxies that drop or mismatch Set-Cookie.
func (a *App) issueOAuthFormToken(p oauthAuthorizeParams) (string, error) {
	nonce, err := randomHex(16)
	if err != nil {
		return "", err
	}
	exp := strconv.FormatInt(time.Now().Add(mcpOAuthFormTTL).Unix(), 10)
	sig := a.signOAuthFormToken(exp, nonce, p)
	return exp + "." + nonce + "." + sig, nil
}

func (a *App) verifyOAuthFormToken(formToken string, p oauthAuthorizeParams) bool {
	parts := strings.Split(strings.TrimSpace(formToken), ".")
	if len(parts) != 3 || parts[0] == "" || parts[1] == "" || parts[2] == "" {
		return false
	}
	exp, err := strconv.ParseInt(parts[0], 10, 64)
	if err != nil || exp < time.Now().Unix() {
		return false
	}
	expected := a.signOAuthFormToken(parts[0], parts[1], p)
	return hmac.Equal([]byte(parts[2]), []byte(expected))
}

func writeOAuthErr(w http.ResponseWriter, status int, code, desc string) {
	writeJSON(w, status, map[string]string{
		"error":             code,
		"error_description": desc,
	})
}

func redirectOAuthError(w http.ResponseWriter, r *http.Request, redirectURI, code, desc, state string) {
	u, err := url.Parse(redirectURI)
	if err != nil {
		renderOAuthErrorPage(w, http.StatusBadRequest, desc)
		return
	}
	q := u.Query()
	q.Set("error", code)
	if desc != "" {
		q.Set("error_description", desc)
	}
	if state != "" {
		q.Set("state", state)
	}
	u.RawQuery = q.Encode()
	http.Redirect(w, r, u.String(), http.StatusFound)
}

// --- Self-contained HTML Consent & Error Templates ---

type oauthConsentData struct {
	ClientName   string
	RedirectHost string
	Params       oauthAuthorizeParams
	CSRFToken    string
	Token        *mcpTokenResolved
	NeedMCPToken bool
	Error        string
}

var oauthConsentTmpl = template.Must(template.New("oauth_consent").Parse(`<!doctype html>
<html lang="en">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width,initial-scale=1">
<title>Authorize MCP Access — mudp</title>
<style>
  :root { color-scheme: light dark; }
  body { margin: 0; font-family: -apple-system, BlinkMacSystemFont, "Segoe UI", Roboto, sans-serif; background: #0f172a; color: #e2e8f0; min-height: 100vh; display: flex; align-items: center; justify-content: center; padding: 20px; box-sizing: border-box; }
  .card { width: 100%; max-width: 440px; background: #1e293b; border: 1px solid #334155; border-radius: 14px; padding: 26px 28px; box-shadow: 0 20px 50px rgba(0,0,0,0.45); }
  h1 { margin: 0 0 8px; font-size: 20px; font-weight: 650; color: #f8fafc; }
  p.sub { margin: 0 0 18px; font-size: 13.5px; color: #94a3b8; line-height: 1.5; }
  .meta { background: #0f172a; border: 1px solid #334155; border-radius: 10px; padding: 12px 14px; margin-bottom: 18px; font-size: 13px; }
  .meta-row { display: flex; justify-content: space-between; gap: 12px; padding: 4px 0; }
  .meta-row span:first-child { color: #94a3b8; }
  .meta-row strong { color: #f1f5f9; word-break: break-all; text-align: right; }
  .err { background: rgba(239,68,68,0.14); border: 1px solid rgba(239,68,68,0.45); color: #fca5a5; border-radius: 8px; padding: 10px 12px; font-size: 13px; margin-bottom: 16px; }
  label { display: block; font-size: 12.5px; font-weight: 600; color: #cbd5e1; margin: 12px 0 6px; }
  input[type=text], input[type=password] { width: 100%; box-sizing: border-box; padding: 10px 12px; border-radius: 8px; border: 1px solid #475569; background: #0f172a; color: #f8fafc; font-size: 14px; }
  input:focus { outline: 2px solid #3b82f6; border-color: #3b82f6; }
  .divider { display: flex; align-items: center; gap: 10px; margin: 16px 0 8px; color: #64748b; font-size: 12px; }
  .divider::before, .divider::after { content: ""; flex: 1; height: 1px; background: #334155; }
  .hint { font-size: 12px; color: #94a3b8; margin: 4px 0 0; }
  .actions { display: flex; gap: 10px; margin-top: 22px; }
  button { flex: 1; padding: 10px 14px; border-radius: 8px; border: 1px solid transparent; font-size: 14px; font-weight: 600; cursor: pointer; }
  button.primary { background: #3b82f6; color: #fff; }
  button.primary:hover { background: #2563eb; }
  button.secondary { background: transparent; border-color: #475569; color: #cbd5e1; }
  button.secondary:hover { background: #334155; }
</style>
</head>
<body>
<div class="card">
  <h1>Authorize MCP Access</h1>
  <p class="sub"><strong>{{.ClientName}}</strong> wants to connect to your mudp container via MCP.</p>
  <div class="meta">
    <div class="meta-row"><span>Client</span><strong>{{.ClientName}}</strong></div>
    <div class="meta-row"><span>Redirect Host</span><strong>{{.RedirectHost}}</strong></div>
    {{if .Token}}
    <div class="meta-row"><span>Container</span><strong>{{.Token.ContainerName}}</strong></div>
    {{if .Token.Label}}<div class="meta-row"><span>Token Label</span><strong>{{.Token.Label}}</strong></div>{{end}}
    {{end}}
    <div class="meta-row"><span>Scope</span><strong>{{.Params.Scope}}</strong></div>
  </div>
  {{if .Error}}<div class="err">{{.Error}}</div>{{end}}
  <form method="post" action="/oauth/authorize" autocomplete="off">
    <input type="hidden" name="csrf_token" value="{{.CSRFToken}}">
    <input type="hidden" name="client_id" value="{{.Params.ClientID}}">
    <input type="hidden" name="redirect_uri" value="{{.Params.RedirectURI}}">
    <input type="hidden" name="response_type" value="{{.Params.ResponseType}}">
    <input type="hidden" name="scope" value="{{.Params.Scope}}">
    <input type="hidden" name="state" value="{{.Params.State}}">
    <input type="hidden" name="code_challenge" value="{{.Params.CodeChallenge}}">
    <input type="hidden" name="code_challenge_method" value="{{.Params.CodeChallengeMethod}}">
    <input type="hidden" name="resource" value="{{.Params.Resource}}">
    {{if .NeedMCPToken}}
    <label for="mcp_token">MCP Token or Endpoint URL</label>
    <input id="mcp_token" name="mcp_token" type="text" placeholder="Paste your MCP token or /mcp/{token} URL">
    {{end}}
    <label for="external_key">OAuth Client Secret / External Key (Recommended)</label>
    <input id="external_key" name="external_key" type="password" placeholder="Paste the OAuth Client Secret or External Key">
    <p class="hint">Shown when creating the MCP token in mudp. Works for both local and Feishu SSO accounts.</p>
    <div class="divider">OR sign in with mudp account</div>
    <label for="username">Username</label>
    <input id="username" name="username" type="text" placeholder="mudp username">
    <label for="password">Password</label>
    <input id="password" name="password" type="password" placeholder="mudp password">
    <div class="actions">
      <button type="submit" name="action" value="deny" class="secondary">Deny</button>
      <button type="submit" name="action" value="approve" class="primary">Authorize</button>
    </div>
  </form>
</div>
</body>
</html>`))

var oauthErrorTmpl = template.Must(template.New("oauth_error").Parse(`<!doctype html>
<html lang="en">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width,initial-scale=1">
<title>Authorization Error — mudp</title>
<style>
  body { margin: 0; font-family: -apple-system, BlinkMacSystemFont, "Segoe UI", Roboto, sans-serif; background: #0f172a; color: #e2e8f0; min-height: 100vh; display: flex; align-items: center; justify-content: center; padding: 20px; }
  .card { max-width: 420px; background: #1e293b; border: 1px solid #334155; border-radius: 14px; padding: 26px 28px; }
  h1 { margin: 0 0 10px; font-size: 19px; color: #fca5a5; }
  p { margin: 0; font-size: 14px; color: #cbd5e1; line-height: 1.5; }
</style>
</head>
<body>
<div class="card">
  <h1>Authorization Error</h1>
  <p>{{.}}</p>
</div>
</body>
</html>`))

func renderOAuthConsentPage(w http.ResponseWriter, status int, data oauthConsentData) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = oauthConsentTmpl.Execute(w, data)
}

func renderOAuthErrorPage(w http.ResponseWriter, status int, msg string) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = oauthErrorTmpl.Execute(w, msg)
}
