package store

import (
	"database/sql"
	"encoding/json"
	"errors"
	"time"
)

// MCPOAuthClient represents an OAuth 2.1 client authorized to initiate MCP
// OAuth flows — either dynamically registered (RFC 7591, MCPTokenID == 0) or
// pre-registered when an MCP token is created (MCPTokenID > 0).
type MCPOAuthClient struct {
	ClientID                string   `json:"client_id"`
	ClientSecretHash        string   `json:"-"`
	ClientName              string   `json:"client_name"`
	MCPTokenID              int64    `json:"-"`
	RedirectURIs            []string `json:"redirect_uris"`
	GrantTypes              []string `json:"grant_types"`
	ResponseTypes           []string `json:"response_types"`
	TokenEndpointAuthMethod string   `json:"token_endpoint_auth_method"`
	CreatedAt               string   `json:"created_at"`
}

// MCPOAuthCode represents a short-lived, single-use authorization code bound
// to a specific OAuth client, PKCE challenge, and target MCP container token.
type MCPOAuthCode struct {
	CodeHash            string
	ClientID            string
	MCPTokenID          int64
	RedirectURI         string
	CodeChallenge       string
	CodeChallengeMethod string
	Scope               string
	Resource            string
	ExpiresAt           string
	CreatedAt           string
}

// Expired reports whether the authorization code has passed its expiry.
func (c MCPOAuthCode) Expired() bool {
	if c.ExpiresAt == "" {
		return true
	}
	ts, err := time.Parse(time.RFC3339, c.ExpiresAt)
	if err != nil {
		return true
	}
	return time.Now().After(ts)
}

// MCPOAuthToken represents an issued OAuth 2.1 access + refresh token pair
// bound to a specific MCP container token. Only SHA-256 hashes are persisted.
type MCPOAuthToken struct {
	ID               int64
	AccessTokenHash  string
	RefreshTokenHash string
	ClientID         string
	MCPTokenID       int64
	Scope            string
	Resource         string
	AccessExpiresAt  string
	RefreshExpiresAt string
	CreatedAt        string
}

// AccessExpired reports whether the access token has expired.
func (t MCPOAuthToken) AccessExpired() bool {
	if t.AccessExpiresAt == "" {
		return true
	}
	ts, err := time.Parse(time.RFC3339, t.AccessExpiresAt)
	if err != nil {
		return true
	}
	return time.Now().After(ts)
}

// RefreshExpired reports whether the refresh token has expired.
func (t MCPOAuthToken) RefreshExpired() bool {
	if t.RefreshExpiresAt == "" {
		return true
	}
	ts, err := time.Parse(time.RFC3339, t.RefreshExpiresAt)
	if err != nil {
		return true
	}
	return time.Now().After(ts)
}

func migrateCreateMCPOAuthTables(db executor) error {
	stmts := []string{
		`create table if not exists mcp_oauth_clients (
			client_id text primary key,
			client_secret_hash text not null default '',
			client_name text not null default '',
			mcp_token_id integer references mcp_tokens(id) on delete cascade,
			redirect_uris_json text not null,
			grant_types_json text not null,
			response_types_json text not null,
			token_endpoint_auth_method text not null default 'none',
			created_at text not null
		)`,
		`create table if not exists mcp_oauth_codes (
			code_hash text primary key,
			client_id text not null references mcp_oauth_clients(client_id) on delete cascade,
			mcp_token_id integer not null references mcp_tokens(id) on delete cascade,
			redirect_uri text not null,
			code_challenge text not null,
			code_challenge_method text not null default 'S256',
			scope text not null default '',
			resource text not null default '',
			expires_at text not null,
			created_at text not null
		)`,
		`create index if not exists idx_mcp_oauth_codes_expires on mcp_oauth_codes(expires_at)`,
		`create table if not exists mcp_oauth_tokens (
			id integer primary key autoincrement,
			access_token_hash text not null unique,
			refresh_token_hash text not null unique,
			client_id text not null references mcp_oauth_clients(client_id) on delete cascade,
			mcp_token_id integer not null references mcp_tokens(id) on delete cascade,
			scope text not null default '',
			resource text not null default '',
			access_expires_at text not null,
			refresh_expires_at text not null,
			created_at text not null
		)`,
		`create index if not exists idx_mcp_oauth_tokens_mcp_token on mcp_oauth_tokens(mcp_token_id)`,
		`create index if not exists idx_mcp_oauth_tokens_refresh_expires on mcp_oauth_tokens(refresh_expires_at)`,
	}
	for _, stmt := range stmts {
		if _, err := db.Exec(stmt); err != nil {
			return err
		}
	}
	return nil
}

