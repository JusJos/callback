// Package demo fills an empty Callback with made-up job mail: invented companies on .example domains, invented
// people, half a year of applications. It goes through the same classifier and store as real mail, so the demo
// shows what Callback really does.
package demo

import (
	"context"
	"errors"
	"fmt"
	"math/rand/v2"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/JusJos/callback/internal/classify"
	"github.com/JusJos/callback/internal/store"
)

type company struct {
	name, slug, kind, size, industry string
}

var companies = []company{
	{"Nimbus Labs", "nimbuslabs", "Product,Startup", "51–200", "Cloud software"},
	{"Orbitly", "orbitly", "Product,Startup", "201–1k", "Software"},
	{"Peregrine Pay", "peregrinepay", "Fintech", "1k–10k", "Payments"},
	{"Tessellate", "tessellate", "Product", "201–1k", "Developer tools"},
	{"Zephyr Health", "zephyrhealth", "Health,Product", "1k–10k", "Health technology"},
	{"Quantico Systems", "quanticosystems", "IT services,Large", "10k+", "IT services"},
	{"Kestrel Analytics", "kestrelanalytics", "Product,Startup", "51–200", "Data analytics"},
	{"Lumen Grid", "lumengrid", "Product,Startup", "1–50", "Energy software"},
	{"Halcyon AI", "halcyonai", "Product,Startup", "51–200", "Artificial intelligence"},
	{"Brightwater Cloud", "brightwatercloud", "Product,Large", "10k+", "Cloud computing"},
	{"Copperline", "copperline", "Fintech,Startup", "51–200", "Lending"},
	{"Driftwood Games", "driftwoodgames", "Product", "201–1k", "Video games"},
	{"Fernway Logistics", "fernway", "Product", "1k–10k", "Logistics"},
	{"Granite Ledger", "graniteledger", "Fintech", "201–1k", "Accounting software"},
	{"Ironbark Security", "ironbark", "Product,Startup", "51–200", "Cybersecurity"},
	{"Juniper Robotics", "juniperrobotics", "Hardware,Startup", "51–200", "Robotics"},
	{"Kitebird", "kitebird", "Product,Startup", "1–50", "Travel software"},
	{"Larkspur Data", "larkspurdata", "Product", "201–1k", "Data platforms"},
	{"Oakridge Consulting", "oakridgeconsulting", "IT services,Large", "10k+", "Consulting"},
	{"Pinecrest Bank", "pinecrestbank", "Bank,Large", "10k+", "Banking"},
	{"Quill Labs", "quilllabs", "Product,Startup", "1–50", "Productivity software"},
	{"Saltmarsh Media", "saltmarsh", "Product", "201–1k", "Media"},
	{"Tidewell Insurance", "tidewell", "Fintech,Large", "1k–10k", "Insurance"},
	{"Umbra Mobility", "umbramobility", "Auto / Aero", "1k–10k", "Electric vehicles"},
	{"Vantage Retail", "vantageretail", "Product,Large", "10k+", "E-commerce"},
	{"Willowmere Learning", "willowmere", "Education,Startup", "51–200", "Education technology"},
	{"Yarrow Bio", "yarrowbio", "Health,Startup", "51–200", "Biotechnology"},
	{"Zenith Aero", "zenithaero", "Auto / Aero,Large", "10k+", "Aerospace"},
	{"Arcadia Systems", "arcadiasystems", "IT services", "1k–10k", "IT services"},
	{"Bluefin Payments", "bluefinpay", "Fintech,Startup", "201–1k", "Payments"},
	{"Cinderpath", "cinderpath", "Product,Startup", "1–50", "Developer tools"},
	{"Dovetail Commerce", "dovetail", "Product", "201–1k", "E-commerce"},
}

var roles = []string{
	"Backend Engineer", "Software Engineer", "SDE II", "Forward Deployed Engineer", "Solutions Engineer",
	"Software Engineer, Backend", "Platform Engineer", "Data Engineer", "Full Stack Developer", "Software Development Engineer",
	"Backend Developer", "Associate Software Engineer", "Software Engineer II", "Senior Software Engineer",
}

var recruiters = []string{"Priya Raman", "Arjun Mehta", "Neha Kulkarni", "Rahul Verma", "Ananya Iyer", "Vikram Shah", "Meera Nair", "Karan Gupta"}

func domain(c company) string { return c.slug + ".example" }

// The steps one application goes through: each is a mail some days after applying.
type step struct {
	after int    // days after applying
	kind  string // assess, interview, reject, offer
	slot  int    // interview: days from now (may be ahead), hour
	hour  int
}

type plan struct {
	c     company
	role  string
	via   string // greenhouse, lever, linkedin, direct
	on    time.Time
	steps []step
}

