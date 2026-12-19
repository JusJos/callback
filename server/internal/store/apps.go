package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/JusJos/callback/internal/classify"
)

type Application struct {
	ID            int64   `json:"id"`
	CompanyID     int64   `json:"company_id"`
	Company       string  `json:"company"`
	Domain        string  `json:"domain"`
	Logo          string  `json:"logo"`
	CompanyKind   string  `json:"company_kind"`
	Role          string  `json:"role"`
	RoleType      string  `json:"role_type"`
	JobID         string  `json:"job_id"`
	Source        string  `json:"source"`
	Stage         string  `json:"stage"`
	Status        string  `json:"status"`
	AppliedOn     string  `json:"applied_on"`
	LastMailAt    *string `json:"last_mail_at"`
	HeardBack     bool    `json:"heard_back"`
	Manual        bool    `json:"manual"`
	Salary        string  `json:"salary"`
	Location      string  `json:"location"`
	WorkMode      string  `json:"work_mode"`
	Referral      string  `json:"referral"`
	Recruiter     string  `json:"recruiter"`
	JobURL        string  `json:"job_url"`
	Notes         string  `json:"notes"`
	Waiting       int     `json:"waiting_days"` // days since the last word from them (or since applying)
	Ghosted       bool    `json:"ghosted"`
	NextInterview *string `json:"next_interview,omitempty"`
	UpdatedAt     string  `json:"updated_at"`
}

const appCols = `a.id, a.company_id, c.name, c.domain, c.logo, c.kind, a.role, a.role_type, a.job_id, a.source, a.stage, a.status,
	a.applied_on, a.last_mail_at, a.heard_back, a.manual, a.salary, a.location, a.work_mode, a.referral, a.recruiter,
	a.job_url, a.notes, a.updated_at,
	(SELECT MIN(i.starts_at) FROM interviews i WHERE i.application_id = a.id AND i.starts_at >= ?)`

func (s *Store) scanApp(rows interface{ Scan(...any) error }, set Settings) (Application, error) {
	var a Application
	var last, next sql.NullString
	err := rows.Scan(&a.ID, &a.CompanyID, &a.Company, &a.Domain, &a.Logo, &a.CompanyKind, &a.Role, &a.RoleType, &a.JobID,
		&a.Source, &a.Stage, &a.Status, &a.AppliedOn, &last, &a.HeardBack, &a.Manual, &a.Salary, &a.Location, &a.WorkMode,
		&a.Referral, &a.Recruiter, &a.JobURL, &a.Notes, &a.UpdatedAt, &next)
	if err != nil {
		return a, err
	}
	if last.Valid {
		a.LastMailAt = &last.String
	}
	if next.Valid {
		a.NextInterview = &next.String
	}
	since, _ := time.ParseInLocation("2006-01-02", a.AppliedOn, Zone)
	if t := parseTS(last); t != nil && t.After(since) {
		since = *t
	}
	a.Waiting = int(s.Now().Sub(since).Hours() / 24)
	a.Ghosted = open(a.Status) && a.Waiting >= set.GhostDays && !next.Valid
	return a, nil
}

func open(status string) bool {
	return status == "applied" || status == "assessment" || status == "interview"
}

type Filter struct {
	Q         string // company, role, notes, recruiter, location
	Status    string // applied, assessment, interview, offer, rejected, withdrawn, open, ghosted
	CompanyID int64
	RoleType  string
	Source    string
	Kind      string // company kind tag
	From, To  string // applied_on range, YYYY-MM-DD
	Sort      string // recent (default), applied, company, waiting
}

