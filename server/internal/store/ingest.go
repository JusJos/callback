package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/JusJos/callback/internal/classify"
)

// What happened to one mail.
type Outcome struct {
	ID            string `json:"id"`
	Job           bool   `json:"job"`
	Seen          bool   `json:"seen,omitempty"` // sent before: nothing changed
	ApplicationID int64  `json:"application_id,omitempty"`
	Question      string `json:"question,omitempty"` // what the app now asks you about it
}

// A mail as the store keeps it: enough to place it again after you answer a question.
type mailRef struct {
	ID        string
	Thread    string
	At        time.Time
	HasInvite bool
}

// Your answers, when placing a mail again.
type hint struct {
	CompanyID int64
	Role      string
	AppID     int64
	NewApp    bool
}

// What classify found in a mail, kept to place it again after you answer.
type stored struct {
	classify.Result
	HasInvite bool `json:"has_invite,omitempty"`
}

// Place a mail: find or make its company and application, or ask.
func (s *Store) place(ctx context.Context, t *sql.Tx, ref mailRef, r classify.Result, h hint) (int64, string, error) {
	companyID := h.CompanyID
	if companyID == 0 {
		var err error
		if companyID, err = resolveCompany(ctx, t, r, s.now()); err != nil {
			return 0, "", err
		}
	}
	appID := h.AppID
	// The same Gmail thread is the same application.
	if appID == 0 && !h.NewApp && ref.Thread != "" {
		var id, cid sql.NullInt64
		err := t.QueryRowContext(ctx, `SELECT m.application_id, a.company_id FROM messages m JOIN applications a ON a.id = m.application_id
			WHERE m.thread_id = ? AND m.id <> ? ORDER BY m.received_at LIMIT 1`, ref.Thread, ref.ID).Scan(&id, &cid)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return 0, "", err
		}
		if id.Valid && (companyID == 0 || cid.Int64 == companyID) {
			appID, companyID = id.Int64, cid.Int64
		}
	}
	if appID == 0 && companyID == 0 {
		return 0, "company", ask(ctx, t, "company", ref.ID, 0, companySuggestions(ctx, t, r), s.now())
	}
	role := strings.TrimSpace(h.Role)
	if role == "" {
		role = r.Role
	}
	askRole := false
	if appID == 0 {
		var choices []appChoice
		var err error
		appID, choices, err = findApp(ctx, t, companyID, role, r, ref.At, h.NewApp)
		if err != nil {
			return 0, "", err
		}
		if appID == 0 && len(choices) > 1 {
			return 0, "which", ask(ctx, t, "which", ref.ID, 0, choices, s.now())
		}
		if appID == 0 {
			if appID, err = newApp(ctx, t, companyID, role, r, ref.At, s.now()); err != nil {
				return 0, "", err
			}
			askRole = role == ""
		}
	}
	if _, err := t.ExecContext(ctx, "UPDATE messages SET application_id = ? WHERE id = ?", appID, ref.ID); err != nil {
		return 0, "", err
	}
	if err := fill(ctx, t, appID, role, r); err != nil {
		return 0, "", err
	}
	if err := recompute(ctx, t, appID, s.now()); err != nil {
		return 0, "", err
	}
	question := ""
	if r.Interview != nil {
		if r.Interview.Exact {
			if _, err := t.ExecContext(ctx, `INSERT INTO interviews(application_id, message_id, starts_at, ends_at, on_calendar)
				VALUES (?, ?, ?, ?, ?) ON CONFLICT(application_id, starts_at) DO NOTHING`,
				appID, ref.ID, ts(r.Interview.Start), ts(r.Interview.End), ref.HasInvite); err != nil {
				return 0, "", err
			}
		} else if !ref.HasInvite {
			question = "time"
			if err := ask(ctx, t, "time", ref.ID, appID, map[string]string{"guess": day(r.Interview.Start)}, s.now()); err != nil {
				return 0, "", err
			}
		}
	}
	if askRole && question == "" {
		question = "role"
		if err := ask(ctx, t, "role", ref.ID, appID, recentRoles(ctx, t), s.now()); err != nil {
			return 0, "", err
		}
	}
	return appID, question, nil
}

