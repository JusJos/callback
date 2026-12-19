package store

import (
	"context"
	"regexp"
	"strings"

	"github.com/JusJos/callback/internal/classify"
)

// A signature line that names the company: "Nimbus Labs Recruiting", "Talent Team, Orbitly".
var (
	reSignedBy  = regexp.MustCompile(`(?m)^\s*([A-Z][\w&.' -]{1,40}?)\s+(?:Recruiting|Recruitment|Talent(?: Acquisition)?(?: Team)?|Careers|Hiring Team|HR(?: Team)?|People(?: Team)?)\s*$`)
	reTeamAt    = regexp.MustCompile(`(?m)\b(?:Team|Recruiting|Talent Acquisition|Careers)\s*(?:,|at|@|-)\s*([A-Z][\w&.'-]*(?:\s[A-Z][\w&.'-]*){0,3})\s*$`)
	reThanksFor = regexp.MustCompile(`(?:interest in|applying (?:to|at|with)|career at|position at|role at|opportunity at|join)\s+([A-Z][\w&.'-]*(?:\s[A-Z][\w&.'-]*){0,3})`)
)

// What to offer as answers to tap, best first: what the mail itself says, then what you answered before.
func (s *Store) suggest(ctx context.Context, q Question) []string {
	out := []string{}
	seen := map[string]bool{}
	add := func(v string, key func(string) string) {
		v = strings.TrimSpace(v)
		k := key(v)
		if v == "" || k == "" || seen[k] || len(out) >= 8 {
			return
		}
		seen[k] = true
		out = append(out, v)
	}
	subject, body := "", ""
	if q.Mail != nil {
		subject, body = q.Mail.Subject, q.Mail.body
	}
	switch q.Kind {
	case "role":
		for _, r := range classify.RoleCandidates(subject, body) {
			add(r, RoleKey)
		}
		// the company's other roles, then your latest
		if q.ApplicationID != 0 {
			for _, r := range s.strings(ctx, `SELECT a.role FROM applications a WHERE a.role <> '' AND a.id <> ? AND a.company_id =
				(SELECT company_id FROM applications WHERE id = ?) GROUP BY a.role_key ORDER BY MAX(a.applied_on) DESC LIMIT 4`, q.ApplicationID, q.ApplicationID) {
				add(r, RoleKey)
			}
		}
		for _, r := range s.strings(ctx, `SELECT role FROM applications WHERE role <> '' GROUP BY role_key ORDER BY MAX(applied_on) DESC LIMIT 6`) {
			add(r, RoleKey)
		}
	case "company":
		if q.Mail != nil {
			r := classify.Classify(classify.Mail{From: q.Mail.Sender, Subject: subject, Body: body})
			add(r.Company, classify.NameKey)
			head := body
			if len(head) > 6000 {
				head = head[:6000]
			}
			for _, re := range []*regexp.Regexp{reThanksFor, reSignedBy, reTeamAt} {
				for _, m := range re.FindAllStringSubmatch(subject+"\n"+head, 4) {
					if c := strings.TrimRight(m[1], " .,"); !generic[strings.ToLower(c)] {
						add(c, classify.NameKey)
					}
				}
			}
			if r.SenderName != "" && !r.SharedSender && !strings.Contains(strings.ToLower(r.SenderName), "reply") {
				add(strings.TrimSpace(strings.NewReplacer(" Careers", "", " Recruiting", "", " Talent", "", " Hiring", "", " HR", "").Replace(r.SenderName)), classify.NameKey)
			}
		}
		for _, c := range s.strings(ctx, `SELECT c.name FROM companies c JOIN applications a ON a.company_id = c.id
			GROUP BY c.id ORDER BY MAX(COALESCE(a.last_mail_at, a.applied_on)) DESC LIMIT 5`) {
			add(c, classify.NameKey)
		}
	}
	return out
}

var generic = map[string]bool{"the": true, "our": true, "us": true, "the team": true, "team": true, "you": true, "your": true,
	"this": true, "a": true, "an": true, "linkedin": true, "naukri": true, "indeed": true, "glassdoor": true}

func (s *Store) strings(ctx context.Context, q string, args ...any) []string {
	rows, err := s.db.QueryContext(ctx, q, args...)
	if err != nil {
		return nil
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var v string
		if rows.Scan(&v) == nil {
			out = append(out, v)
		}
	}
	return out
}

// Everything you could type, for the type-ahead: your roles and companies, most used first.
type Suggestions struct {
	Roles     []string `json:"roles"`
	Companies []string `json:"companies"`
}

func (s *Store) Suggestions(ctx context.Context) Suggestions {
	out := Suggestions{
		Roles: s.strings(ctx, `SELECT role FROM applications WHERE role <> '' GROUP BY role_key ORDER BY COUNT(*) DESC, MAX(applied_on) DESC LIMIT 200`),
		Companies: s.strings(ctx, `SELECT c.name FROM companies c LEFT JOIN applications a ON a.company_id = c.id
			GROUP BY c.id ORDER BY COUNT(a.id) DESC, c.name LIMIT 300`),
	}
	if out.Roles == nil {
		out.Roles = []string{}
	}
	if out.Companies == nil {
		out.Companies = []string{}
	}
	return out
}
