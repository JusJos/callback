// Package store keeps applications in SQLite: one file, no server, a backup is a copy. It also decides which
// application each mail belongs to, and remembers your answers so the same question never comes twice.
package store

import (
	"context"
	"database/sql"
	_ "embed"
	"errors"
	"fmt"
	"strings"
	"time"

	_ "modernc.org/sqlite"
)

//go:embed schema.sql
var schema string

// Dates are shown and counted in India's time unless settings say otherwise.
var Zone = time.FixedZone("IST", 5*3600+1800)

var ErrNotFound = errors.New("not found")

type Store struct {
	db  *sql.DB
	Now func() time.Time
}

func Open(path string) (*Store, error) {
	dsn := "file:" + path + "?_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)&_pragma=foreign_keys(1)&_pragma=synchronous(NORMAL)"
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, err
	}
	// One connection: a single person's app never needs more, and SQLite then never says "busy".
	db.SetMaxOpenConns(1)
	if _, err := db.Exec(schema); err != nil {
		db.Close()
		return nil, fmt.Errorf("schema: %w", err)
	}
	if err := migrate(db); err != nil {
		db.Close()
		return nil, fmt.Errorf("migrate: %w", err)
	}
	return &Store{db: db, Now: time.Now}, nil
}

func (s *Store) Close() error { return s.db.Close() }

// A copy of the whole database, safe while it is in use.
func (s *Store) Backup(ctx context.Context, path string) error {
	_, err := s.db.ExecContext(ctx, "VACUUM INTO ?", path)
	return err
}

func (s *Store) Ping(ctx context.Context) error { return s.db.PingContext(ctx) }

func (s *Store) now() string { return s.Now().UTC().Format(time.RFC3339) }

func day(t time.Time) string { return t.In(Zone).Format("2006-01-02") }

func ts(t time.Time) string { return t.UTC().Format(time.RFC3339) }

func parseTS(s sql.NullString) *time.Time {
	if !s.Valid || s.String == "" {
		return nil
	}
	t, err := time.Parse(time.RFC3339, s.String)
	if err != nil {
		return nil
	}
	return &t
}

// Run f in a transaction; roll back on error.
func (s *Store) tx(ctx context.Context, f func(*sql.Tx) error) error {
	t, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	if err := f(t); err != nil {
		t.Rollback()
		return err
	}
	return t.Commit()
}

// ---- settings

type Settings struct {
	WeeklyGoal int    `json:"weekly_goal"`
	NudgeDays  int    `json:"nudge_days"`
	GhostDays  int    `json:"ghost_days"`
	ScanSince  string `json:"scan_since"`
}

var defaults = Settings{WeeklyGoal: 10, NudgeDays: 14, GhostDays: 30, ScanSince: "2025-01-01"}

// SetDefaultScanSince sets how far back the Gmail collector reads until a date is saved in Settings. Call it once,
// before serving.
func SetDefaultScanSince(day string) error {
	if _, err := time.Parse("2006-01-02", day); err != nil {
		return fmt.Errorf("%w: scan_since must be YYYY-MM-DD", ErrInvalid)
	}
	defaults.ScanSince = day
	return nil
}

func (s *Store) Settings(ctx context.Context) (Settings, error) {
	out := defaults
	rows, err := s.db.QueryContext(ctx, "SELECT key, value FROM settings")
	if err != nil {
		return out, err
	}
	defer rows.Close()
	for rows.Next() {
		var k, v string
		if err := rows.Scan(&k, &v); err != nil {
			return out, err
		}
		var n int
		fmt.Sscan(v, &n)
		switch k {
		case "weekly_goal":
			out.WeeklyGoal = n
		case "nudge_days":
			out.NudgeDays = n
		case "ghost_days":
			out.GhostDays = n
		case "scan_since":
			out.ScanSince = v
		}
	}
	return out, rows.Err()
}

func (s *Store) SaveSettings(ctx context.Context, in Settings) (Settings, error) {
	if in.WeeklyGoal < 1 || in.WeeklyGoal > 200 || in.NudgeDays < 3 || in.NudgeDays > 120 || in.GhostDays < in.NudgeDays || in.GhostDays > 365 {
		return Settings{}, fmt.Errorf("%w: weekly goal 1-200, nudge after 3-120 days, ghosted after the nudge and within a year", ErrInvalid)
	}
	if _, err := time.Parse("2006-01-02", in.ScanSince); err != nil {
		return Settings{}, fmt.Errorf("%w: scan_since must be YYYY-MM-DD", ErrInvalid)
	}
	err := s.tx(ctx, func(t *sql.Tx) error {
		for k, v := range map[string]string{
			"weekly_goal": fmt.Sprint(in.WeeklyGoal), "nudge_days": fmt.Sprint(in.NudgeDays),
			"ghost_days": fmt.Sprint(in.GhostDays), "scan_since": in.ScanSince,
		} {
			if _, err := t.ExecContext(ctx, "INSERT INTO settings(key, value) VALUES (?, ?) ON CONFLICT(key) DO UPDATE SET value = excluded.value", k, v); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return Settings{}, err
	}
	return in, nil
}

var ErrInvalid = errors.New("invalid")

func clip(s string, n int) string {
	s = strings.TrimSpace(s)
	if r := []rune(s); len(r) > n {
		return string(r[:n])
	}
	return s
}