// The company a mail is about: what you taught it first, then the domain, then the name it found.
func resolveCompany(ctx context.Context, t *sql.Tx, r classify.Result, now string) (int64, error) {
	r.Company = classify.Canonical(r.Company) // "Amex" you typed is American Express
	lookup := func(q string, args ...any) (int64, error) {
		var id int64
		err := t.QueryRowContext(ctx, q, args...).Scan(&id)
		if errors.Is(err, sql.ErrNoRows) {
			return 0, nil
		}
		return id, err
	}
	rule := func(kind, key string) (int64, error) {
		if key == "" {
			return 0, nil
		}
		return lookup("SELECT company_id FROM rules WHERE kind = ? AND key = ?", kind, key)
	}
	tries := []func() (int64, error){
		func() (int64, error) { return rule("slug", r.Slug) },
		func() (int64, error) {
			if r.SharedSender {
				return 0, nil
			}
			return rule("sender", r.SenderAddr)
		},
		func() (int64, error) { return rule("domain", r.Domain) },
		func() (int64, error) {
			if r.Domain == "" {
				return 0, nil
			}
			return lookup("SELECT id FROM companies WHERE domain = ? ORDER BY id LIMIT 1", r.Domain)
		},
		func() (int64, error) { return rule("name", classify.NameKey(r.Company)) },
		func() (int64, error) {
			if r.Company == "" {
				return 0, nil
			}
			return lookup("SELECT id FROM companies WHERE key = ?", classify.NameKey(r.Company))
		},
		// a hiring-system link named after the company's own domain: jobs.lever.co/fernway and fernway.com
		func() (int64, error) {
			if r.Slug == "" {
				return 0, nil
			}
			return lookup("SELECT id FROM companies WHERE domain LIKE ? ESCAPE '\\' ORDER BY id LIMIT 1", likeEscape(r.Slug)+".%")
		},
		// the short name a link or domain gave before ("Fernway"), now that a mail spells it out ("Fernway Logistics")
		func() (int64, error) {
			for _, short := range []string{r.Slug, strings.Split(r.Domain, ".")[0]} {
				key := classify.NameKey(strings.ReplaceAll(short, "-", ""))
				if len(key) < 4 {
					continue
				}
				var id int64
				var name string
				err := t.QueryRowContext(ctx, "SELECT id, name FROM companies WHERE key = ?", key).Scan(&id, &name)
				if errors.Is(err, sql.ErrNoRows) {
					continue
				}
				if err != nil {
					return 0, err
				}
				full := strings.TrimSpace(r.Company)
				if !strings.Contains(name, " ") && strings.HasPrefix(strings.ToLower(full), strings.ToLower(name)+" ") {
					if _, err := t.ExecContext(ctx, "UPDATE companies SET name = ?, key = ? WHERE id = ? AND NOT EXISTS (SELECT 1 FROM companies WHERE key = ?)",
						clip(full, 80), classify.NameKey(full), id, classify.NameKey(full)); err != nil {
						return 0, err
					}
				}
				return id, nil
			}
			return 0, nil
		},
	}
	// A company an older reading stored under a name that isn't one ("Tracking" for fernway.com) gives way when
	// the mail names the company: another match wins, and with none it takes the mail's name.
	named := r.Company != "" && classify.NameKey(r.Company) != "" && !classify.JunkName(r.Company)
	var junk int64
	for _, try := range tries {
		id, err := try()
		if err != nil {
			return 0, err
		}
		if id == 0 {
			continue
		}
		if named {
			var name string
			if err := t.QueryRowContext(ctx, "SELECT name FROM companies WHERE id = ?", id).Scan(&name); err != nil {
				return 0, err
			}
			if classify.JunkName(name) {
				if junk == 0 {
					junk = id
				}
				continue
			}
		}
		if r.Domain != "" {
			// a website learned from the company's own mail: look its logo up again
			_, err = t.ExecContext(ctx, "UPDATE companies SET domain = ?, logo = '', enriched_at = NULL WHERE id = ? AND domain = ''", r.Domain, id)
		}
		return id, err
	}
	if junk != 0 {
		key := classify.NameKey(r.Company)
		_, err := t.ExecContext(ctx, "UPDATE companies SET name = ?, key = ? WHERE id = ? AND NOT EXISTS (SELECT 1 FROM companies WHERE key = ?)",
			clip(r.Company, 80), key, junk, key)
		return junk, err
	}
	if r.Company == "" || classify.NameKey(r.Company) == "" {
		return 0, nil
	}
	id, err := createCompany(ctx, t, r.Company, r.Domain, now)
	if err == nil && r.Slug != "" {
		_, err = t.ExecContext(ctx, "INSERT OR IGNORE INTO rules(kind, key, company_id) VALUES ('slug', ?, ?)", r.Slug, id)
	}
	return id, err
}

