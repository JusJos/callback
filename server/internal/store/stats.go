package store

import (
	"context"
	"database/sql"
	"sort"
	"strings"
	"time"
)

type Week struct {
	Start  string `json:"start"` // Monday, YYYY-MM-DD
	Goal   int    `json:"goal"`
	Done   int    `json:"done"`
	Days   [7]int `json:"days"`   // Monday to Sunday
	Streak int    `json:"streak"` // weeks in a row the goal was met (this week counts once met)
	Best   int    `json:"best"`   // the longest streak
}

type Step struct {
	Label string `json:"label"`
	Count int    `json:"count"`
}

type Dashboard struct {
	Total        int           `json:"total"`
	Open         int           `json:"open"`
	Waiting      int           `json:"waiting"`      // applied, no reply yet
	Interviews   int           `json:"interviews"`   // ever reached an interview
	Interviewing int           `json:"interviewing"` // in interviews now
	Assessing    int           `json:"assessing"`    // a test to take or taken, no interview yet
	Offers       int           `json:"offers"`
	Rejected     int           `json:"rejected"`
	Ghosted      int           `json:"ghosted"`
	ResponseRate float64       `json:"response_rate"`
	Funnel       []Step        `json:"funnel"`
	Week         Week          `json:"week"`
	Upcoming     []Application `json:"upcoming"`
	Recent       []Application `json:"recent"`
	Questions    int           `json:"questions"`
	Nudges       int           `json:"nudges"`
	LastMail     *string       `json:"last_mail"` // the newest mail's date: quiet days are not a broken collector
	Checked      *string       `json:"checked"`   // the last time the Gmail collector called in

	// The black card: numbers that tell you what to do next, not just how much you did.
	Replied     int     `json:"replied"`       // applications the company answered: a test, an interview, an offer or a no
	ReplyEvery  int     `json:"reply_every"`   // one answer for about this many applications; 0 when none yet
	DaysToReply float64 `json:"days_to_reply"` // median days from applying to the first answer; -1 when none yet
	MovedOn     int     `json:"moved_on"`      // answers that took you a step on: a test, an interview or an offer
	Last7       int     `json:"last7"`         // applications in the last 7 days
	Prev7       int     `json:"prev7"`         // and in the 7 days before
	SinceLast   int     `json:"since_last"`    // days since you last applied; -1 when never
	NudgeDays   int     `json:"nudge_days"`
	Works       *Lead   `json:"works"` // where answers come from most
	Cold        *Lead   `json:"cold"`  // where they don't come from at all
}

// Lead: one source or kind of role, against how you do overall.
type Lead struct {
	By      string  `json:"by"` // "source" or "role"
	Name    string  `json:"name"`
	Applied int     `json:"applied"`
	Replied int     `json:"replied"`
	Times   float64 `json:"times"` // its answer rate over the overall one
}

type row struct {
	id                       int64
	company, kind, size      string
	industry, roleType, src  string
	stage, status, appliedOn string
	heardBack                bool
	firstReply, lastMail     sql.NullString
}

func (s *Store) rows(ctx context.Context) ([]row, error) {
	q, err := s.db.QueryContext(ctx, `SELECT a.id, c.name, c.kind, c.size, c.industry, a.role_type, a.source, a.stage, a.status,
		a.applied_on, a.heard_back, a.first_reply_at, a.last_mail_at FROM applications a JOIN companies c ON c.id = a.company_id`)
	if err != nil {
		return nil, err
	}
	defer q.Close()
	var out []row
	for q.Next() {
		var r row
		if err := q.Scan(&r.id, &r.company, &r.kind, &r.size, &r.industry, &r.roleType, &r.src, &r.stage, &r.status,
			&r.appliedOn, &r.heardBack, &r.firstReply, &r.lastMail); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, q.Err()
}

func monday(t time.Time) time.Time {
	t = t.In(Zone)
	d := time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, Zone)
	return d.AddDate(0, 0, -((int(d.Weekday()) + 6) % 7))
}

