package store

import (
	"database/sql"
	"errors"
	"time"
)

// MCPToken is a per-container access token that lets an external MCP client
// (Claude Code, Codex, Kimi, …) connect to exactly one container. Only hashes
// are stored; the cleartext is returned to the client exactly once at
// creation/rotation and can never be retrieved again.
type MCPToken struct {
	ID            int64  `json:"id"`
	ContainerID   string `json:"containerId"`
	ContainerName string `json:"containerName"`
	OwnerID       int64  `json:"ownerId"`
	Owner         string `json:"owner,omitempty"`
	Label         string `json:"label"`
	CreatedAt     string `json:"createdAt"`
	LastUsedAt    string `json:"lastUsedAt,omitempty"`
	ExpiresAt     string `json:"expiresAt,omitempty"`
	// ExternalKeyHash verifies the `Authorization: Bearer` header on the
	// external (remote) MCP listener. It is a separate secret from the token
	// hash — the one embedded in the /mcp/{token} URL — so a URL that leaks
	// through a tunnel's or proxy's access log cannot by itself authenticate a
	// remote request, and rotating one never disturbs the other. Empty until
	// generated; the LAN flow never needs it. Never serialized to clients.
	ExternalKeyHash string `json:"-"`
	// OnSafeNetwork reports whether this token's container is currently attached
	// to the administrator's designated safe network, so external MCP access is
	// possible for it. Presentation-only: filled in by the token-list handler at
	// request time, never stored. When false the console hides the external link
	// rather than offering a URL the safe-network gate would reject at runtime.
	OnSafeNetwork bool `json:"onSafeNetwork,omitempty"`
	// InUse reports whether an MCP client currently has an open SSE session to
	// this token's container. Presentation-only: filled in by the token-list
	// handler from the SSE hub. Lights the "in use" green dot on the token's row.
	InUse bool `json:"inUse,omitempty"`
}

// Expired reports whether the token has passed its expiry. An empty ExpiresAt
// means the token never expires.
func (t MCPToken) Expired() bool {
	if t.ExpiresAt == "" {
		return false
	}
	ts, err := time.Parse(time.RFC3339, t.ExpiresAt)
	if err != nil {
		return false
	}
	return time.Now().After(ts)
}

// CreateMCPToken persists a new token without an external key. tokenHash is
// the hex SHA-256 of the cleartext returned to the client (used for lookup on
// incoming requests); the cleartext itself is never stored. expiresAt is an
// RFC3339 timestamp or "" for no expiry.
func (db *DB) CreateMCPToken(ownerID int64, containerID, containerName, label, tokenHash, expiresAt string) (int64, error) {
	return db.CreateMCPTokenWithExternalKey(ownerID, containerID, containerName, label, tokenHash, "", expiresAt)
}