func createCompany(ctx context.Context, t *sql.Tx, name, domain, now string) (int64, error) {
	name = clip(name, 80)
	key := classify.NameKey(name)
	if key == "" {
		return 0, fmt.Errorf("%w: a company needs a name", ErrInvalid)
	}
	var id int64
	err := t.QueryRowContext(ctx, `INSERT INTO companies(name, key, domain, created_at) VALUES (?, ?, ?, ?)
		ON CONFLICT(key) DO UPDATE SET domain = CASE WHEN companies.domain = '' THEN excluded.domain ELSE companies.domain END
		RETURNING id`, name, key, domain, now).Scan(&id)
	return id, err
}

type appChoice struct {
	ID        int64  `json:"id"`
	Role      string `json:"role"`
	AppliedOn string `json:"applied_on"`
	Status    string `json:"status"`
}

// Which of the company's applications a mail is about. 0 and no choices: make a new one. 0 and choices: ask.
func findApp(ctx context.Context, t *sql.Tx, companyID int64, role string, r classify.Result, at time.Time, forceNew bool) (int64, []appChoice, error) {
	if forceNew {
		return 0, nil, nil
	}
	rows, err := t.QueryContext(ctx, `SELECT id, role, job_id, status, applied_on, COALESCE(last_mail_at, created_at)
		FROM applications WHERE company_id = ? ORDER BY applied_on DESC, id DESC`, companyID)
	if err != nil {
		return 0, nil, err
	}
	type app struct {
		appChoice
		jobID, last string
	}
	var apps []app
	for rows.Next() {
		var a app
		if err := rows.Scan(&a.ID, &a.Role, &a.jobID, &a.Status, &a.AppliedOn, &a.last); err != nil {
			rows.Close()
			return 0, nil, err
		}
		apps = append(apps, a)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return 0, nil, err
	}
	if r.JobID != "" {
		for _, a := range apps {
			if strings.EqualFold(a.jobID, r.JobID) {
				return a.ID, nil, nil
			}
		}
	}
	recent := func(a app) bool {
		l, err := time.Parse(time.RFC3339, a.last)
		return err != nil || at.Sub(l) < 180*24*time.Hour
	}
	open := func(a app) bool { return a.Status != "rejected" && a.Status != "withdrawn" && a.Status != "offer" }
	if role != "" {
		best, bestScore := int64(0), 0.0
		for _, a := range apps {
			if sc := RoleSimilarity(a.Role, role); sc > bestScore {
				best, bestScore = a.ID, sc
			}
		}
		if bestScore >= 0.75 {
			return best, nil, nil
		}
		// an application still waiting for its role, from the same stretch of time
		var blank []app
		for _, a := range apps {
			if a.Role == "" && open(a) && recent(a) {
				blank = append(blank, a)
			}
		}
		if len(blank) == 1 {
			return blank[0].ID, nil, nil
		}
		return 0, nil, nil
	}
	var live []app
	for _, a := range apps {
		if open(a) && recent(a) {
			live = append(live, a)
		}
	}
	switch {
	case len(live) == 1:
		return live[0].ID, nil, nil
	case len(live) > 1:
		var choices []appChoice
		for _, a := range live {
			choices = append(choices, a.appChoice)
		}
		return 0, choices, nil
	}
	// nothing open: a reply ("we're still reviewing", a late rejection) belongs to the latest one
	if r.Status != classify.Applied && len(apps) > 0 && recent(apps[0]) {
		return apps[0].ID, nil, nil
	}
	return 0, nil, nil
}

func newApp(ctx context.Context, t *sql.Tx, companyID int64, role string, r classify.Result, at time.Time, now string) (int64, error) {
	var id int64
	err := t.QueryRowContext(ctx, `INSERT INTO applications(company_id, role, role_key, role_type, job_id, source, applied_on, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?) RETURNING id`, companyID, clip(role, 120), RoleKey(role), classify.RoleType(role),
		clip(r.JobID, 40), clip(r.Source, 40), day(at), now, now).Scan(&id)
	return id, err
}