func (s *Store) Dashboard(ctx context.Context) (Dashboard, error) {
	var d Dashboard
	set, err := s.Settings(ctx)
	if err != nil {
		return d, err
	}
	all, err := s.Applications(ctx, Filter{})
	if err != nil {
		return d, err
	}
	d.Funnel = []Step{{"Applied", 0}, {"Heard back", 0}, {"Assessment", 0}, {"Interview", 0}, {"Offer", 0}}
	heard := 0
	for _, a := range all {
		d.Total++
		d.Funnel[0].Count++
		if a.HeardBack {
			heard++
			d.Funnel[1].Count++
			if a.Stage == "assessment" || a.Stage == "interview" || a.Stage == "offer" {
				d.MovedOn++
			}
		}
		switch a.Stage {
		case "offer":
			d.Funnel[4].Count++
			fallthrough
		case "interview":
			d.Funnel[3].Count++
			fallthrough
		case "assessment":
			d.Funnel[2].Count++
		}
		switch {
		case a.Ghosted:
			d.Ghosted++
		case open(a.Status):
			d.Open++
			if a.Status == "applied" && !a.HeardBack {
				d.Waiting++
			}
		}
		if a.Stage == "interview" || a.Stage == "offer" {
			d.Interviews++
		}
		switch a.Status {
		case "interview":
			d.Interviewing++
		case "assessment":
			d.Assessing++
		case "offer":
			d.Offers++
		case "rejected":
			d.Rejected++
		}
		if a.NextInterview != nil {
			d.Upcoming = append(d.Upcoming, a)
		}
	}
	if d.Total > 0 {
		d.ResponseRate = float64(heard) / float64(d.Total)
	}
	d.Replied = heard
	if heard > 0 {
		d.ReplyEvery = int(float64(d.Total)/float64(heard) + 0.5)
	}
	d.NudgeDays = set.NudgeDays
	s.pace(&d, all)
	if rs, err := s.rows(ctx); err == nil {
		leads(&d, rs)
	}
	sort.Slice(d.Upcoming, func(i, j int) bool { return *d.Upcoming[i].NextInterview < *d.Upcoming[j].NextInterview })
	if len(d.Upcoming) > 5 {
		d.Upcoming = d.Upcoming[:5]
	}
	if d.Upcoming == nil {
		d.Upcoming = []Application{}
	}
	d.Recent = all
	if len(d.Recent) > 6 {
		d.Recent = d.Recent[:6]
	}
	d.Week = s.week(all, set.WeeklyGoal)
	s.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM questions WHERE answered_at IS NULL").Scan(&d.Questions)
	if n, err := s.Nudges(ctx); err == nil {
		d.Nudges = len(n)
	}
	var last sql.NullString
	s.db.QueryRowContext(ctx, "SELECT MAX(received_at) FROM messages").Scan(&last)
	if last.Valid {
		d.LastMail = &last.String
	}
	var checked sql.NullString
	s.db.QueryRowContext(ctx, "SELECT MAX(last_used) FROM keys").Scan(&checked)
	if checked.Valid && checked.String != "" {
		d.Checked = &checked.String
	}
	return d, nil
}

// pace: how many you sent this past week against the week before, and how long since the last one.
func (s *Store) pace(d *Dashboard, all []Application) {
	now := s.Now().In(Zone)
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, Zone)
	d.SinceLast = -1
	for _, a := range all {
		t, err := time.ParseInLocation("2006-01-02", a.AppliedOn, Zone)
		if err != nil {
			continue
		}
		ago := int(today.Sub(t).Hours()/24 + 0.5)
		switch {
		case ago < 0:
			continue
		case ago < 7:
			d.Last7++
		case ago < 14:
			d.Prev7++
		}
		if d.SinceLast < 0 || ago < d.SinceLast {
			d.SinceLast = ago
		}
	}
}

