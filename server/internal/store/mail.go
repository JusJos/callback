package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/JusJos/callback/internal/classify"
)

// How much of a mail's text is kept: a hiring mail is a few KB; a newsletter can be far more.
const bodyMax = 20000

// Ingest files one mail: an application, an update to one, a question for you, or "left out". A mail sent again
// changes nothing, unless the server never kept its text: then it is read again with it.
//
// No mail is ever dropped: if filing it fails, it is kept anyway with a question for you.
func (s *Store) Ingest(ctx context.Context, m classify.Mail) (Outcome, error) {
	out := Outcome{ID: m.ID}
	m.ID = strings.TrimSpace(m.ID)
	if m.ID == "" {
		return out, fmt.Errorf("%w: a mail needs its id", ErrInvalid)
	}
	if m.Date.IsZero() {
		m.Date = s.Now()
	}
	var fetched int
	switch err := s.db.QueryRowContext(ctx, "SELECT fetched FROM messages WHERE id = ?", m.ID).Scan(&fetched); {
	case err == nil:
		if fetched != 0 {
			out.Seen = true
			return out, nil
		}
		err := s.tx(ctx, func(t *sql.Tx) error {
			if _, err := t.ExecContext(ctx, `UPDATE messages SET body = ?, fetched = 1,
				subject = CASE WHEN subject = '' THEN ? ELSE subject END, sender = CASE WHEN sender = '' THEN ? ELSE sender END,
				thread_id = CASE WHEN thread_id = '' THEN ? ELSE thread_id END WHERE id = ?`,
				clip(m.Body, bodyMax), clip(m.Subject, 300), clip(m.From, 200), m.ThreadID, m.ID); err != nil {
				return err
			}
			return s.reflow(ctx, t, []string{m.ID})
		})
		if err != nil {
			return out, err
		}
		return s.outcome(ctx, m.ID)
	case !errors.Is(err, sql.ErrNoRows):
		return out, err
	}
	err := s.tx(ctx, func(t *sql.Tx) error {
		var err error
		out, err = s.file(ctx, t, m, true)
		return err
	})
	if err == nil || ctx.Err() != nil {
		return out, err
	}
	// Keep it and ask, rather than lose it.
	keepErr := s.tx(ctx, func(t *sql.Tx) error {
		if _, err := t.ExecContext(ctx, `INSERT INTO messages(id, thread_id, received_at, job, subject, sender, snippet, body,
			headline, parsed, version, fetched) VALUES (?, ?, ?, 1, ?, ?, ?, ?, ?, '{}', ?, 1) ON CONFLICT(id) DO NOTHING`,
			m.ID, m.ThreadID, ts(m.Date), clip(m.Subject, 300), clip(m.From, 200), classify.Snippet(m.Body, 240),
			clip(m.Body, bodyMax), clip(m.Subject, 120), classify.Version); err != nil {
			return err
		}
		return ask(ctx, t, "company", m.ID, 0, []string{}, s.now())
	})
	if keepErr != nil {
		return out, errors.Join(err, keepErr)
	}
	return Outcome{ID: m.ID, Job: true, Question: "company"}, nil
}

func (s *Store) outcome(ctx context.Context, id string) (Outcome, error) {
	out := Outcome{ID: id}
	var app sql.NullInt64
	err := s.db.QueryRowContext(ctx, `SELECT job, application_id, COALESCE((SELECT kind FROM questions WHERE message_id = ?
		AND answered_at IS NULL LIMIT 1), '') FROM messages WHERE id = ?`, id, id).Scan(&out.Job, &app, &out.Question)
	out.ApplicationID = app.Int64
	return out, err
}

// Read a mail and write what it says; if it is about a job and place is set, file it too.
func (s *Store) file(ctx context.Context, t *sql.Tx, m classify.Mail, place bool) (Outcome, error) {
	out := Outcome{ID: m.ID}
	r := classify.Classify(m)
	left := ""
	if !r.Job {
		left = "parser"
		if r.Alert {
			left = "alert"
		}
	} else if hidden, err := ruled(ctx, t, r, m.Subject); err != nil {
		return out, err
	} else if hidden {
		r.Job, left = false, "rule"
	}
	if err := s.write(ctx, t, m, r, left); err != nil {
		return out, err
	}
	if !r.Job || !place {
		return out, nil
	}
	out.Job = true
	var err error
	out.ApplicationID, out.Question, err = s.place(ctx, t, mailRef{m.ID, m.ThreadID, m.Date, m.HasInvite}, r, hint{})
	return out, err
}