// Fill what the application doesn't know yet from the mail.
func fill(ctx context.Context, t *sql.Tx, appID int64, role string, r classify.Result) error {
	_, err := t.ExecContext(ctx, `UPDATE applications SET
		role = CASE WHEN role = '' THEN ? ELSE role END,
		role_key = CASE WHEN role = '' THEN ? ELSE role_key END,
		role_type = CASE WHEN role = '' THEN ? ELSE role_type END,
		job_id = CASE WHEN job_id = '' THEN ? ELSE job_id END,
		source = CASE WHEN source = '' OR (source = 'Company site' AND ? NOT IN ('', 'Company site')) THEN ? ELSE source END
		WHERE id = ?`, clip(role, 120), RoleKey(role), classify.RoleType(role), clip(r.JobID, 40), r.Source, clip(r.Source, 40), appID)
	return err
}

// Recompute an application from all its mails and your own changes, so the order mails arrive in never
// matters: a backfill reads newest first.
func recompute(ctx context.Context, t *sql.Tx, appID int64, now string) error {
	type step struct {
		at     string
		status string
		mail   bool
	}
	var steps []step
	rows, err := t.QueryContext(ctx, `SELECT received_at, status, 1 FROM messages WHERE application_id = ? AND job = 1
		UNION ALL SELECT at, status, 0 FROM events WHERE application_id = ? AND status <> ''`, appID, appID)
	if err != nil {
		return err
	}
	for rows.Next() {
		var st step
		var m int
		if err := rows.Scan(&st.at, &st.status, &m); err != nil {
			rows.Close()
			return err
		}
		st.mail = m == 1
		steps = append(steps, st)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	sort.SliceStable(steps, func(i, j int) bool { return steps[i].at < steps[j].at })

	stage, status := "applied", "applied"
	firstMail, lastMail, firstReply := "", "", ""
	for _, st := range steps {
		if st.mail {
			if firstMail == "" {
				firstMail = st.at
			}
			lastMail = st.at
			if replied(st.status) && firstReply == "" {
				firstReply = st.at
			}
		}
		switch st.status {
		case "rejected", "withdrawn", "offer":
			status = st.status
		case "applied", "assessment", "interview":
			// your own mark is the truth, even a step back; from mails, a later step forward re-opens a closed
			// one, and an old "thanks for applying" never moves it back
			if !st.mail || rank(st.status) > rank(status) || status == "rejected" || status == "withdrawn" {
				status = st.status
			}
		}
		switch {
		case !st.mail && st.status != "rejected" && st.status != "withdrawn" && rank(st.status) > 0:
			stage = st.status // you corrected how far it got
		case st.status != "rejected" && st.status != "withdrawn" && st.status != "update" && rank(st.status) > rank(stage):
			stage = st.status
		}
	}
	if rank(status) > 0 && rank(status) <= 4 && rank(status) > rank(stage) {
		stage = status
	}
	var applied any
	if firstMail != "" {
		t0, _ := time.Parse(time.RFC3339, firstMail)
		applied = day(t0)
	}
	_, err = t.ExecContext(ctx, `UPDATE applications SET stage = ?, status = ?,
		applied_on = CASE WHEN ? IS NOT NULL AND ? < applied_on THEN ? ELSE applied_on END,
		last_mail_at = ?, heard_back = ?, first_reply_at = ?, updated_at = ? WHERE id = ?`,
		stage, status, applied, applied, applied, nullable(lastMail), firstReply != "", nullable(firstReply), now, appID)
	return err
}

func rank(s string) int { return classify.Status(s).Rank() }

// replied: the company answered, with a test, an interview, an offer or a no. "We got your application" and
// "we're still reviewing" are not an answer.
func replied(status string) bool {
	switch status {
	case "assessment", "interview", "offer", "rejected":
		return true
	}
	return false
}

func nullable(s string) any {
	if s == "" {
		return nil
	}
	return s
}

// ---- questions

func ask(ctx context.Context, t *sql.Tx, kind, messageID string, appID int64, choices any, now string) error {
	var open int
	t.QueryRowContext(ctx, `SELECT COUNT(*) FROM questions WHERE kind = ? AND answered_at IS NULL
		AND COALESCE(message_id, '') = ? AND COALESCE(application_id, 0) = ?`, kind, messageID, appID).Scan(&open)
	if open > 0 {
		return nil
	}
	// which company, which application, which role: once you answered or skipped that about a mail, reading the
	// mails again doesn't ask it again
	if messageID != "" && (kind == "company" || kind == "which" || kind == "role") {
		var had int
		t.QueryRowContext(ctx, `SELECT COUNT(*) FROM questions WHERE kind = ? AND message_id = ? AND answered_at IS NOT NULL`,
			kind, messageID).Scan(&had)
		if had > 0 {
			return nil
		}
	}
	if choices == nil {
		choices = []string{}
	}
	js, _ := json.Marshal(choices)
	_, err := t.ExecContext(ctx, `INSERT INTO questions(message_id, application_id, kind, choices, created_at) VALUES (?, ?, ?, ?, ?)`,
		nullable(messageID), nullableID(appID), kind, string(js), now)
	return err
}

func nullableID(id int64) any {
	if id == 0 {
		return nil
	}
	return id
}

// Names to offer when the mail doesn't say which company: what the sender and link hint at, then your latest.
func companySuggestions(ctx context.Context, t *sql.Tx, r classify.Result) []string {
	seen := map[string]bool{}
	var out []string
	add := func(n string) {
		n = strings.TrimSpace(n)
		if k := classify.NameKey(n); k != "" && !seen[k] && len(out) < 6 {
			seen[k] = true
			out = append(out, n)
		}
	}
	if r.SenderName != "" && !strings.Contains(strings.ToLower(r.SenderName), "reply") && !classify.FreeMail(r.SenderDomain) {
		add(r.SenderName)
	}
	rows, err := t.QueryContext(ctx, `SELECT c.name FROM companies c JOIN applications a ON a.company_id = c.id
		GROUP BY c.id ORDER BY MAX(COALESCE(a.last_mail_at, a.applied_on)) DESC LIMIT 5`)
	if err == nil {
		for rows.Next() {
			var n string
			if rows.Scan(&n) == nil {
				add(n)
			}
		}
		rows.Close()
	}
	return out
}

func recentRoles(ctx context.Context, t *sql.Tx) []string {
	var out []string
	rows, err := t.QueryContext(ctx, `SELECT role FROM applications WHERE role <> '' GROUP BY role_key ORDER BY MAX(applied_on) DESC LIMIT 6`)
	if err != nil {
		return out
	}
	defer rows.Close()
	for rows.Next() {
		var r string
		if rows.Scan(&r) == nil {
			out = append(out, r)
		}
	}
	return out
}

// ---- roles

var roleStop = map[string]bool{"the": true, "a": true, "an": true, "of": true, "and": true, "for": true, "-": true, "&": true}

var roleSyn = map[string]string{"sr": "senior", "jr": "junior", "engg": "engineer", "dev": "developer", "eng": "engineer", "mgr": "manager"}

// The words of a role, in order, lower case: "Sr. Software Engineer, Backend" → "senior software engineer backend".
func RoleKey(role string) string {
	var words []string
	for _, w := range strings.FieldsFunc(strings.ToLower(role), func(r rune) bool {
		return !(r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r == '+' || r == '#')
	}) {
		if s, ok := roleSyn[w]; ok {
			w = s
		}
		if !roleStop[w] {
			words = append(words, w)
		}
	}
	return strings.Join(words, " ")
}

// How alike two roles are, 0 to 1: the share of words they have in common. "Backend Software Engineer" and
// "Software Engineer, Backend" are the same role; "SDE I" and "SDE II" are not.
func RoleSimilarity(a, b string) float64 {
	wa, wb := strings.Fields(RoleKey(a)), strings.Fields(RoleKey(b))
	if len(wa) == 0 || len(wb) == 0 {
		return 0
	}
	set := map[string]int{}
	for _, w := range wa {
		set[w] |= 1
	}
	for _, w := range wb {
		set[w] |= 2
	}
	both := 0
	for _, v := range set {
		if v == 3 {
			both++
		}
	}
	return float64(both) / float64(len(set))
}

func likeEscape(s string) string {
	return strings.NewReplacer(`\`, `\\`, "%", `\%`, "_", `\_`).Replace(s)
}

// Known returns which of these Gmail message ids are stored already (job mail or not).
func (s *Store) Known(ctx context.Context, ids []string) ([]string, error) {
	out := []string{}
	for len(ids) > 0 {
		n := min(len(ids), 500)
		args := make([]any, n)
		for i, id := range ids[:n] {
			args[i] = id
		}
		rows, err := s.db.QueryContext(ctx, "SELECT id FROM messages WHERE id IN (?"+strings.Repeat(",?", n-1)+")", args...)
		if err != nil {
			return nil, err
		}
		for rows.Next() {
			var id string
			if err := rows.Scan(&id); err != nil {
				rows.Close()
				return nil, err
			}
			out = append(out, id)
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return nil, err
		}
		ids = ids[n:]
	}
	return out, nil
}