// leads: how long answers take, and which sources or kinds of role answer you most, and which not at all.
func leads(d *Dashboard, rs []row) {
	var days []float64
	for _, r := range rs {
		applied, err := time.ParseInLocation("2006-01-02", r.appliedOn, Zone)
		if t := parseTS(r.firstReply); err == nil && t != nil && r.heardBack {
			if n := t.Sub(applied).Hours() / 24; n >= 0 {
				days = append(days, n)
			}
		}
	}
	d.DaysToReply = median(days)
	if d.Total == 0 || len(rs) == 0 {
		return
	}
	overall := float64(d.Replied) / float64(len(rs))
	for _, by := range []string{"source", "role"} {
		m := map[string]*Lead{}
		var order []string
		for _, r := range rs {
			name := r.src
			if by == "role" {
				name = r.roleType
			}
			if name = strings.TrimSpace(name); name == "" || strings.EqualFold(name, "other") {
				continue
			}
			l := m[name]
			if l == nil {
				l = &Lead{By: by, Name: name}
				m[name] = l
				order = append(order, name)
			}
			l.Applied++
			if r.heardBack {
				l.Replied++
			}
		}
		for _, name := range order {
			l := m[name]
			if l.Applied == len(rs) {
				continue // it's everything: nothing to compare against
			}
			rate := float64(l.Replied) / float64(l.Applied)
			if overall > 0 {
				l.Times = float64(int(rate/overall*10+0.5)) / 10
			}
			// works: at least 3 sent, 2 answers, and half again better than usual
			if l.Applied >= 3 && l.Replied >= 2 && overall > 0 && rate >= overall*1.5 &&
				(d.Works == nil || l.Times > d.Works.Times || (l.Times == d.Works.Times && l.Applied > d.Works.Applied)) {
				c := *l
				d.Works = &c
			}
			// cold: 5 or more sent, not one answer, while others do answer
			if l.Applied >= 5 && l.Replied == 0 && overall > 0 && (d.Cold == nil || l.Applied > d.Cold.Applied) {
				c := *l
				d.Cold = &c
			}
		}
	}
}

func (s *Store) week(all []Application, goal int) Week {
	start := monday(s.Now())
	w := Week{Start: start.Format("2006-01-02"), Goal: goal}
	perWeek := map[string]int{}
	for _, a := range all {
		t, err := time.ParseInLocation("2006-01-02", a.AppliedOn, Zone)
		if err != nil {
			continue
		}
		perWeek[monday(t).Format("2006-01-02")]++
		if i := int(t.Sub(start).Hours() / 24); !t.Before(start) && i < 7 {
			w.Days[i]++
			w.Done++
		}
	}
	// the streak counts back from last week, and this week once its goal is met
	run := 0
	if w.Done >= goal {
		run = 1
	}
	for wk := start.AddDate(0, 0, -7); perWeek[wk.Format("2006-01-02")] >= goal; wk = wk.AddDate(0, 0, -7) {
		run++
	}
	w.Streak = run
	// the best run ever, over the weeks there are applications in
	var weeks []string
	for k := range perWeek {
		weeks = append(weeks, k)
	}
	sort.Strings(weeks)
	if len(weeks) > 0 {
		first, _ := time.ParseInLocation("2006-01-02", weeks[0], Zone)
		cur := 0
		for wk := first; !wk.After(start); wk = wk.AddDate(0, 0, 7) {
			if perWeek[wk.Format("2006-01-02")] >= goal {
				cur++
				if cur > w.Best {
					w.Best = cur
				}
			} else {
				cur = 0
			}
		}
	}
	if w.Streak > w.Best {
		w.Best = w.Streak
	}
	return w
}

// A group in the stats: how many applications, and how far they got.
type Group struct {
	Name       string  `json:"name"`
	Applied    int     `json:"applied"`
	HeardBack  int     `json:"heard_back"`
	Interviews int     `json:"interviews"`
	Offers     int     `json:"offers"`
	Rejected   int     `json:"rejected"`
	Rate       float64 `json:"response_rate"`
}

type WeekCount struct {
	Start   string `json:"start"`
	Applied int    `json:"applied"`
	Replies int    `json:"replies"`
}

type Stats struct {
	ByRoleType   []Group     `json:"by_role_type"`
	ByKind       []Group     `json:"by_company_kind"`
	BySize       []Group     `json:"by_company_size"`
	BySource     []Group     `json:"by_source"`
	ByIndustry   []Group     `json:"by_industry"`
	TopCompanies []Group     `json:"top_companies"`
	Weekly       []WeekCount `json:"weekly"`
	DaysToReply  float64     `json:"days_to_reply"`  // median, -1 when nothing yet
	DaysToReject float64     `json:"days_to_reject"` // median, -1 when nothing yet
	Total        int         `json:"total"`
}