// Write a mail's row: what it says and why it is or isn't in the job list. Where it is placed is not touched.
func (s *Store) write(ctx context.Context, t *sql.Tx, m classify.Mail, r classify.Result, left string) error {
	parsed, _ := json.Marshal(stored{r, m.HasInvite})
	sum := classify.Summarize(r, m.Subject, m.Body)
	_, err := t.ExecContext(ctx, `INSERT INTO messages(id, thread_id, received_at, job, status, subject, sender, snippet, body,
		headline, gist, parsed, leftout, version, fetched) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, 1)
		ON CONFLICT(id) DO UPDATE SET job = excluded.job, status = excluded.status, subject = excluded.subject,
		sender = excluded.sender, snippet = excluded.snippet, headline = excluded.headline, gist = excluded.gist,
		parsed = excluded.parsed, leftout = excluded.leftout, version = excluded.version`,
		m.ID, m.ThreadID, ts(m.Date), r.Job, string(r.Status), clip(m.Subject, 300), clip(m.From, 200),
		classify.Snippet(m.Body, 240), clip(m.Body, bodyMax), sum.Headline, sum.Gist, string(parsed), left, classify.Version)
	return err
}

// ---- reading mails again

// A stored mail, as the rules read it.
type keptMail struct {
	classify.Mail
	app     sql.NullInt64
	byYou   bool
	leftout string
	job     bool
}