func migrateMCPOAuthClientTokenID(db executor) error {
	return execIgnoring(db, `alter table mcp_oauth_clients add column mcp_token_id integer references mcp_tokens(id) on delete cascade`, sqliteDuplicateColumn)
}

// CreateMCPOAuthClient persists a newly registered OAuth client.
func (db *DB) CreateMCPOAuthClient(c MCPOAuthClient) error {
	redirectJSON, err := json.Marshal(c.RedirectURIs)
	if err != nil {
		return err
	}
	grantJSON, err := json.Marshal(c.GrantTypes)
	if err != nil {
		return err
	}
	respJSON, err := json.Marshal(c.ResponseTypes)
	if err != nil {
		return err
	}
	if c.CreatedAt == "" {
		c.CreatedAt = time.Now().Format(time.RFC3339)
	}
	var tokID any
	if c.MCPTokenID > 0 {
		tokID = c.MCPTokenID
	}
	_, err = db.Exec(`insert into mcp_oauth_clients(
		client_id, client_secret_hash, client_name, mcp_token_id, redirect_uris_json,
		grant_types_json, response_types_json, token_endpoint_auth_method, created_at
	) values(?,?,?,?,?,?,?,?,?)`,
		c.ClientID, c.ClientSecretHash, c.ClientName, tokID, string(redirectJSON),
		string(grantJSON), string(respJSON), c.TokenEndpointAuthMethod, c.CreatedAt)
	return err
}

// MCPOAuthClientByID loads a registered OAuth client by its client_id.
func (db *DB) MCPOAuthClientByID(clientID string) (MCPOAuthClient, error) {
	var c MCPOAuthClient
	var redirectJSON, grantJSON, respJSON string
	err := db.QueryRow(`select client_id, client_secret_hash, client_name,
		coalesce(mcp_token_id, 0), redirect_uris_json, grant_types_json, response_types_json,
		token_endpoint_auth_method, created_at
		from mcp_oauth_clients where client_id=?`, clientID).Scan(
		&c.ClientID, &c.ClientSecretHash, &c.ClientName,
		&c.MCPTokenID, &redirectJSON, &grantJSON, &respJSON,
		&c.TokenEndpointAuthMethod, &c.CreatedAt)
	if err != nil {
		return MCPOAuthClient{}, err
	}
	_ = json.Unmarshal([]byte(redirectJSON), &c.RedirectURIs)
	_ = json.Unmarshal([]byte(grantJSON), &c.GrantTypes)
	_ = json.Unmarshal([]byte(respJSON), &c.ResponseTypes)
	return c, nil
}

// CreateMCPOAuthCode stores a new single-use authorization code.
func (db *DB) CreateMCPOAuthCode(c MCPOAuthCode) error {
	if c.CreatedAt == "" {
		c.CreatedAt = time.Now().Format(time.RFC3339)
	}
	_, err := db.Exec(`insert into mcp_oauth_codes(
		code_hash, client_id, mcp_token_id, redirect_uri,
		code_challenge, code_challenge_method, scope, resource, expires_at, created_at
	) values(?,?,?,?,?,?,?,?,?,?)`,
		c.CodeHash, c.ClientID, c.MCPTokenID, c.RedirectURI,
		c.CodeChallenge, c.CodeChallengeMethod, c.Scope, c.Resource, c.ExpiresAt, c.CreatedAt)
	return err
}

// ConsumeMCPOAuthCode atomically reads and deletes an authorization code by
// its SHA-256 hash so it can never be replayed.
func (db *DB) ConsumeMCPOAuthCode(codeHash string) (MCPOAuthCode, error) {
	tx, err := db.Begin()
	if err != nil {
		return MCPOAuthCode{}, err
	}
	defer tx.Rollback()

	var c MCPOAuthCode
	err = tx.QueryRow(`select code_hash, client_id, mcp_token_id, redirect_uri,
		code_challenge, code_challenge_method, scope, resource, expires_at, created_at
		from mcp_oauth_codes where code_hash=?`, codeHash).Scan(
		&c.CodeHash, &c.ClientID, &c.MCPTokenID, &c.RedirectURI,
		&c.CodeChallenge, &c.CodeChallengeMethod, &c.Scope, &c.Resource, &c.ExpiresAt, &c.CreatedAt)
	if err != nil {
		return MCPOAuthCode{}, err
	}
	res, err := tx.Exec(`delete from mcp_oauth_codes where code_hash=?`, codeHash)
	if err != nil {
		return MCPOAuthCode{}, err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return MCPOAuthCode{}, sql.ErrNoRows
	}
	if err := tx.Commit(); err != nil {
		return MCPOAuthCode{}, err
	}
	return c, nil
}