func (s *Store) Applications(ctx context.Context, f Filter) ([]Application, error) {
	set, err := s.Settings(ctx)
	if err != nil {
		return nil, err
	}
	where, args := []string{"1 = 1"}, []any{ts(s.Now())}
	if q := strings.TrimSpace(f.Q); q != "" {
		like := "%" + strings.ToLower(q) + "%"
		where = append(where, `(lower(c.name) LIKE ? OR lower(a.role) LIKE ? OR lower(a.notes) LIKE ? OR lower(a.recruiter) LIKE ?
			OR lower(a.location) LIKE ? OR lower(a.job_id) LIKE ?)`)
		args = append(args, like, like, like, like, like, like)
	}
	switch f.Status {
	case "", "all", "ghosted":
	case "open":
		where = append(where, "a.status IN ('applied', 'assessment', 'interview')")
	default:
		where = append(where, "a.status = ?")
		args = append(args, f.Status)
	}
	for col, v := range map[string]string{"a.role_type": f.RoleType, "a.source": f.Source} {
		if v != "" {
			where = append(where, col+" = ?")
			args = append(args, v)
		}
	}
	if f.Kind != "" {
		where = append(where, "(',' || c.kind || ',') LIKE ?")
		args = append(args, "%,"+f.Kind+",%")
	}
	if f.CompanyID != 0 {
		where = append(where, "a.company_id = ?")
		args = append(args, f.CompanyID)
	}
	if f.From != "" {
		where = append(where, "a.applied_on >= ?")
		args = append(args, f.From)
	}
	if f.To != "" {
		where = append(where, "a.applied_on <= ?")
		args = append(args, f.To)
	}
	// the latest news first: their last mail, your last change, or the day you applied
	order := `MAX(COALESCE(a.last_mail_at, ''), a.applied_on,
		COALESCE((SELECT MAX(e.at) FROM events e WHERE e.application_id = a.id), '')) DESC, a.id DESC`
	switch f.Sort {
	case "applied":
		order = "a.applied_on DESC, a.id DESC"
	case "company":
		order = "lower(c.name), a.applied_on DESC"
	case "waiting":
		order = "COALESCE(a.last_mail_at, a.applied_on) ASC"
	}
	rows, err := s.db.QueryContext(ctx, "SELECT "+appCols+" FROM applications a JOIN companies c ON c.id = a.company_id WHERE "+
		strings.Join(where, " AND ")+" ORDER BY "+order+" LIMIT 2000", args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Application{}
	for rows.Next() {
		a, err := s.scanApp(rows, set)
		if err != nil {
			return nil, err
		}
		if f.Status == "ghosted" && !a.Ghosted {
			continue
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

func (s *Store) Application(ctx context.Context, id int64) (Application, error) {
	set, err := s.Settings(ctx)
	if err != nil {
		return Application{}, err
	}
	row := s.db.QueryRowContext(ctx, "SELECT "+appCols+" FROM applications a JOIN companies c ON c.id = a.company_id WHERE a.id = ?", ts(s.Now()), id)
	a, err := s.scanApp(row, set)
	if errors.Is(err, sql.ErrNoRows) {
		return a, ErrNotFound
	}
	return a, err
}

// One line of an application's story: a mail, an interview, or something you did.
type TimelineItem struct {
	At         string `json:"at"`
	Kind       string `json:"kind"` // mail, interview, event
	Status     string `json:"status"`
	Title      string `json:"title"`
	Detail     string `json:"detail"`
	MailID     string `json:"mail_id,omitempty"`
	Sender     string `json:"sender,omitempty"`
	OnCalendar bool   `json:"on_calendar,omitempty"`
}

func (s *Store) Timeline(ctx context.Context, appID int64) ([]TimelineItem, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT received_at, 'mail', status, CASE WHEN headline <> '' THEN headline ELSE subject END,
			CASE WHEN gist <> '' THEN gist ELSE snippet END, id, sender, 0 FROM messages WHERE application_id = ? AND job = 1
		UNION ALL SELECT starts_at, 'interview', 'interview', 'Interview', ends_at, COALESCE(message_id, ''), '', on_calendar
			FROM interviews WHERE application_id = ?
		UNION ALL SELECT at, 'event', status, note, '', '', '', 0 FROM events WHERE application_id = ?
		ORDER BY 1 DESC`, appID, appID, appID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []TimelineItem{}
	for rows.Next() {
		var it TimelineItem
		var cal int
		if err := rows.Scan(&it.At, &it.Kind, &it.Status, &it.Title, &it.Detail, &it.MailID, &it.Sender, &cal); err != nil {
			return nil, err
		}
		it.OnCalendar = cal == 1
		out = append(out, it)
	}
	return out, rows.Err()
}

// What you can set on an application by hand. Nil fields are left as they are.
type AppInput struct {
	Company    *string `json:"company"`
	Role       *string `json:"role"`
	Source     *string `json:"source"`
	Status     *string `json:"status"` // your change of status goes on the timeline
	AppliedOn  *string `json:"applied_on"`
	JobID      *string `json:"job_id"`
	Salary     *string `json:"salary"`
	Location   *string `json:"location"`
	WorkMode   *string `json:"work_mode"`
	Referral   *string `json:"referral"`
	Recruiter  *string `json:"recruiter"`
	JobURL     *string `json:"job_url"`
	Notes      *string `json:"notes"`
	SnoozeDays *int    `json:"snooze_days"` // no nudge for this many days
}

var statuses = map[string]bool{"applied": true, "assessment": true, "interview": true, "offer": true, "rejected": true, "withdrawn": true}

// Add an application you made without a mail (or before the mail came).
func (s *Store) AddApplication(ctx context.Context, in AppInput) (int64, error) {
	if in.Company == nil || classify.NameKey(*in.Company) == "" {
		return 0, fmt.Errorf("%w: which company?", ErrInvalid)
	}
	applied := day(s.Now())
	if in.AppliedOn != nil && *in.AppliedOn != "" {
		if _, err := time.Parse("2006-01-02", *in.AppliedOn); err != nil {
			return 0, fmt.Errorf("%w: applied_on must be YYYY-MM-DD", ErrInvalid)
		}
		applied = *in.AppliedOn
	}
	var id int64
	err := s.tx(ctx, func(t *sql.Tx) error {
		var cid int64
		err := t.QueryRowContext(ctx, "SELECT id FROM companies WHERE key = ?", classify.NameKey(*in.Company)).Scan(&cid)
		if errors.Is(err, sql.ErrNoRows) {
			cid, err = createCompany(ctx, t, *in.Company, "", s.now())
		}
		if err != nil {
			return err
		}
		role := ""
		if in.Role != nil {
			role = clip(*in.Role, 120)
		}
		if err := t.QueryRowContext(ctx, `INSERT INTO applications(company_id, role, role_key, role_type, applied_on, manual, created_at, updated_at)
			VALUES (?, ?, ?, ?, ?, 1, ?, ?) RETURNING id`, cid, role, RoleKey(role), classify.RoleType(role), applied, s.now(), s.now()).Scan(&id); err != nil {
			return err
		}
		at, _ := time.ParseInLocation("2006-01-02", applied, Zone)
		if _, err := t.ExecContext(ctx, "INSERT INTO events(application_id, at, status, note) VALUES (?, ?, 'applied', 'Added by hand')", id, ts(at.Add(9*time.Hour))); err != nil {
			return err
		}
		in.Company, in.Role, in.AppliedOn = nil, nil, nil
		return s.update(ctx, t, id, in)
	})
	return id, err
}

func (s *Store) UpdateApplication(ctx context.Context, id int64, in AppInput) error {
	return s.tx(ctx, func(t *sql.Tx) error { return s.update(ctx, t, id, in) })
}

func (s *Store) update(ctx context.Context, t *sql.Tx, id int64, in AppInput) error {
	var exists int
	if err := t.QueryRowContext(ctx, "SELECT 1 FROM applications WHERE id = ?", id).Scan(&exists); err != nil {
		return ErrNotFound
	}
	sets, args := []string{"updated_at = ?"}, []any{s.now()}
	text := func(col string, v *string, n int) {
		if v != nil {
			sets = append(sets, col+" = ?")
			args = append(args, clip(*v, n))
		}
	}
	if in.Company != nil {
		if classify.NameKey(*in.Company) == "" {
			return fmt.Errorf("%w: which company?", ErrInvalid)
		}
		var cid int64
		err := t.QueryRowContext(ctx, "SELECT id FROM companies WHERE key = ?", classify.NameKey(*in.Company)).Scan(&cid)
		if errors.Is(err, sql.ErrNoRows) {
			cid, err = createCompany(ctx, t, *in.Company, "", s.now())
		}
		if err != nil {
			return err
		}
		sets = append(sets, "company_id = ?")
		args = append(args, cid)
		// you moved it: its mails stay with it when they are read again
		if _, err := t.ExecContext(ctx, "UPDATE messages SET by_you = 1 WHERE application_id = ?", id); err != nil {
			return err
		}
	}
	if in.Role != nil {
		r := clip(*in.Role, 120)
		sets = append(sets, "role = ?", "role_key = ?", "role_type = ?", "role_by_you = 1")
		args = append(args, r, RoleKey(r), classify.RoleType(r))
	}
	if in.AppliedOn != nil {
		if _, err := time.Parse("2006-01-02", *in.AppliedOn); err != nil {
			return fmt.Errorf("%w: applied_on must be YYYY-MM-DD", ErrInvalid)
		}
		text("applied_on", in.AppliedOn, 10)
	}
	if in.WorkMode != nil && *in.WorkMode != "" && *in.WorkMode != "Remote" && *in.WorkMode != "Hybrid" && *in.WorkMode != "Onsite" {
		return fmt.Errorf("%w: work mode is Remote, Hybrid or Onsite", ErrInvalid)
	}
	text("source", in.Source, 40)
	text("job_id", in.JobID, 40)
	text("salary", in.Salary, 80)
	text("location", in.Location, 80)
	text("work_mode", in.WorkMode, 10)
	text("referral", in.Referral, 120)
	text("recruiter", in.Recruiter, 120)
	text("job_url", in.JobURL, 500)
	text("notes", in.Notes, 4000)
	if in.SnoozeDays != nil {
		sets = append(sets, "snoozed_until = ?")
		args = append(args, ts(s.Now().AddDate(0, 0, *in.SnoozeDays)))
	}
	if in.JobURL != nil && *in.JobURL != "" && !strings.HasPrefix(*in.JobURL, "https://") && !strings.HasPrefix(*in.JobURL, "http://") {
		return fmt.Errorf("%w: the job link must start with https://", ErrInvalid)
	}
	args = append(args, id)
	if _, err := t.ExecContext(ctx, "UPDATE applications SET "+strings.Join(sets, ", ")+" WHERE id = ?", args...); err != nil {
		return err
	}
	if in.Status != nil {
		if !statuses[*in.Status] {
			return fmt.Errorf("%w: unknown status", ErrInvalid)
		}
		if err := s.mark(ctx, t, id, *in.Status); err != nil {
			return err
		}
	}
	return recompute(ctx, t, id, s.now())
}

var markNote = map[string]string{"applied": "Marked applied", "assessment": "Marked assessment", "interview": "Marked interview",
	"offer": "Marked offer", "rejected": "Marked rejected", "withdrawn": "Withdrew"}

// Your mark of where an application stands. The same mark again changes nothing; a new mark with no mail since
// the last one replaces it (changing your mind is one line on the timeline, not one per tap).
func (s *Store) mark(ctx context.Context, t *sql.Tx, id int64, status string) error {
	var cur string
	if err := t.QueryRowContext(ctx, "SELECT status FROM applications WHERE id = ?", id).Scan(&cur); err != nil {
		return err
	}
	if cur == status {
		return nil
	}
	var last int64
	err := t.QueryRowContext(ctx, `SELECT e.id FROM events e WHERE e.application_id = ? AND e.note IN
		('Marked applied', 'Marked assessment', 'Marked interview', 'Marked offer', 'Marked rejected', 'Withdrew')
		AND NOT EXISTS (SELECT 1 FROM messages m WHERE m.application_id = e.application_id AND m.job = 1 AND m.received_at > e.at)
		AND NOT EXISTS (SELECT 1 FROM events o WHERE o.application_id = e.application_id AND o.at > e.at AND o.id <> e.id)
		ORDER BY e.at DESC LIMIT 1`, id).Scan(&last)
	switch {
	case err == nil:
		_, err = t.ExecContext(ctx, "UPDATE events SET at = ?, status = ?, note = ? WHERE id = ?", s.now(), status, markNote[status], last)
	case errors.Is(err, sql.ErrNoRows):
		_, err = t.ExecContext(ctx, "INSERT INTO events(application_id, at, status, note) VALUES (?, ?, ?, ?)", id, s.now(), status, markNote[status])
	}
	return err
}

// Delete an application. Its mails stay known by id (so they are not filed again) but point at nothing.
func (s *Store) DeleteApplication(ctx context.Context, id int64) error {
	return s.tx(ctx, func(t *sql.Tx) error {
		// its mails stay, under "Left out", in case you want one back
		if _, err := t.ExecContext(ctx, "UPDATE messages SET job = 0, application_id = NULL, by_you = 0, leftout = 'you' WHERE application_id = ?", id); err != nil {
			return err
		}
		res, err := t.ExecContext(ctx, "DELETE FROM applications WHERE id = ?", id)
		if err != nil {
			return err
		}
		if n, _ := res.RowsAffected(); n == 0 {
			return ErrNotFound
		}
		_, err = t.ExecContext(ctx, "DELETE FROM companies WHERE id NOT IN (SELECT company_id FROM applications) AND id NOT IN (SELECT company_id FROM rules)")
		return err
	})
}

// ---- nudges: no word from them for a while

func (s *Store) Nudges(ctx context.Context) ([]Application, error) {
	set, err := s.Settings(ctx)
	if err != nil {
		return nil, err
	}
	all, err := s.Applications(ctx, Filter{Status: "open", Sort: "waiting"})
	if err != nil {
		return nil, err
	}
	snoozed := map[int64]bool{}
	rows, err := s.db.QueryContext(ctx, "SELECT id FROM applications WHERE snoozed_until > ?", ts(s.Now()))
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var id int64
		rows.Scan(&id)
		snoozed[id] = true
	}
	rows.Close()
	out := []Application{}
	for _, a := range all {
		if a.Waiting >= set.NudgeDays && !a.Ghosted && a.NextInterview == nil && !snoozed[a.ID] {
			out = append(out, a)
		}
	}
	return out, nil
}

// ---- interviews for the calendar

type CalendarItem struct {
	ID          int64  `json:"id"`
	Title       string `json:"title"`
	Start       string `json:"start"`
	End         string `json:"end"`
	Description string `json:"description"`
}

// Interviews still to put on your calendar: in the future, not there yet.
func (s *Store) PendingCalendar(ctx context.Context) ([]CalendarItem, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT i.id, c.name, a.role, i.starts_at, i.ends_at, COALESCE(m.subject, '')
		FROM interviews i JOIN applications a ON a.id = i.application_id JOIN companies c ON c.id = a.company_id
		LEFT JOIN messages m ON m.id = i.message_id
		WHERE i.on_calendar = 0 AND i.starts_at > ? ORDER BY i.starts_at LIMIT 20`, ts(s.Now()))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []CalendarItem{}
	for rows.Next() {
		var it CalendarItem
		var company, role, subject string
		if err := rows.Scan(&it.ID, &company, &role, &it.Start, &it.End, &subject); err != nil {
			return nil, err
		}
		it.Title = "Interview: " + company
		if role != "" {
			it.Title += " · " + role
		}
		it.Description = "Added by Callback from the mail \"" + subject + "\". Check the mail for the link."
		out = append(out, it)
	}
	return out, rows.Err()
}

func (s *Store) CalendarDone(ctx context.Context, id int64, eventID string) error {
	res, err := s.db.ExecContext(ctx, "UPDATE interviews SET on_calendar = 1, calendar_event = ? WHERE id = ?", clip(eventID, 200), id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

// ---- companies

type Company struct {
	ID         int64  `json:"id"`
	Name       string `json:"name"`
	Domain     string `json:"domain"`
	Kind       string `json:"kind"`
	Size       string `json:"size"`
	Industry   string `json:"industry"`
	Logo       string `json:"logo"`
	Apps       int    `json:"applications"`
	Open       int    `json:"open"`
	Interviews int    `json:"interviews"`
	Offers     int    `json:"offers"`
	Rejected   int    `json:"rejected"`
	LastAt     string `json:"last_at"`
}

func (s *Store) Companies(ctx context.Context, q string) ([]Company, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT c.id, c.name, c.domain, c.kind, c.size, c.industry, c.logo,
		COUNT(a.id), SUM(a.status IN ('applied','assessment','interview')), SUM(a.stage IN ('interview','offer')),
		SUM(a.status = 'offer'), SUM(a.status = 'rejected'), COALESCE(MAX(COALESCE(a.last_mail_at, a.applied_on)), c.created_at)
		FROM companies c JOIN applications a ON a.company_id = c.id
		WHERE lower(c.name) LIKE ? GROUP BY c.id ORDER BY MAX(COALESCE(a.last_mail_at, a.applied_on)) DESC`, "%"+strings.ToLower(strings.TrimSpace(q))+"%")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Company{}
	for rows.Next() {
		var c Company
		if err := rows.Scan(&c.ID, &c.Name, &c.Domain, &c.Kind, &c.Size, &c.Industry, &c.Logo, &c.Apps, &c.Open,
			&c.Interviews, &c.Offers, &c.Rejected, &c.LastAt); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

func (s *Store) Company(ctx context.Context, id int64) (Company, error) {
	var c Company
	err := s.db.QueryRowContext(ctx, `SELECT c.id, c.name, c.domain, c.kind, c.size, c.industry, c.logo,
		COUNT(a.id), COALESCE(SUM(a.status IN ('applied','assessment','interview')), 0), COALESCE(SUM(a.stage IN ('interview','offer')), 0),
		COALESCE(SUM(a.status = 'offer'), 0), COALESCE(SUM(a.status = 'rejected'), 0), COALESCE(MAX(COALESCE(a.last_mail_at, a.applied_on)), c.created_at)
		FROM companies c LEFT JOIN applications a ON a.company_id = c.id WHERE c.id = ? GROUP BY c.id`, id).
		Scan(&c.ID, &c.Name, &c.Domain, &c.Kind, &c.Size, &c.Industry, &c.Logo, &c.Apps, &c.Open, &c.Interviews, &c.Offers, &c.Rejected, &c.LastAt)
	if errors.Is(err, sql.ErrNoRows) {
		return c, ErrNotFound
	}
	return c, err
}

type CompanyInput struct {
	Name     *string `json:"name"`
	Domain   *string `json:"domain"`
	Kind     *string `json:"kind"` // comma-separated tags
	Size     *string `json:"size"`
	Industry *string `json:"industry"`
}

// Edit a company. Renaming it onto another company you have merges the two.
func (s *Store) UpdateCompany(ctx context.Context, id int64, in CompanyInput) error {
	return s.tx(ctx, func(t *sql.Tx) error {
		var exists int
		if err := t.QueryRowContext(ctx, "SELECT 1 FROM companies WHERE id = ?", id).Scan(&exists); err != nil {
			return ErrNotFound
		}
		if in.Name != nil {
			name := clip(*in.Name, 80)
			key := classify.NameKey(name)
			if key == "" {
				return fmt.Errorf("%w: a company needs a name", ErrInvalid)
			}
			var other int64
			err := t.QueryRowContext(ctx, "SELECT id FROM companies WHERE key = ? AND id <> ?", key, id).Scan(&other)
			if err == nil { // merge into the one that already has the name
				for _, q := range []string{
					"UPDATE applications SET company_id = ? WHERE company_id = ?",
					"UPDATE OR REPLACE rules SET company_id = ? WHERE company_id = ?",
				} {
					if _, err := t.ExecContext(ctx, q, other, id); err != nil {
						return err
					}
				}
				var oldKey string
				t.QueryRowContext(ctx, "SELECT key FROM companies WHERE id = ?", id).Scan(&oldKey)
				if _, err := t.ExecContext(ctx, "INSERT OR REPLACE INTO rules(kind, key, company_id) VALUES ('name', ?, ?)", oldKey, other); err != nil {
					return err
				}
				_, err = t.ExecContext(ctx, `UPDATE companies SET domain = CASE WHEN domain = '' THEN (SELECT domain FROM companies WHERE id = ?) ELSE domain END WHERE id = ?`, id, other)
				if err != nil {
					return err
				}
				_, err = t.ExecContext(ctx, "DELETE FROM companies WHERE id = ?", id)
				return err
			} else if !errors.Is(err, sql.ErrNoRows) {
				return err
			}
			var oldKey string
			t.QueryRowContext(ctx, "SELECT key FROM companies WHERE id = ?", id).Scan(&oldKey)
			if _, err := t.ExecContext(ctx, "UPDATE companies SET name = ?, key = ? WHERE id = ?", name, key, id); err != nil {
				return err
			}
			// mails that spell it the old way still find it
			if _, err := t.ExecContext(ctx, "INSERT OR REPLACE INTO rules(kind, key, company_id) VALUES ('name', ?, ?)", oldKey, id); err != nil {
				return err
			}
		}
		sets, args := []string{}, []any{}
		for col, v := range map[string]*string{"domain": in.Domain, "kind": in.Kind, "size": in.Size, "industry": in.Industry} {
			if v != nil {
				val := clip(*v, 120)
				if col == "domain" {
					val = strings.TrimPrefix(strings.TrimPrefix(strings.ToLower(val), "https://"), "http://")
					val = strings.TrimPrefix(strings.TrimSuffix(val, "/"), "www.")
					sets = append(sets, "logo = ''", "enriched_at = NULL", "domain_by_you = 1")
				}
				sets = append(sets, col+" = ?")
				args = append(args, val)
			}
		}
		if len(sets) == 0 {
			return nil
		}
		args = append(args, id)
		_, err := t.ExecContext(ctx, "UPDATE companies SET "+strings.Join(sets, ", ")+" WHERE id = ?", args...)
		return err
	})
}

// Companies whose logo and facts haven't been looked up (or not for a month).
func (s *Store) CompaniesToEnrich(ctx context.Context, limit int) ([]Company, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id, name, domain FROM companies
		WHERE enriched_at IS NULL OR enriched_at < ? ORDER BY enriched_at IS NOT NULL, id LIMIT ?`, ts(s.Now().AddDate(0, -1, 0)), limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Company
	for rows.Next() {
		var c Company
		if err := rows.Scan(&c.ID, &c.Name, &c.Domain); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// Save what was found about a company. Empty values never overwrite what you set yourself.
func (s *Store) SaveEnrichment(ctx context.Context, id int64, domain, logo, size, industry, kind, wikidata string) error {
	_, err := s.db.ExecContext(ctx, `UPDATE companies SET
		domain = CASE WHEN domain = '' THEN ? ELSE domain END,
		logo = CASE WHEN ? <> '' THEN ? ELSE logo END,
		size = CASE WHEN size = '' THEN ? ELSE size END,
		industry = CASE WHEN industry = '' THEN ? ELSE industry END,
		kind = CASE WHEN kind = '' THEN ? ELSE kind END,
		wikidata = CASE WHEN wikidata = '' THEN ? ELSE wikidata END,
		enriched_at = ? WHERE id = ?`, domain, logo, logo, size, industry, kind, wikidata, s.now(), id)
	return err
}
