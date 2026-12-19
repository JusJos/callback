package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/JusJos/callback/internal/classify"
)

type Question struct {
	ID            int64           `json:"id"`
	Kind          string          `json:"kind"` // company, role, which, time
	Choices       json.RawMessage `json:"choices"`
	CreatedAt     string          `json:"created_at"`
	ApplicationID int64           `json:"application_id,omitempty"`
	Company       string          `json:"company,omitempty"`
	Role          string          `json:"role,omitempty"`
	Mail          *MailView       `json:"mail,omitempty"`
}

type MailView struct {
	ID         string `json:"id"`
	ReceivedAt string `json:"received_at"`
	Status     string `json:"status"`
	Subject    string `json:"subject"`
	Sender     string `json:"sender"`
	Snippet    string `json:"snippet"`
}

func (s *Store) Questions(ctx context.Context) ([]Question, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT q.id, q.kind, q.choices, q.created_at, COALESCE(q.application_id, m.application_id, 0),
		COALESCE(c.name, ''), COALESCE(a.role, ''),
		COALESCE(m.id, ''), COALESCE(m.received_at, ''), COALESCE(m.status, ''), COALESCE(m.subject, ''), COALESCE(m.sender, ''), COALESCE(m.snippet, '')
		FROM questions q
		LEFT JOIN messages m ON m.id = q.message_id
		LEFT JOIN applications a ON a.id = COALESCE(q.application_id, m.application_id)
		LEFT JOIN companies c ON c.id = a.company_id
		WHERE q.answered_at IS NULL ORDER BY COALESCE(m.received_at, q.created_at) DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Question{}
	for rows.Next() {
		var q Question
		var mv MailView
		var choices string
		if err := rows.Scan(&q.ID, &q.Kind, &choices, &q.CreatedAt, &q.ApplicationID, &q.Company, &q.Role,
			&mv.ID, &mv.ReceivedAt, &mv.Status, &mv.Subject, &mv.Sender, &mv.Snippet); err != nil {
			return nil, err
		}
		q.Choices = json.RawMessage(choices)
		if mv.ID != "" {
			q.Mail = &mv
		}
		out = append(out, q)
	}
	return out, rows.Err()
}

type Answer struct {
	Company       string    `json:"company"`
	Role          string    `json:"role"`
	ApplicationID int64     `json:"application_id"`
	New           bool      `json:"new"`      // "which": a new application
	Start         time.Time `json:"start"`    // "time"
	End           time.Time `json:"end"`
	NotJob        bool      `json:"not_job"`  // this mail isn't about a job application
	Skip          bool      `json:"skip"`     // don't know / don't care
}