// Stats over the applications made in the last few weeks (0: all of them). The weekly series covers the same span,
// or, for all time, runs from the first application (two years at most).
func (s *Store) Stats(ctx context.Context, weeks int) (Stats, error) {
	var st Stats
	all, err := s.rows(ctx)
	if err != nil {
		return st, err
	}
	if weeks < 0 || weeks > 104 {
		weeks = 0
	}
	if weeks > 0 && weeks < 4 {
		weeks = 4
	}
	this := monday(s.Now())
	start := this.AddDate(0, 0, -7*(weeks-1))
	first := this
	var rs []row
	for _, r := range all {
		applied, err := time.ParseInLocation("2006-01-02", r.appliedOn, Zone)
		if weeks > 0 && (err != nil || applied.Before(start)) {
			continue
		}
		if err == nil && applied.Before(first) {
			first = monday(applied)
		}
		rs = append(rs, r)
	}
	if weeks == 0 {
		weeks = min(104, max(4, int(this.Sub(first).Hours()/24/7+0.5)+1))
		start = this.AddDate(0, 0, -7*(weeks-1))
	}
	st.Total = len(rs)
	group := func(name func(r row) []string) []Group {
		m := map[string]*Group{}
		for _, r := range rs {
			for _, n := range name(r) {
				g := m[n]
				if g == nil {
					g = &Group{Name: n}
					m[n] = g
				}
				g.Applied++
				if r.heardBack {
					g.HeardBack++
				}
				if r.stage == "interview" || r.stage == "offer" {
					g.Interviews++
				}
				if r.status == "offer" {
					g.Offers++
				}
				if r.status == "rejected" {
					g.Rejected++
				}
			}
		}
		out := []Group{}
		for _, g := range m {
			g.Rate = float64(g.HeardBack) / float64(g.Applied)
			out = append(out, *g)
		}
		sort.Slice(out, func(i, j int) bool {
			if out[i].Applied != out[j].Applied {
				return out[i].Applied > out[j].Applied
			}
			return out[i].Name < out[j].Name
		})
		return out
	}
	or := func(s, empty string) []string {
		if strings.TrimSpace(s) == "" {
			return []string{empty}
		}
		return []string{s}
	}
	st.ByRoleType = group(func(r row) []string { return or(r.roleType, "Unknown role") })
	st.BySize = group(func(r row) []string { return or(r.size, "Unknown size") })
	st.BySource = group(func(r row) []string { return or(r.src, "Unknown") })
	st.ByIndustry = group(func(r row) []string { return or(r.industry, "Unknown") })
	st.ByKind = group(func(r row) []string {
		var tags []string
		for _, t := range strings.Split(r.kind, ",") {
			if t = strings.TrimSpace(t); t != "" {
				tags = append(tags, t)
			}
		}
		if len(tags) == 0 {
			return []string{"Untagged"}
		}
		return tags
	})
	st.TopCompanies = group(func(r row) []string { return []string{r.company} })
	if len(st.TopCompanies) > 10 {
		st.TopCompanies = st.TopCompanies[:10]
	}

	idx := map[string]int{}
	for i := 0; i < weeks; i++ {
		k := start.AddDate(0, 0, 7*i).Format("2006-01-02")
		idx[k] = i
		st.Weekly = append(st.Weekly, WeekCount{Start: k})
	}
	var reply, reject []float64
	for _, r := range rs {
		applied, err := time.ParseInLocation("2006-01-02", r.appliedOn, Zone)
		if err != nil {
			continue
		}
		if i, ok := idx[monday(applied).Format("2006-01-02")]; ok {
			st.Weekly[i].Applied++
		}
		if t := parseTS(r.firstReply); t != nil {
			if i, ok := idx[monday(*t).Format("2006-01-02")]; ok {
				st.Weekly[i].Replies++
			}
			if days := t.Sub(applied).Hours() / 24; days >= 0 {
				reply = append(reply, days)
				if r.status == "rejected" {
					if l := parseTS(r.lastMail); l != nil {
						reject = append(reject, l.Sub(applied).Hours()/24)
					}
				}
			}
		}
	}
	st.DaysToReply, st.DaysToReject = median(reply), median(reject)
	return st, nil
}

func median(v []float64) float64 {
	if len(v) == 0 {
		return -1
	}
	sort.Float64s(v)
	m := v[len(v)/2]
	if len(v)%2 == 0 {
		m = (v[len(v)/2-1] + v[len(v)/2]) / 2
	}
	return float64(int(m*10+0.5)) / 10
}