func loadKept(ctx context.Context, t *sql.Tx, where string, args ...any) ([]keptMail, error) {
	rows, err := t.QueryContext(ctx, `SELECT id, thread_id, received_at, sender, subject, CASE WHEN body <> '' THEN body ELSE snippet END,
		parsed, application_id, by_you, leftout, job FROM messages WHERE `+where+` ORDER BY received_at, id`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []keptMail
	for rows.Next() {
		var k keptMail
		var at, parsed string
		if err := rows.Scan(&k.ID, &k.ThreadID, &at, &k.From, &k.Subject, &k.Body, &parsed, &k.app, &k.byYou, &k.leftout, &k.job); err != nil {
			return nil, err
		}
		k.Date, _ = time.Parse(time.RFC3339, at)
		var st stored
		if json.Unmarshal([]byte(parsed), &st) == nil {
			k.HasInvite = st.HasInvite
		}
		out = append(out, k)
	}
	return out, rows.Err()
}

// Read these mails again with today's rules, and with them every other mail of the applications they were in,
// so a better reading of one mail can fix the whole application. What you decided stays: a mail you placed
// stays where you put it, a mail you said isn't a job stays out, an application you edited stays.
func (s *Store) reflow(ctx context.Context, t *sql.Tx, ids []string) error {
	if len(ids) == 0 {
		return nil
	}
	in := func(list []string) (string, []any) {
		args := make([]any, len(list))
		for i, v := range list {
			args[i] = v
		}
		return "(?" + strings.Repeat(",?", len(list)-1) + ")", args
	}
	// the applications these mails are in, and all of their mails
	set := map[string]bool{}
	apps := map[int64]bool{}
	for start := 0; start < len(ids); start += 500 {
		part := ids[start:min(start+500, len(ids))]
		q, args := in(part)
		rows, err := t.QueryContext(ctx, "SELECT id, application_id FROM messages WHERE id IN "+q, args...)
		if err != nil {
			return err
		}
		for rows.Next() {
			var id string
			var app sql.NullInt64
			if err := rows.Scan(&id, &app); err != nil {
				rows.Close()
				return err
			}
			set[id] = true
			if app.Valid {
				apps[app.Int64] = true
			}
		}
		rows.Close()
	}
	for app := range apps {
		rows, err := t.QueryContext(ctx, "SELECT id FROM messages WHERE application_id = ?", app)
		if err != nil {
			return err
		}
		for rows.Next() {
			var id string
			if rows.Scan(&id) == nil {
				set[id] = true
			}
		}
		rows.Close()
	}
	all := make([]string, 0, len(set))
	for id := range set {
		all = append(all, id)
	}
	sort.Strings(all)
	var mails []keptMail
	for start := 0; start < len(all); start += 500 {
		q, args := in(all[start:min(start+500, len(all))])
		part, err := loadKept(ctx, t, "id IN "+q, args...)
		if err != nil {
			return err
		}
		mails = append(mails, part...)
	}
	sort.SliceStable(mails, func(i, j int) bool { return mails[i].Date.Before(mails[j].Date) })

	// let go of what the rules decided before
	now := s.now()
	for _, k := range mails {
		if k.byYou || k.leftout == "you" {
			continue
		}
		for _, q := range []string{
			"DELETE FROM questions WHERE message_id = ? AND answered_at IS NULL",
			"DELETE FROM interviews WHERE message_id = ? AND calendar_event = ''",
			"UPDATE messages SET application_id = NULL WHERE id = ?",
		} {
			if _, err := t.ExecContext(ctx, q, k.ID); err != nil {
				return err
			}
		}
	}
	for app := range apps {
		// what you answered or skipped about a mail outlives the application it was asked on, which may be made
		// again: it is not asked again
		if _, err := t.ExecContext(ctx, `UPDATE questions SET application_id = NULL WHERE application_id = ?
			AND answered_at IS NOT NULL AND message_id IS NOT NULL`, app); err != nil {
			return err
		}
		if err := dropIfEmpty(ctx, t, app, now); err != nil {
			return err
		}
		// an application that stays (you touched it) takes its role from the mails again, unless you typed it
		if _, err := t.ExecContext(ctx, `UPDATE applications SET role = '', role_key = '', role_type = ''
			WHERE id = ? AND role_by_you = 0 AND manual = 0`, app); err != nil {
			return err
		}
	}
	// and read them again, oldest first, so threads and applications form in the order they happened
	touched := map[int64]bool{}
	for _, k := range mails {
		if k.Subject == "" && k.Body == "" { // known only by id: nothing to read until the collector sends it
			continue
		}
		switch {
		case k.leftout == "you":
			r := classify.Classify(k.Mail)
			if err := s.write(ctx, t, k.Mail, notJobResult(r), "you"); err != nil {
				return err
			}
		case k.byYou: // you said it is a job and where it goes (or are being asked where)
			r := classify.AsJob(k.Mail)
			if err := s.write(ctx, t, k.Mail, r, ""); err != nil {
				return err
			}
			if k.app.Valid {
				if err := fill(ctx, t, k.app.Int64, r.Role, r); err != nil {
					return err
				}
				touched[k.app.Int64] = true
			}
		default:
			out, err := s.file(ctx, t, k.Mail, true)
			if err != nil {
				return err
			}
			if out.ApplicationID != 0 {
				touched[out.ApplicationID] = true
			}
		}
	}
	for app := range touched {
		if err := recompute(ctx, t, app, now); err != nil {
			return err
		}
	}
	return tidy(ctx, t, now)
}

func notJobResult(r classify.Result) classify.Result {
	r.Job = false
	return r
}

// What you put into an application yourself: it keeps one with no mail left. Picking its role from the mail's
// own words is not among them: when every mail turns out not to be about a job, neither is the application.
// (While mails are read again a picked role does hold it, so they can come back to it: see dropIfEmpty.)
const yourWork = `a.manual + (a.notes <> '') + (a.salary <> '') + (a.location <> '') + (a.referral <> '')
		+ (a.recruiter <> '') + (a.job_url <> '') + (a.work_mode <> '')
		+ (SELECT COUNT(*) FROM events WHERE application_id = a.id)
		+ (SELECT COUNT(*) FROM interviews WHERE application_id = a.id AND calendar_event <> '')`

// An application the rules made, now without mails, goes. One you added to or picked a role for stays, so its
// mails, read again, come back to it; tidy then sweeps those no mail came back to.
func dropIfEmpty(ctx context.Context, t *sql.Tx, app int64, now string) error {
	var mails, yours int
	err := t.QueryRowContext(ctx, `SELECT (SELECT COUNT(*) FROM messages WHERE application_id = a.id), `+yourWork+` + a.role_by_you
		FROM applications a WHERE a.id = ?`, app).Scan(&mails, &yours)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	if mails == 0 && yours == 0 {
		_, err = t.ExecContext(ctx, "DELETE FROM applications WHERE id = ?", app)
		return err
	}
	return recompute(ctx, t, app, now)
}

// After reading again: questions that are answered by now, and companies the rules made that have nothing left.
func tidy(ctx context.Context, t *sql.Tx, now string) error {
	for _, q := range []string{
		`UPDATE questions SET answered_at = ? WHERE kind = 'role' AND answered_at IS NULL
			AND application_id IN (SELECT id FROM applications WHERE role <> '')`,
	} {
		if _, err := t.ExecContext(ctx, q, now); err != nil {
			return err
		}
	}
	// applications an older reading made from mails that aren't about a job, with nothing of yours in them
	if _, err := t.ExecContext(ctx, `DELETE FROM applications WHERE id IN (SELECT a.id FROM applications a
		WHERE NOT EXISTS (SELECT 1 FROM messages WHERE application_id = a.id) AND `+yourWork+` = 0)`); err != nil {
		return err
	}
	_, err := t.ExecContext(ctx, `DELETE FROM companies WHERE id NOT IN (SELECT company_id FROM applications)
		AND id NOT IN (SELECT company_id FROM rules WHERE kind <> 'slug')`)
	return err
}

// NeedsReread: the rules are newer than the ones that read the mails.
func (s *Store) NeedsReread(ctx context.Context) bool {
	var have string
	s.db.QueryRowContext(ctx, "SELECT value FROM settings WHERE key = 'rules_version'").Scan(&have)
	return have != fmt.Sprint(classify.Version)
}

// Reread every mail whose text is kept, when the rules are newer than what read them. Run at start.
func (s *Store) Reread(ctx context.Context) (int, error) {
	if !s.NeedsReread(ctx) {
		return 0, nil
	}
	n := 0
	err := s.tx(ctx, func(t *sql.Tx) error {
		rows, err := t.QueryContext(ctx, "SELECT id FROM messages WHERE subject <> '' OR body <> ''")
		if err != nil {
			return err
		}
		var ids []string
		for rows.Next() {
			var id string
			if rows.Scan(&id) == nil {
				ids = append(ids, id)
			}
		}
		rows.Close()
		n = len(ids)
		if err := s.reflow(ctx, t, ids); err != nil {
			return err
		}
		_, err = t.ExecContext(ctx, `INSERT INTO settings(key, value) VALUES ('rules_version', ?)
			ON CONFLICT(key) DO UPDATE SET value = excluded.value`, fmt.Sprint(classify.Version))
		return err
	})
	return n, err
}

// Mails the server knows only by id or without their text, newest first: the collector sends them again.
func (s *Store) ToRefetch(ctx context.Context, limit int) ([]string, error) {
	rows, err := s.db.QueryContext(ctx, "SELECT id FROM messages WHERE fetched = 0 ORDER BY received_at DESC LIMIT ?", limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []string{}
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out = append(out, id)
	}
	return out, rows.Err()
}

// Gone: these mails are no longer in Gmail; stop asking for them. What was kept of them stays.
func (s *Store) Gone(ctx context.Context, ids []string) error {
	return s.tx(ctx, func(t *sql.Tx) error {
		for _, id := range ids {
			if _, err := t.ExecContext(ctx, "UPDATE messages SET fetched = 2 WHERE id = ? AND fetched = 0", id); err != nil {
				return err
			}
		}
		return nil
	})
}

// ---- "not a job mail", learned

var reDigits = regexp.MustCompile(`[0-9]+`)

// The kind of subject: without names, companies and numbers ("Justin, view Priya's post" → "view post").
func subjectShape(subject string) string {
	subject = strings.TrimSpace(regexp.MustCompile(`^(?i:(?:re|fwd?|fw)\s*:\s*)+`).ReplaceAllString(subject, ""))
	var keep []string
	for i, w := range strings.Fields(subject) {
		if i > 0 && strings.ToLower(w) != w {
			continue // a name: "Priya's", "Orbitly", "SDE"
		}
		w = strings.Trim(reDigits.ReplaceAllString(strings.ToLower(w), ""), ".,:;!?'\"()[]-|")
		if w == "" || strings.HasSuffix(w, "'s") {
			continue
		}
		keep = append(keep, w)
	}
	return strings.Join(keep, " ")
}

// The patterns a mail you said isn't a job teaches: its own sender, unless that sender mails for many
// companies (a job site, a hiring system), then that sender with that kind of subject.
func notJobKeys(r classify.Result, subject string) (sender, shape string) {
	if r.SenderAddr == "" {
		return "", ""
	}
	addr := strings.ToLower(r.SenderAddr)
	if sh := subjectShape(subject); sh != "" {
		shape = "shape:" + addr + "|" + sh
	}
	if !r.SharedSender {
		sender = "sender:" + addr
	}
	return sender, shape
}

// Does a rule you taught leave this mail out? Never a mail about your own application ("your application was
// sent to Acme", "you applied for 1 job"): each of those is an application of its own, and saying one isn't a job
// says nothing about the next one, sent to another company. A sender rule also gives way when the mail says
// something big happened (a test, an interview, an offer, a no): those are never hidden by a guess.
func ruled(ctx context.Context, t *sql.Tx, r classify.Result, subject string) (bool, error) {
	if r.Yours && r.Status.Rank() >= classify.Applied.Rank() {
		return false, nil
	}
	sender, shape := notJobKeys(r, subject)
	var n int
	err := t.QueryRowContext(ctx, "SELECT COUNT(*) FROM notjob WHERE key = ?", shape).Scan(&n)
	if err != nil || n > 0 {
		return n > 0, err
	}
	if sender == "" || r.Status.Rank() > classify.Applied.Rank() {
		return false, nil
	}
	err = t.QueryRowContext(ctx, "SELECT COUNT(*) FROM notjob WHERE key = ?", sender).Scan(&n)
	return n > 0, err
}

// You said a mail isn't about a job: it leaves the job list (kept under "Left out"), and mails like it stay out.
func (s *Store) notJob(ctx context.Context, t *sql.Tx, msgID string) error {
	ks, err := loadKept(ctx, t, "id = ?", msgID)
	if err != nil {
		return err
	}
	if len(ks) == 0 {
		return ErrNotFound
	}
	k := ks[0]
	if _, err := t.ExecContext(ctx, `UPDATE messages SET job = 0, application_id = NULL, by_you = 0, leftout = 'you' WHERE id = ?`, msgID); err != nil {
		return err
	}
	if _, err := t.ExecContext(ctx, "UPDATE questions SET answered_at = ? WHERE message_id = ? AND answered_at IS NULL", s.now(), msgID); err != nil {
		return err
	}
	if _, err := t.ExecContext(ctx, "DELETE FROM interviews WHERE message_id = ? AND calendar_event = ''", msgID); err != nil {
		return err
	}
	r := classify.Classify(k.Mail)
	if r.SenderAddr != "" {
		sender, shape := notJobKeys(r, k.Subject)
		for _, key := range []string{sender, shape} {
			if key == "" {
				continue
			}
			if _, err := t.ExecContext(ctx, "INSERT OR IGNORE INTO notjob(key, created_at) VALUES (?, ?)", key, s.now()); err != nil {
				return err
			}
		}
		// the open questions about mails like it go too
		rows, err := t.QueryContext(ctx, `SELECT m.id FROM messages m WHERE m.job = 1 AND m.by_you = 0 AND m.id <> ? AND
			m.id IN (SELECT message_id FROM questions WHERE answered_at IS NULL AND message_id IS NOT NULL)`, msgID)
		if err != nil {
			return err
		}
		var open []string
		for rows.Next() {
			var id string
			if rows.Scan(&id) == nil {
				open = append(open, id)
			}
		}
		rows.Close()
		var like []string
		for _, id := range open {
			ok, err := s.sameKind(ctx, t, id)
			if err != nil {
				return err
			}
			if ok {
				like = append(like, id)
			}
		}
		if err := s.reflow(ctx, t, like); err != nil {
			return err
		}
	}
	if k.app.Valid {
		if err := dropIfEmpty(ctx, t, k.app.Int64, s.now()); err != nil {
			return err
		}
	}
	return tidy(ctx, t, s.now())
}

// Would a rule you taught leave this stored mail out now?
func (s *Store) sameKind(ctx context.Context, t *sql.Tx, id string) (bool, error) {
	ks, err := loadKept(ctx, t, "id = ?", id)
	if err != nil || len(ks) == 0 {
		return false, err
	}
	r := classify.Classify(ks[0].Mail)
	if !r.Job {
		return true, nil
	}
	return ruled(ctx, t, r, ks[0].Subject)
}

// NotJob marks a mail as not about a job, from the timeline.
func (s *Store) NotJob(ctx context.Context, msgID string) error {
	return s.tx(ctx, func(t *sql.Tx) error { return s.notJob(ctx, t, strings.TrimSpace(msgID)) })
}

// Rescue: a left-out mail is about a job after all. It is read as one, and the rule that left it out is forgotten.
func (s *Store) Rescue(ctx context.Context, msgID string) (Outcome, error) {
	var out Outcome
	err := s.tx(ctx, func(t *sql.Tx) error {
		ks, err := loadKept(ctx, t, "id = ? AND job = 0", strings.TrimSpace(msgID))
		if err != nil {
			return err
		}
		if len(ks) == 0 || ks[0].Subject == "" && ks[0].Body == "" {
			return ErrNotFound
		}
		k := ks[0]
		r := classify.AsJob(k.Mail)
		sender, shape := notJobKeys(r, k.Subject)
		if _, err := t.ExecContext(ctx, "DELETE FROM notjob WHERE key IN (?, ?)", sender, shape); err != nil {
			return err
		}
		if err := s.write(ctx, t, k.Mail, r, ""); err != nil {
			return err
		}
		out = Outcome{ID: k.ID, Job: true}
		out.ApplicationID, out.Question, err = s.place(ctx, t, mailRef{k.ID, k.ThreadID, k.Date, k.HasInvite}, r, hint{})
		if err != nil {
			return err
		}
		_, err = t.ExecContext(ctx, "UPDATE messages SET by_you = 1 WHERE id = ?", k.ID)
		return err
	})
	return out, err
}

// ---- reading mails in the app

// One mail as the timeline shows it.
type MailItem struct {
	ID            string `json:"id"`
	At            string `json:"at"`
	Status        string `json:"status"`
	Headline      string `json:"headline"`
	Gist          string `json:"gist"`
	Subject       string `json:"subject"`
	Sender        string `json:"sender"`
	ApplicationID int64  `json:"application_id,omitempty"`
	CompanyID     int64  `json:"company_id,omitempty"`
	Company       string `json:"company,omitempty"`
	Domain        string `json:"domain,omitempty"`
	Logo          string `json:"logo,omitempty"`
	Role          string `json:"role,omitempty"`
	LeftOut       string `json:"left_out,omitempty"`
	HasText       bool   `json:"has_text"`
}

const mailItemCols = `m.id, m.received_at, m.status, m.headline, m.gist, m.subject, m.sender, COALESCE(m.application_id, 0),
	COALESCE(c.id, 0), COALESCE(c.name, ''), COALESCE(c.domain, ''), COALESCE(c.logo, ''), COALESCE(a.role, ''), m.leftout,
	m.body <> '' OR m.snippet <> ''`

func scanMailItem(rows interface{ Scan(...any) error }) (MailItem, error) {
	var it MailItem
	err := rows.Scan(&it.ID, &it.At, &it.Status, &it.Headline, &it.Gist, &it.Subject, &it.Sender, &it.ApplicationID,
		&it.CompanyID, &it.Company, &it.Domain, &it.Logo, &it.Role, &it.LeftOut, &it.HasText)
	if it.Headline == "" {
		it.Headline = it.Subject
	}
	return it, err
}

type ActivityFilter struct {
	Before    string // received_at of the last item shown: the next page
	CompanyID int64
	Limit     int
}

// Activity: your job mails, newest first, for the home timeline.
func (s *Store) Activity(ctx context.Context, f ActivityFilter) ([]MailItem, error) {
	if f.Limit <= 0 || f.Limit > 500 {
		f.Limit = 60
	}
	where, args := []string{"m.job = 1"}, []any{}
	if f.Before != "" {
		where, args = append(where, "m.received_at < ?"), append(args, f.Before)
	}
	if f.CompanyID != 0 {
		where, args = append(where, "a.company_id = ?"), append(args, f.CompanyID)
	}
	args = append(args, f.Limit)
	rows, err := s.db.QueryContext(ctx, `SELECT `+mailItemCols+` FROM messages m
		LEFT JOIN applications a ON a.id = m.application_id LEFT JOIN companies c ON c.id = a.company_id
		WHERE `+strings.Join(where, " AND ")+` ORDER BY m.received_at DESC LIMIT ?`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []MailItem{}
	for rows.Next() {
		it, err := scanMailItem(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, it)
	}
	return out, rows.Err()
}

// Left out: mails the collector found that aren't in your job list, with why, so nothing is ever lost.
func (s *Store) LeftOut(ctx context.Context, limit int) ([]MailItem, error) {
	if limit <= 0 || limit > 500 {
		limit = 200
	}
	rows, err := s.db.QueryContext(ctx, `SELECT `+mailItemCols+` FROM messages m
		LEFT JOIN applications a ON a.id = m.application_id LEFT JOIN companies c ON c.id = a.company_id
		WHERE m.job = 0 AND (m.subject <> '' OR m.body <> '') ORDER BY m.received_at DESC LIMIT ?`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []MailItem{}
	for rows.Next() {
		it, err := scanMailItem(rows)
		if err != nil {
			return nil, err
		}
		if it.LeftOut == "" {
			it.LeftOut = "parser"
		}
		out = append(out, it)
	}
	return out, rows.Err()
}

// The whole mail, to read in the app.
type MailFull struct {
	MailItem
	Text string `json:"text"`
}

func (s *Store) Mail(ctx context.Context, id string) (MailFull, error) {
	var out MailFull
	var body, snippet string
	err := s.db.QueryRowContext(ctx, `SELECT `+mailItemCols+`, m.body, m.snippet FROM messages m
		LEFT JOIN applications a ON a.id = m.application_id LEFT JOIN companies c ON c.id = a.company_id
		WHERE m.id = ?`, id).Scan(&out.ID, &out.At, &out.Status, &out.Headline, &out.Gist, &out.Subject, &out.Sender,
		&out.ApplicationID, &out.CompanyID, &out.Company, &out.Domain, &out.Logo, &out.Role, &out.LeftOut, &out.HasText, &body, &snippet)
	if errors.Is(err, sql.ErrNoRows) {
		return out, ErrNotFound
	}
	if out.Headline == "" {
		out.Headline = out.Subject
	}
	out.Text = readable(body)
	if out.Text == "" {
		out.Text = snippet
	}
	return out, err
}

var (
	reManyBlank = regexp.MustCompile(`\n{3,}`)
	reTrailing  = regexp.MustCompile(`[ \t]+\n`)
	// a line that is only a divider: "-----", "*****", "=====", "_____"
	reDivider = regexp.MustCompile(`(?m)^[ \t]*([-*=_~#.\x{2500}\x{2014}])(?:[ \t]*[-*=_~#.\x{2500}\x{2014}]){5,}[ \t]*$`)
)

// A mail's text as people read it: tidy lines, no runs of blank lines, HTML codes ("&nbsp;", "&amp;") decoded,
// no divider lines. Links stay whole: the reader shows each one short.
func readable(body string) string {
	body = strings.ReplaceAll(body, "\r\n", "\n")
	body = html.UnescapeString(body)
	body = strings.NewReplacer("\u00a0", " ", "\u200b", "", "\u200c", "", "\u200d", "", "\ufeff", "", "\u034f", "", "\u00ad", "").Replace(body)
	body = reDivider.ReplaceAllString(body, "")
	body = reTrailing.ReplaceAllString(body, "\n")
	return strings.TrimSpace(reManyBlank.ReplaceAllString(body, "\n\n"))
}
