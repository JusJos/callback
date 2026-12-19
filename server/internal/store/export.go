package store

import (
	"context"
	"encoding/csv"
	"fmt"
	"html"
	"io"
	"strings"
	"time"
)

// Every application as CSV, for a spreadsheet.
func (s *Store) ExportCSV(ctx context.Context, w io.Writer, f Filter) error {
	apps, err := s.Applications(ctx, f)
	if err != nil {
		return err
	}
	cw := csv.NewWriter(w)
	cw.Write([]string{"Company", "Role", "Role type", "Status", "Furthest stage", "Applied on", "Last mail", "Days waiting",
		"Source", "Job ID", "Company type", "Salary", "Location", "Work mode", "Referral", "Recruiter", "Job link", "Notes"})
	for _, a := range apps {
		last := ""
		if a.LastMailAt != nil {
			if t, err := time.Parse(time.RFC3339, *a.LastMailAt); err == nil {
				last = day(t)
			}
		}
		status := a.Status
		if a.Ghosted {
			status = "ghosted"
		}
		cw.Write(safeCSV([]string{a.Company, a.Role, a.RoleType, status, a.Stage, a.AppliedOn, last, fmt.Sprint(a.Waiting),
			a.Source, a.JobID, a.CompanyKind, a.Salary, a.Location, a.WorkMode, a.Referral, a.Recruiter, a.JobURL, a.Notes}))
	}
	cw.Flush()
	return cw.Error()
}

// A cell starting with = + - @ runs as a formula in a spreadsheet; mail text is not trusted, so it is quoted.
func safeCSV(cells []string) []string {
	for i, c := range cells {
		if c != "" && strings.ContainsRune("=+-@\t\r", rune(c[0])) {
			cells[i] = "'" + c
		}
	}
	return cells
}

type Summary struct {
	Subject string `json:"subject"`
	HTML    string `json:"html"`
	Text    string `json:"text"`
}

// The weekly mail: last week's numbers, what is coming up, who to follow up with.
func (s *Store) WeeklySummary(ctx context.Context, appURL string) (Summary, error) {
	d, err := s.Dashboard(ctx)
	if err != nil {
		return Summary{}, err
	}
	nudges, err := s.Nudges(ctx)
	if err != nil {
		return Summary{}, err
	}
	// last full week, Monday to Sunday
	start := monday(s.Now()).AddDate(0, 0, -7)
	end := start.AddDate(0, 0, 6)
	last, err := s.Applications(ctx, Filter{From: start.Format("2006-01-02"), To: end.Format("2006-01-02")})
	if err != nil {
		return Summary{}, err
	}
	set, _ := s.Settings(ctx)
	met := "below"
	if len(last) >= set.WeeklyGoal {
		met = "met"
	}
	subject := fmt.Sprintf("Callback: %d applied last week, %d interview%s coming up", len(last), len(d.Upcoming), plural(len(d.Upcoming)))

	var b, t strings.Builder
	p := func(format string, a ...any) { fmt.Fprintf(&b, format, a...) }
	e := html.EscapeString
	p(`<div style="font-family:Helvetica,Arial,sans-serif;color:#13201f;max-width:560px;margin:auto;background:#fbf8f5;padding:24px;border-radius:16px">`)
	p(`<p style="font:12px monospace;letter-spacing:.08em;text-transform:uppercase;color:#6b6f6c;margin:0">Week of %s</p>`, e(start.Format("2 Jan")))
	p(`<h1 style="font-size:40px;margin:8px 0 4px">%d <span style="color:#6b6f6c;font-size:20px">/ %d applied</span></h1>`, len(last), set.WeeklyGoal)
	p(`<p style="margin:0 0 16px">Goal %s. Streak: %d week%s.</p>`, met, d.Week.Streak, plural(d.Week.Streak))
	p(`<table style="width:100%%;border-collapse:collapse;margin-bottom:16px"><tr>`)
	for _, kv := range [][2]string{{"Open", fmt.Sprint(d.Open)}, {"Interviews", fmt.Sprint(d.Interviews)}, {"Offers", fmt.Sprint(d.Offers)}, {"Replies", fmt.Sprintf("%.0f%%", d.ResponseRate*100)}} {
		p(`<td style="background:#fff;border-radius:12px;padding:10px;text-align:center"><b style="font-size:20px">%s</b><br><span style="font-size:12px;color:#6b6f6c">%s</span></td>`, e(kv[1]), e(kv[0]))
	}
	p(`</tr></table>`)
	fmt.Fprintf(&t, "Week of %s: %d applied (goal %d, %s). Streak %d. Open %d, interviews %d, offers %d.\n\n",
		start.Format("2 Jan"), len(last), set.WeeklyGoal, met, d.Week.Streak, d.Open, d.Interviews, d.Offers)
	if len(d.Upcoming) > 0 {
		p(`<h3 style="margin:16px 0 8px">Coming up</h3>`)
		t.WriteString("Coming up:\n")
		for _, a := range d.Upcoming {
			when := ""
			if at, err := time.Parse(time.RFC3339, *a.NextInterview); err == nil {
				when = at.In(Zone).Format("Mon 2 Jan, 3:04 PM")
			}
			p(`<p style="margin:4px 0">%s · <b>%s</b> %s</p>`, e(when), e(a.Company), e(a.Role))
			fmt.Fprintf(&t, "- %s: %s %s\n", when, a.Company, a.Role)
		}
	}
	if len(nudges) > 0 {
		p(`<h3 style="margin:16px 0 8px">Follow up</h3>`)
		t.WriteString("\nFollow up:\n")
		for i, a := range nudges {
			if i == 8 {
				p(`<p style="margin:4px 0;color:#6b6f6c">and %d more</p>`, len(nudges)-8)
				break
			}
			p(`<p style="margin:4px 0">No reply from <b>%s</b> in %d days%s</p>`, e(a.Company), a.Waiting, e(roleSuffix(a.Role)))
			fmt.Fprintf(&t, "- No reply from %s in %d days%s\n", a.Company, a.Waiting, roleSuffix(a.Role))
		}
	}
	if d.Questions > 0 {
		p(`<p style="margin:16px 0 0">%d mail%s need%s you to say which company or role.</p>`, d.Questions, plural(d.Questions), map[bool]string{true: "", false: "s"}[d.Questions != 1])
		fmt.Fprintf(&t, "\n%d mails need you.\n", d.Questions)
	}
	if appURL != "" {
		p(`<p style="margin:20px 0 0"><a href="%s" style="background:#13201f;color:#fbf8f5;padding:10px 16px;border-radius:999px;text-decoration:none">Open Callback</a></p>`, e(appURL))
		fmt.Fprintf(&t, "\n%s\n", appURL)
	}
	p(`</div>`)
	return Summary{Subject: subject, HTML: b.String(), Text: t.String()}, nil
}

func plural(n int) string {
	if n == 1 {
		return ""
	}
	return "s"
}

func roleSuffix(role string) string {
	if role == "" {
		return ""
	}
	return " (" + role + ")"
}
