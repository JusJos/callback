package store

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"time"
)

// Secrets (session tokens, the collector key) are random 32 bytes; only their SHA-256 is stored.
func NewSecret() (secret, hash string) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	secret = base64.RawURLEncoding.EncodeToString(b)
	return secret, HashSecret(secret)
}

func HashSecret(secret string) string {
	h := sha256.Sum256([]byte(secret))
	return hex.EncodeToString(h[:])
}

// ---- passkeys

type Passkey struct {
	ID        string  `json:"id"`
	Data      string  `json:"-"`
	Name      string  `json:"name"`
	CreatedAt string  `json:"created_at"`
	LastUsed  *string `json:"last_used"`
}

func (s *Store) Passkeys(ctx context.Context) ([]Passkey, error) {
	rows, err := s.db.QueryContext(ctx, "SELECT id, data, name, created_at, last_used FROM passkeys ORDER BY created_at")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Passkey{}
	for rows.Next() {
		var p Passkey
		var last sql.NullString
		if err := rows.Scan(&p.ID, &p.Data, &p.Name, &p.CreatedAt, &last); err != nil {
			return nil, err
		}
		if last.Valid {
			p.LastUsed = &last.String
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

func (s *Store) AddPasskey(ctx context.Context, id, data, name string) error {
	_, err := s.db.ExecContext(ctx, "INSERT INTO passkeys(id, data, name, created_at) VALUES (?, ?, ?, ?)", id, data, clip(name, 60), s.now())
	return err
}

func (s *Store) UsedPasskey(ctx context.Context, id, data string) error {
	_, err := s.db.ExecContext(ctx, "UPDATE passkeys SET data = ?, last_used = ? WHERE id = ?", data, s.now(), id)
	return err
}

// Remove a passkey, but never the last one: that would lock you out.
func (s *Store) DeletePasskey(ctx context.Context, id string) error {
	return s.tx(ctx, func(t *sql.Tx) error {
		var n int
		t.QueryRowContext(ctx, "SELECT COUNT(*) FROM passkeys").Scan(&n)
		if n <= 1 {
			return errors.New("keep at least one passkey")
		}
		res, err := t.ExecContext(ctx, "DELETE FROM passkeys WHERE id = ?", id)
		if err != nil {
			return err
		}
		if k, _ := res.RowsAffected(); k == 0 {
			return ErrNotFound
		}
		return nil
	})
}

// ---- sessions

const SessionDays = 30

func (s *Store) NewSession(ctx context.Context) (string, error) {
	secret, hash := NewSecret()
	_, err := s.db.ExecContext(ctx, "INSERT INTO sessions(hash, created_at, expires_at) VALUES (?, ?, ?)",
		hash, s.now(), ts(s.Now().AddDate(0, 0, SessionDays)))
	return secret, err
}

func (s *Store) ValidSession(ctx context.Context, secret string) bool {
	if secret == "" {
		return false
	}
	var exp string
	if err := s.db.QueryRowContext(ctx, "SELECT expires_at FROM sessions WHERE hash = ?", HashSecret(secret)).Scan(&exp); err != nil {
		return false
	}
	t, err := time.Parse(time.RFC3339, exp)
	return err == nil && s.Now().Before(t)
}

func (s *Store) EndSession(ctx context.Context, secret string) error {
	_, err := s.db.ExecContext(ctx, "DELETE FROM sessions WHERE hash = ? OR expires_at < ?", HashSecret(secret), s.now())
	return err
}

// ---- the collector's key

type Key struct {
	ID        int64   `json:"id"`
	Name      string  `json:"name"`
	CreatedAt string  `json:"created_at"`
	LastUsed  *string `json:"last_used"`
}

func (s *Store) NewKey(ctx context.Context, name string) (int64, string, error) {
	secret, hash := NewSecret()
	var id int64
	err := s.db.QueryRowContext(ctx, "INSERT INTO keys(hash, name, created_at) VALUES (?, ?, ?) RETURNING id", hash, clip(name, 60), s.now()).Scan(&id)
	return id, "cb_" + secret, err
}

func (s *Store) ValidKey(ctx context.Context, secret string) bool {
	if len(secret) < 10 || secret[:3] != "cb_" {
		return false
	}
	res, err := s.db.ExecContext(ctx, "UPDATE keys SET last_used = ? WHERE hash = ?", s.now(), HashSecret(secret[3:]))
	if err != nil {
		return false
	}
	n, _ := res.RowsAffected()
	return n == 1
}

func (s *Store) Keys(ctx context.Context) ([]Key, error) {
	rows, err := s.db.QueryContext(ctx, "SELECT id, name, created_at, last_used FROM keys ORDER BY id")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Key{}
	for rows.Next() {
		var k Key
		var last sql.NullString
		if err := rows.Scan(&k.ID, &k.Name, &k.CreatedAt, &last); err != nil {
			return nil, err
		}
		if last.Valid {
			k.LastUsed = &last.String
		}
		out = append(out, k)
	}
	return out, rows.Err()
}

func (s *Store) DeleteKey(ctx context.Context, id int64) error {
	res, err := s.db.ExecContext(ctx, "DELETE FROM keys WHERE id = ?", id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}