// Seed fills an empty store. It refuses one that already has applications, so it can never mix with real mail.
func Seed(ctx context.Context, st *store.Store, logoDir string, now time.Time) error {
	if apps, err := st.Applications(ctx, store.Filter{}); err != nil {
		return err
	} else if len(apps) > 0 {
		return errors.New("demo: this Callback already has applications; use an empty data folder")
	}
	for _, m := range Mails(now) {
		if _, err := st.Ingest(ctx, m); err != nil {
			return err
		}
	}
	local := now.In(store.Zone)
	today := time.Date(local.Year(), local.Month(), local.Day(), 0, 0, 0, 0, store.Zone)

	// a couple added by hand, as you would after a referral
	for _, m := range []struct{ co, role, ref, notes string }{
		{"Cinderpath", "Founding Engineer", "Aditi (ex-colleague)", "Chat with the CTO went well. Send the take-home by Friday."},
		{"Quill Labs", "Backend Engineer", "Sameer", "Referral submitted through their internal portal."},
	} {
		on := today.AddDate(0, 0, -3).Format("2006-01-02")
		src, mode := "Referral", "Remote"
		if _, err := st.AddApplication(ctx, store.AppInput{Company: &m.co, Role: &m.role, Referral: &m.ref, Notes: &m.notes, Source: &src, AppliedOn: &on, WorkMode: &mode}); err != nil {
			return err
		}
	}

	// what Callback would have looked up: types, sizes, and a logo each
	cos, err := st.Companies(ctx, "")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(logoDir, 0o755); err != nil {
		return err
	}
	for _, co := range cos {
		for i, c := range companies {
			if classify.NameKey(c.name) != classify.NameKey(co.Name) {
				continue
			}
			name := fmt.Sprintf("%d.svg", co.ID)
			if err := os.WriteFile(filepath.Join(logoDir, name), []byte(logo(i)), 0o644); err != nil {
				return err
			}
			if err := st.SaveEnrichment(ctx, co.ID, domain(c), "/logos/"+name, c.size, c.industry, c.kind, ""); err != nil {
				return err
			}
		}
	}
	return nil
}