// CreateMCPTokenWithExternalKey persists a new token together with its initial
// external key hash in a single insert. Both secrets are stored as SHA-256
// hashes only; cleartexts are never persisted.
func (db *DB) CreateMCPTokenWithExternalKey(ownerID int64, containerID, containerName, label, tokenHash, externalKeyHash, expiresAt string) (int64, error) {
	res, err := db.Exec(`insert into mcp_tokens(token_hash, external_key_hash, container_id, container_name, owner_id, label, created_at, expires_at)
		values(?,?,?,?,?,?,?,?)`,
		tokenHash, externalKeyHash, containerID, containerName, ownerID, label, time.Now().Format(time.RFC3339), expiresAt)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

// MCPTokenByHash looks up a token by its SHA-256 hash. Used by the MCP
// endpoint to authenticate an incoming request. Returns sql.ErrNoRows when no
// token matches.
func (db *DB) MCPTokenByHash(tokenHash string) (MCPToken, error) {
	var t MCPToken
	err := db.QueryRow(`select id, container_id, container_name, owner_id, label, created_at, last_used_at, expires_at, external_key_hash
		from mcp_tokens where token_hash=?`, tokenHash).Scan(
		&t.ID, &t.ContainerID, &t.ContainerName, &t.OwnerID, &t.Label, &t.CreatedAt, &t.LastUsedAt, &t.ExpiresAt, &t.ExternalKeyHash)
	if err != nil {
		return MCPToken{}, err
	}
	return t, nil
}

// MCPTokensForUser lists tokens. Admins see every token; others see only their own.
func (db *DB) MCPTokensForUser(userID int64, admin bool) ([]MCPToken, error) {
	q := `select t.id, t.container_id, t.container_name, t.owner_id, t.label, t.created_at, t.last_used_at, t.expires_at, coalesce(nullif(u.display_name,''), u.username, '')
		from mcp_tokens t left join users u on u.id = t.owner_id`
	args := []any{}
	if !admin {
		q += ` where t.owner_id=?`
		args = append(args, userID)
	}
	q += ` order by t.created_at desc`
	rows, err := db.Query(q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanMCPTokens(rows)
}

// MCPTokensForContainer lists tokens for a single container. Admins see all
// tokens for the container; others see only their own.
func (db *DB) MCPTokensForContainer(userID int64, admin bool, containerID string) ([]MCPToken, error) {
	q := `select t.id, t.container_id, t.container_name, t.owner_id, t.label, t.created_at, t.last_used_at, t.expires_at, coalesce(nullif(u.display_name,''), u.username, '')
		from mcp_tokens t left join users u on u.id = t.owner_id
		where t.container_id=?`
	args := []any{containerID}
	if !admin {
		q += ` and t.owner_id=?`
		args = append(args, userID)
	}
	q += ` order by t.created_at desc`
	rows, err := db.Query(q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanMCPTokens(rows)
}

func scanMCPTokens(rows *sql.Rows) ([]MCPToken, error) {
	var out []MCPToken
	for rows.Next() {
		var t MCPToken
		if err := rows.Scan(&t.ID, &t.ContainerID, &t.ContainerName, &t.OwnerID, &t.Label, &t.CreatedAt, &t.LastUsedAt, &t.ExpiresAt, &t.Owner); err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

// MCPTokenByID returns the token with the given id, or sql.ErrNoRows when no
// token matches. Used to capture audit details before a token is deleted or
// rotated, and to resolve pre-registered OAuth clients bound to a token.
func (db *DB) MCPTokenByID(id int64) (MCPToken, error) {
	var t MCPToken
	err := db.QueryRow(`select id, container_id, container_name, owner_id, label, created_at, last_used_at, expires_at, external_key_hash
		from mcp_tokens where id=?`, id).Scan(
		&t.ID, &t.ContainerID, &t.ContainerName, &t.OwnerID, &t.Label, &t.CreatedAt, &t.LastUsedAt, &t.ExpiresAt, &t.ExternalKeyHash)
	if err != nil {
		return MCPToken{}, err
	}
	return t, nil
}

// DeleteMCPToken removes a token. Non-admins may only delete their own tokens;
// attempting to delete another user's token returns an error.
func (db *DB) DeleteMCPToken(userID int64, admin bool, tokenID int64) error {
	if admin {
		_, err := db.Exec(`delete from mcp_tokens where id=?`, tokenID)
		return err
	}
	res, err := db.Exec(`delete from mcp_tokens where id=? and owner_id=?`, tokenID, userID)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return errors.New("token not found")
	}
	return nil
}

// RotateMCPToken replaces a token's hash in place, keeping its id, container,
// owner, label, and expiry. The old cleartext stops authenticating immediately:
// the hash it maps to no longer exists once this returns. Follows the same
// ownership rule as DeleteMCPToken — non-admins may only rotate their own
// tokens.
func (db *DB) RotateMCPToken(userID int64, admin bool, tokenID int64, tokenHash string) error {
	if admin {
		res, err := db.Exec(`update mcp_tokens set token_hash=?, last_used_at='' where id=?`, tokenHash, tokenID)
		if err != nil {
			return err
		}
		n, _ := res.RowsAffected()
		if n == 0 {
			return errors.New("token not found")
		}
		_ = db.RevokeMCPOAuthTokensForMCPToken(tokenID)
		return nil
	}
	res, err := db.Exec(`update mcp_tokens set token_hash=?, last_used_at='' where id=? and owner_id=?`, tokenHash, tokenID, userID)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return errors.New("token not found")
	}
	_ = db.RevokeMCPOAuthTokensForMCPToken(tokenID)
	return nil
}

// RotateMCPExternalKey mints a fresh external key for a token — the
// credential sent as `Authorization: Bearer` on the external (remote) MCP
// listener — without touching the token embedded in its /mcp/{token} URL.
// The old external key stops authenticating remote requests immediately.
// Same ownership rule as RotateMCPToken: non-admins may only rotate their own
// tokens.
func (db *DB) RotateMCPExternalKey(userID int64, admin bool, tokenID int64, hash string) error {
	if admin {
		res, err := db.Exec(`update mcp_tokens set external_key_hash=? where id=?`, hash, tokenID)
		if err != nil {
			return err
		}
		n, _ := res.RowsAffected()
		if n == 0 {
			return errors.New("token not found")
		}
		return nil
	}
	res, err := db.Exec(`update mcp_tokens set external_key_hash=? where id=? and owner_id=?`, hash, tokenID, userID)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return errors.New("token not found")
	}
	return nil
}

// MCPTokenTouch marks a token as just used (best-effort, never fails the request).
func (db *DB) MCPTokenTouch(tokenID int64) error {
	_, err := db.Exec(`update mcp_tokens set last_used_at=? where id=?`, time.Now().Format(time.RFC3339), tokenID)
	return err
}