// Answer a question. A company answer is remembered (this sender, this link, this domain is that company), and
// every other open question the new rule now answers is answered with it.
func (s *Store) Answer(ctx context.Context, id int64, a Answer) error {
	return s.tx(ctx, func(t *sql.Tx) error {
		var kind string
		var msgID sql.NullString
		var appID sql.NullInt64
		err := t.QueryRowContext(ctx, "SELECT kind, message_id, application_id FROM questions WHERE id = ? AND answered_at IS NULL", id).
			Scan(&kind, &msgID, &appID)
		if errors.Is(err, sql.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		done := func() error {
			_, err := t.ExecContext(ctx, "UPDATE questions SET answered_at = ? WHERE id = ?", s.now(), id)
			return err
		}
		if a.Skip {
			return done()
		}
		if a.NotJob && msgID.Valid {
			if err := s.notJob(ctx, t, msgID.String); err != nil {
				return err
			}
			return done()
		}
		ref, r, err := loadMail(ctx, t, msgID.String)
		if err != nil && kind != "role" {
			return err
		}
		switch kind {
		case "company":
			name := clip(a.Company, 80)
			if classify.NameKey(name) == "" {
				return fmt.Errorf("%w: which company?", ErrInvalid)
			}
			cid, err := createCompany(ctx, t, name, "", s.now())
			if err != nil {
				return err
			}
			if err := learn(ctx, t, r, cid); err != nil {
				return err
			}
			if err := done(); err != nil {
				return err
			}
			if _, _, err := s.place(ctx, t, ref, r, hint{CompanyID: cid, Role: a.Role}); err != nil {
				return err
			}
			return s.replayCompanyQuestions(ctx, t)
		case "which":
			if a.ApplicationID == 0 && !a.New {
				return fmt.Errorf("%w: pick an application or a new one", ErrInvalid)
			}
			var cid int64
			if a.ApplicationID != 0 {
				if err := t.QueryRowContext(ctx, "SELECT company_id FROM applications WHERE id = ?", a.ApplicationID).Scan(&cid); err != nil {
					return ErrNotFound
				}
			} else if cid, err = resolveCompany(ctx, t, r, s.now()); err != nil || cid == 0 {
				return fmt.Errorf("%w: no company for this mail", ErrInvalid)
			}
			if err := done(); err != nil {
				return err
			}
			_, _, err = s.place(ctx, t, ref, r, hint{CompanyID: cid, AppID: a.ApplicationID, NewApp: a.New, Role: a.Role})
			return err
		case "role":
			role := clip(a.Role, 120)
			if role == "" {
				return fmt.Errorf("%w: which role?", ErrInvalid)
			}
			if _, err := t.ExecContext(ctx, "UPDATE applications SET role = ?, role_key = ?, role_type = ?, updated_at = ? WHERE id = ?",
				role, RoleKey(role), classify.RoleType(role), s.now(), appID.Int64); err != nil {
				return err
			}
			return done()
		case "time":
			if a.Start.IsZero() {
				return fmt.Errorf("%w: when is it?", ErrInvalid)
			}
			end := a.End
			if !end.After(a.Start) {
				end = a.Start.Add(time.Hour)
			}
			if _, err := t.ExecContext(ctx, `INSERT INTO interviews(application_id, message_id, starts_at, ends_at)
				VALUES (?, ?, ?, ?) ON CONFLICT(application_id, starts_at) DO NOTHING`, appID.Int64, nullable(msgID.String), ts(a.Start), ts(end)); err != nil {
				return err
			}
			return done()
		}
		return fmt.Errorf("%w: unknown question", ErrInvalid)
	})
}

// Remember what this mail's sender, link and domain mean. A hiring system's shared sender is never learned
// as one company: it mails for all of them.
func learn(ctx context.Context, t *sql.Tx, r classify.Result, cid int64) error {
	put := func(kind, key string) error {
		if key == "" {
			return nil
		}
		_, err := t.ExecContext(ctx, `INSERT INTO rules(kind, key, company_id) VALUES (?, ?, ?)
			ON CONFLICT(kind, key) DO UPDATE SET company_id = excluded.company_id`, kind, key, cid)
		return err
	}
	if err := put("slug", r.Slug); err != nil {
		return err
	}
	if !r.SharedSender {
		if err := put("sender", r.SenderAddr); err != nil {
			return err
		}
		if err := put("domain", r.Domain); err != nil {
			return err
		}
		if r.Domain != "" {
			if _, err := t.ExecContext(ctx, "UPDATE companies SET domain = ? WHERE id = ? AND domain = ''", r.Domain, cid); err != nil {
				return err
			}
		}
	}
	if k := classify.NameKey(r.Company); k != "" {
		return put("name", k)
	}
	return nil
}

// After a new rule, the other "which company?" questions it answers go away by themselves.
func (s *Store) replayCompanyQuestions(ctx context.Context, t *sql.Tx) error {
	rows, err := t.QueryContext(ctx, "SELECT id, message_id FROM questions WHERE kind = 'company' AND answered_at IS NULL AND message_id IS NOT NULL")
	if err != nil {
		return err
	}
	type open struct {
		id  int64
		msg string
	}
	var list []open
	for rows.Next() {
		var o open
		if err := rows.Scan(&o.id, &o.msg); err != nil {
			rows.Close()
			return err
		}
		list = append(list, o)
	}
	rows.Close()
	for _, o := range list {
		ref, r, err := loadMail(ctx, t, o.msg)
		if err != nil {
			continue
		}
		cid, err := resolveCompany(ctx, t, r, s.now())
		if err != nil {
			return err
		}
		if cid == 0 {
			continue
		}
		if _, err := t.ExecContext(ctx, "UPDATE questions SET answered_at = ? WHERE id = ?", s.now(), o.id); err != nil {
			return err
		}
		if _, _, err := s.place(ctx, t, ref, r, hint{CompanyID: cid}); err != nil {
			return err
		}
	}
	return nil
}

func loadMail(ctx context.Context, t *sql.Tx, id string) (mailRef, classify.Result, error) {
	var ref mailRef
	var st stored
	var at, parsed string
	err := t.QueryRowContext(ctx, "SELECT id, thread_id, received_at, parsed FROM messages WHERE id = ? AND job = 1", id).
		Scan(&ref.ID, &ref.Thread, &at, &parsed)
	if errors.Is(err, sql.ErrNoRows) {
		return ref, st.Result, ErrNotFound
	}
	if err != nil {
		return ref, st.Result, err
	}
	ref.At, _ = time.Parse(time.RFC3339, at)
	if err := json.Unmarshal([]byte(parsed), &st); err != nil {
		return ref, st.Result, err
	}
	ref.HasInvite = st.HasInvite
	return ref, st.Result, nil
}

// You said a mail isn't about a job: forget what it said, keep its id so it is never read again.
func (s *Store) notJob(ctx context.Context, t *sql.Tx, msgID string) error {
	var app sql.NullInt64
	t.QueryRowContext(ctx, "SELECT application_id FROM messages WHERE id = ?", msgID).Scan(&app)
	if _, err := t.ExecContext(ctx, `UPDATE messages SET job = 0, application_id = NULL, status = '', subject = '', sender = '',
		snippet = '', parsed = '{}' WHERE id = ?`, msgID); err != nil {
		return err
	}
	if _, err := t.ExecContext(ctx, "UPDATE questions SET answered_at = ? WHERE message_id = ? AND answered_at IS NULL", s.now(), msgID); err != nil {
		return err
	}
	if !app.Valid {
		return nil
	}
	// an application made only from that mail goes with it
	var left int
	t.QueryRowContext(ctx, `SELECT (SELECT COUNT(*) FROM messages WHERE application_id = ?) + (SELECT COUNT(*) FROM events WHERE application_id = ?)
		+ (SELECT manual FROM applications WHERE id = ?)`, app.Int64, app.Int64, app.Int64).Scan(&left)
	if left == 0 {
		_, err := t.ExecContext(ctx, "DELETE FROM applications WHERE id = ?", app.Int64)
		return err
	}
	return recompute(ctx, t, app.Int64, s.now())
}

// NotJob marks a mail as not about a job, from the timeline.
func (s *Store) NotJob(ctx context.Context, msgID string) error {
	return s.tx(ctx, func(t *sql.Tx) error { return s.notJob(ctx, t, strings.TrimSpace(msgID)) })
}