// Mails is half a year of made-up job mail up to now, oldest first within each application.
func Mails(now time.Time) []classify.Mail {
	r := rand.New(rand.NewPCG(7, 11))
	local := now.In(store.Zone)
	today := time.Date(local.Year(), local.Month(), local.Day(), 0, 0, 0, 0, store.Zone)
	monday := today.AddDate(0, 0, -((int(today.Weekday()) + 6) % 7))

	// how many a week, oldest first: a slow start, a busy spell, a dip, and this week partly done
	perWeek := []int{3, 4, 2, 5, 6, 4, 7, 8, 6, 9, 10, 11, 7, 5, 8, 10, 12, 10, 11, 9, 10, 12, 10, 11, 10, 0}
	var plans []plan
	for w, n := range perWeek {
		start := monday.AddDate(0, 0, -7*(len(perWeek)-1-w))
		if w == len(perWeek)-1 {
			n = min(7, int(today.Sub(monday).Hours()/24)*2+3) // this week: some done, the goal not met yet
		}
		for i := 0; i < n; i++ {
			on := start.AddDate(0, 0, r.IntN(7)).Add(time.Duration(9+r.IntN(11)) * time.Hour)
			if on.After(now.Add(-time.Hour)) {
				on = now.Add(-time.Duration(1+r.IntN(20)) * time.Hour)
			}
			p := plan{c: companies[r.IntN(len(companies))], role: roles[r.IntN(len(roles))], on: on}
			p.via = []string{"greenhouse", "lever", "linkedin", "linkedin", "direct", "direct"}[r.IntN(6)]
			age := int(now.Sub(on).Hours() / 24)
			switch x := r.IntN(100); {
			case x < 30 && age > 6: // a rejection
				p.steps = []step{{after: 4 + r.IntN(min(age-3, 30)), kind: "reject"}}
			case x < 40 && age > 8: // an assessment, then a rejection
				a := 2 + r.IntN(4)
				p.steps = []step{{after: a, kind: "assess"}, {after: min(age, a+4+r.IntN(8)), kind: "reject"}}
			case x < 46 && age > 4: // an assessment, still waiting
				p.steps = []step{{after: 2 + r.IntN(min(age-1, 6)), kind: "assess"}}
			case x < 54 && age > 10: // an interview long done, then a rejection
				iv := 5 + r.IntN(5)
				p.steps = []step{{after: iv, kind: "interview", slot: -(age - iv - 3), hour: 11 + r.IntN(6)}, {after: min(age, iv+8+r.IntN(6)), kind: "reject"}}
			}
			plans = append(plans, p)
		}
	}
	// the stories the demo is about: interviews coming up, an offer, a mail that needs you
	pick := func(name string) company {
		for _, c := range companies {
			if c.name == name {
				return c
			}
		}
		panic(name)
	}
	plans = append(plans,
		plan{c: pick("Halcyon AI"), role: "Forward Deployed Engineer", via: "greenhouse", on: now.AddDate(0, 0, -16),
			steps: []step{{after: 3, kind: "assess"}, {after: 11, kind: "interview", slot: 2, hour: 15}}},
		plan{c: pick("Zephyr Health"), role: "Software Engineer, Backend", via: "direct", on: now.AddDate(0, 0, -12),
			steps: []step{{after: 9, kind: "interview", slot: 5, hour: 11}}},
		plan{c: pick("Larkspur Data"), role: "Data Engineer", via: "linkedin", on: now.AddDate(0, 0, -20),
			steps: []step{{after: 6, kind: "interview", slot: -6, hour: 16}, {after: 17, kind: "interview", slot: 8, hour: 14}}},
		plan{c: pick("Orbitly"), role: "SDE II", via: "linkedin", on: now.AddDate(0, 0, -41),
			steps: []step{{after: 5, kind: "assess"}, {after: 12, kind: "interview", slot: -20, hour: 12}, {after: 33, kind: "offer"}}},
	)

	var out []classify.Mail
	mail := func(from, subject, body string, at time.Time, thread string) {
		out = append(out, classify.Mail{ID: fmt.Sprintf("demo-%04d", len(out)+1), ThreadID: thread, From: from, Subject: subject, Body: body, Date: at})
	}
	for i, p := range plans {
		thread := fmt.Sprintf("demo-t%04d", i)
		mail(ackFrom(p), ackSubject(p), ackBody(p, r), p.on, thread)
		for _, s := range p.steps {
			at := p.on.AddDate(0, 0, s.after).Add(time.Duration(r.IntN(6)) * time.Hour)
			if at.After(now) {
				at = now.Add(-2 * time.Hour)
			}
			from, subject, body := next(p, s, today, r)
			t := thread
			if r.IntN(2) == 0 {
				t += "b"
			}
			mail(from, subject, body, at, t)
		}
	}

	// mails Callback can't place on its own: a recruiter on a personal address, an interview with no time yet
	mail("Ravi K <ravi.k.hires@gmail.com>", "Following up on your application",
		"Hi,\n\nI'm following up on your application for the Backend Engineer opening. Could you share a good time for a quick call this week?\n\nThanks,\nRavi",
		now.Add(-26*time.Hour), "demo-q1")
	c := pick("Kestrel Analytics")
	mail("Kestrel Analytics Careers <careers@"+domain(c)+">", "Application received",
		"Thank you for applying to Kestrel Analytics. We have received your application for Backend Developer.", now.AddDate(0, 0, -9), "demo-q2")
	mail("Meera Nair <meera.nair@"+domain(c)+">", "Interview - Kestrel Analytics",
		"Hi,\n\nThanks for applying for the Backend Developer role. We'd like to invite you to an interview on "+
			today.AddDate(0, 0, 6).Format("Monday, 2 January 2006")+". I'll confirm the time shortly.\n\nRegards,\nMeera Nair\nKestrel Analytics",
		now.Add(-5*time.Hour), "demo-q2")
	return out
}

func ackFrom(p plan) string {
	switch p.via {
	case "greenhouse":
		return p.c.name + " <no-reply@us.greenhouse-mail.io>"
	case "lever":
		return p.c.name + " <no-reply@hire.lever.co>"
	case "linkedin":
		return "LinkedIn <jobs-noreply@linkedin.com>"
	}
	return p.c.name + " Careers <careers@" + domain(p.c) + ">"
}

func ackSubject(p plan) string {
	switch p.via {
	case "greenhouse":
		return "Thank you for applying to " + p.c.name
	case "lever":
		return "Your application to " + p.c.name
	case "linkedin":
		return "Your application was sent to " + p.c.name
	}
	return "Application received"
}

var cities = []string{"Bengaluru, Karnataka, India (Hybrid)", "Pune, Maharashtra, India (On-site)", "India (Remote)", "Hyderabad, Telangana, India (Hybrid)"}