// CreateMCPOAuthToken persists a newly issued OAuth access + refresh token pair.
func (db *DB) CreateMCPOAuthToken(t MCPOAuthToken) (int64, error) {
	if t.CreatedAt == "" {
		t.CreatedAt = time.Now().Format(time.RFC3339)
	}
	res, err := db.Exec(`insert into mcp_oauth_tokens(
		access_token_hash, refresh_token_hash, client_id, mcp_token_id,
		scope, resource, access_expires_at, refresh_expires_at, created_at
	) values(?,?,?,?,?,?,?,?,?)`,
		t.AccessTokenHash, t.RefreshTokenHash, t.ClientID, t.MCPTokenID,
		t.Scope, t.Resource, t.AccessExpiresAt, t.RefreshExpiresAt, t.CreatedAt)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

// MCPOAuthTokenByAccessHash looks up an OAuth token by its access token hash.
func (db *DB) MCPOAuthTokenByAccessHash(hash string) (MCPOAuthToken, error) {
	var t MCPOAuthToken
	err := db.QueryRow(`select id, access_token_hash, refresh_token_hash, client_id,
		mcp_token_id, scope, resource, access_expires_at, refresh_expires_at, created_at
		from mcp_oauth_tokens where access_token_hash=?`, hash).Scan(
		&t.ID, &t.AccessTokenHash, &t.RefreshTokenHash, &t.ClientID,
		&t.MCPTokenID, &t.Scope, &t.Resource, &t.AccessExpiresAt, &t.RefreshExpiresAt, &t.CreatedAt)
	if err != nil {
		return MCPOAuthToken{}, err
	}
	return t, nil
}

// MCPOAuthTokenByRefreshHash looks up an OAuth token by its refresh token hash.
func (db *DB) MCPOAuthTokenByRefreshHash(hash string) (MCPOAuthToken, error) {
	var t MCPOAuthToken
	err := db.QueryRow(`select id, access_token_hash, refresh_token_hash, client_id,
		mcp_token_id, scope, resource, access_expires_at, refresh_expires_at, created_at
		from mcp_oauth_tokens where refresh_token_hash=?`, hash).Scan(
		&t.ID, &t.AccessTokenHash, &t.RefreshTokenHash, &t.ClientID,
		&t.MCPTokenID, &t.Scope, &t.Resource, &t.AccessExpiresAt, &t.RefreshExpiresAt, &t.CreatedAt)
	if err != nil {
		return MCPOAuthToken{}, err
	}
	return t, nil
}

// RefreshMCPOAuthToken replaces the access token hash and extends both access
// and refresh expiration while keeping the refresh token stable for persistent
// OAuth account linking.
func (db *DB) RefreshMCPOAuthToken(id int64, newAccessHash, newAccessExpiresAt, newRefreshExpiresAt string) error {
	res, err := db.Exec(`update mcp_oauth_tokens
		set access_token_hash=?, access_expires_at=?, refresh_expires_at=?
		where id=?`, newAccessHash, newAccessExpiresAt, newRefreshExpiresAt, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return errors.New("oauth token not found")
	}
	return nil
}

// RevokeMCPOAuthTokenByHash removes any OAuth token matching the given access
// or refresh token hash (RFC 7009).
func (db *DB) RevokeMCPOAuthTokenByHash(hash string) error {
	_, err := db.Exec(`delete from mcp_oauth_tokens where access_token_hash=? or refresh_token_hash=?`, hash, hash)
	return err
}

// RevokeMCPOAuthTokensForMCPToken deletes all OAuth codes and tokens issued
// for a given MCP container token (called on token rotation).
func (db *DB) RevokeMCPOAuthTokensForMCPToken(mcpTokenID int64) error {
	if _, err := db.Exec(`delete from mcp_oauth_codes where mcp_token_id=?`, mcpTokenID); err != nil {
		return err
	}
	_, err := db.Exec(`delete from mcp_oauth_tokens where mcp_token_id=?`, mcpTokenID)
	return err
}

// PruneExpiredMCPOAuth deletes expired authorization codes and expired refresh
// tokens. Best-effort housekeeping called opportunistically during OAuth flows.
func (db *DB) PruneExpiredMCPOAuth() error {
	now := time.Now().Format(time.RFC3339)
	if _, err := db.Exec(`delete from mcp_oauth_codes where expires_at < ?`, now); err != nil {
		return err
	}
	_, err := db.Exec(`delete from mcp_oauth_tokens where refresh_expires_at < ?`, now)
	return err
}