func ackBody(p plan, r *rand.Rand) string {
	switch p.via {
	case "greenhouse":
		return fmt.Sprintf("Hi,\n\nThank you for your interest in %s! We've received your application for the %s position and our team will review it.\n\nView your application: https://job-boards.greenhouse.io/%s/jobs/40%05d\n\nBest,\n%s Recruiting",
			p.c.name, p.role, p.c.slug, r.IntN(99999), p.c.name)
	case "lever":
		return fmt.Sprintf("Hi,\n\nThanks for applying for the %s role at %s. We've received your application and will be in touch.\n\nhttps://jobs.lever.co/%s/%x",
			p.role, p.c.name, p.c.slug, r.Uint32())
	case "linkedin":
		return fmt.Sprintf("Your application was sent to %s\n\n%s\n%s · %s\n\nApplied on %s\n\nNow, take these next steps for more success with your job search.",
			p.c.name, p.role, p.c.name, cities[r.IntN(len(cities))], p.on.Format("January 2, 2006"))
	}
	return fmt.Sprintf("Thank you for applying to %s. We have received your application for %s and will review it shortly.", p.c.name, p.role)
}

func next(p plan, s step, today time.Time, r *rand.Rand) (from, subject, body string) {
	c := p.c
	switch s.kind {
	case "assess":
		return c.name + " Hiring <hiring@" + domain(c) + ">", "Next step: Online Assessment for " + p.role,
			"Hello,\n\nThank you for applying to " + c.name + ". As the next step, please complete the online assessment within 5 days: https://www.hackerrank.com/test/demo" + c.slug
	case "interview":
		who := recruiters[r.IntN(len(recruiters))]
		addr := strings.ToLower(strings.ReplaceAll(who, " ", ".")) + "@" + domain(c)
		at := today.AddDate(0, 0, s.slot)
		return who + " <" + addr + ">", "Interview invitation - " + c.name,
			fmt.Sprintf("Hi,\n\nThanks for applying for the %s role. We'd like to invite you to a technical interview on %s at %d:00 %s - %d:00 %s IST.\n\nJoin: https://meet.google.com/demo-%s\n\nRegards,\n%s\nTalent Acquisition, %s",
				p.role, at.Format("Monday, 2 January 2006"), h12(s.hour), ampm(s.hour), h12(s.hour+1), ampm(s.hour+1), c.slug, who, c.name)
	case "offer":
		return c.name + " People Team <people@" + domain(c) + ">", "Offer letter - " + c.name,
			"Dear candidate,\n\nCongratulations! We are pleased to offer you the position of " + p.role + " at " + c.name + ". Please find your offer letter attached."
	}
	if p.via == "lever" {
		return c.name + " <no-reply@hire.lever.co>", "Your application to " + c.name,
			"Hi,\n\nThank you for taking the time to apply for the " + p.role + " role at " + c.name + ". Unfortunately, we have decided not to move forward with your application at this time.\n\nhttps://jobs.lever.co/" + c.slug
	}
	return c.name + " Recruiting <recruiting@" + domain(c) + ">", "Update on your application - " + p.role,
		"Hi,\n\nThank you for your interest in the " + p.role + " role at " + c.name + ". After careful review, we regret to inform you that we will not be moving forward with your application.\n\nBest wishes,\n" + c.name + " Recruiting"
}

func h12(h int) int {
	if h > 12 {
		return h - 12
	}
	return h
}

func ampm(h int) string {
	if h >= 12 {
		return "PM"
	}
	return "AM"
}

// A small made-up mark on a coloured tile.
func logo(i int) string {
	bg := []string{"#2f45e0", "#12924a", "#ff5610", "#13201f", "#7a5af8", "#0e7490", "#d4a106", "#c2410c", "#be185d", "#15803d"}[i%10]
	marks := []string{
		`<circle cx="32" cy="32" r="13" fill="#fff"/>`,
		`<path d="M18 44 32 18 46 44Z" fill="#fff"/>`,
		`<rect x="19" y="19" width="26" height="26" rx="6" fill="none" stroke="#fff" stroke-width="5"/>`,
		`<path d="M20 22h24M20 32h24M20 42h14" stroke="#fff" stroke-width="5" stroke-linecap="round"/>`,
		`<circle cx="32" cy="32" r="12" fill="none" stroke="#fff" stroke-width="5"/><circle cx="32" cy="32" r="3.5" fill="#fff"/>`,
		`<path d="M32 16 48 32 32 48 16 32Z" fill="#fff"/>`,
		`<path d="M20 40 30 24l6 10 8-12" fill="none" stroke="#fff" stroke-width="5" stroke-linecap="round" stroke-linejoin="round"/>`,
		`<path d="M22 20v24M32 26v18M42 32v12" stroke="#fff" stroke-width="5" stroke-linecap="round"/>`,
	}
	return `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 64 64"><rect width="64" height="64" rx="16" fill="` + bg + `"/>` + marks[(i*3)%len(marks)] + `</svg>`
}
