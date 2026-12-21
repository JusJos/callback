package store

import (
	"bytes"
	"context"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/JusJos/callback/internal/classify"
)

// Made-up companies and people only.
var ctx = context.Background()

func open_(t *testing.T, now time.Time) *Store {
	t.Helper()
	s, err := Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	s.Now = func() time.Time { return now }
	t.Cleanup(func() { s.Close() })
	return s
}

func at(s string) time.Time {
	t, err := time.ParseInLocation("2006-01-02 15:04", s, Zone)
	if err != nil {
		panic(err)
	}
	return t
}

func ingest(t *testing.T, s *Store, m classify.Mail) Outcome {
	t.Helper()
	out, err := s.Ingest(ctx, m)
	if err != nil {
		t.Fatalf("ingest %s: %v", m.ID, err)
	}
	return out
}

var (
	ack = classify.Mail{ID: "m1", ThreadID: "t1", Date: at("2026-11-02 10:00"),
		From: "Nimbus Labs <no-reply@us.greenhouse-mail.io>", Subject: "Thank you for applying to Nimbus Labs",
		Body: "Thank you for your interest in Nimbus Labs! We've received your application for the Backend Engineer position.\n\nhttps://job-boards.greenhouse.io/nimbuslabs/jobs/1"}
	interview = classify.Mail{ID: "m2", ThreadID: "t2", Date: at("2026-11-20 12:00"),
		From: "Priya Raman <priya@nimbuslabs.io>", Subject: "Interview for the Backend Engineer role",
		Body: "Hi Justin, we'd like to invite you to a technical interview for the Backend Engineer role at Nimbus Labs on 3 December 2026 at 4:00 PM IST."}
	reject = classify.Mail{ID: "m3", ThreadID: "t3", Date: at("2026-12-05 09:00"),
		From: "Nimbus Labs <no-reply@us.greenhouse-mail.io>", Subject: "Your application with Nimbus Labs",
		Body: "Thank you for interviewing for the Backend Engineer position. Unfortunately, we have decided to move forward with other candidates.\n\nhttps://job-boards.greenhouse.io/nimbuslabs"}
	anonymous = classify.Mail{ID: "m4", ThreadID: "t4", Date: at("2026-12-06 09:00"),
		From: "no-reply@greenhouse-mail.io", Subject: "Thank you for your application",
		Body: "Hi Justin, thanks for applying! We have received your application and will be in touch."}
)

func TestAckInterviewRejectionAreOneApplication(t *testing.T) {
	s := open_(t, at("2026-11-25 09:00"))
	a := ingest(t, s, ack)
	b := ingest(t, s, interview)
	if !a.Job || !b.Job || a.ApplicationID == 0 || a.ApplicationID != b.ApplicationID {
		t.Fatalf("ack and interview should be one application: %+v %+v", a, b)
	}
	cal, err := s.PendingCalendar(ctx)
	if err != nil || len(cal) != 1 || !strings.Contains(cal[0].Title, "Nimbus Labs") {
		t.Fatalf("one interview for the calendar, got %+v %v", cal, err)
	}
	if err := s.CalendarDone(ctx, cal[0].ID, "evt-1"); err != nil {
		t.Fatal(err)
	}
	if cal, _ := s.PendingCalendar(ctx); len(cal) != 0 {
		t.Fatalf("calendar item should be done")
	}
	c := ingest(t, s, reject)
	if c.ApplicationID != a.ApplicationID {
		t.Fatalf("rejection should join the application, got %+v", c)
	}
	app, _ := s.Application(ctx, a.ApplicationID)
	if app.Status != "rejected" || app.Stage != "interview" || !app.HeardBack || app.AppliedOn != "2026-11-02" || app.Role != "Backend Engineer" {
		t.Fatalf("app = %+v", app)
	}
	if again := ingest(t, s, reject); !again.Seen {
		t.Fatalf("the same mail twice should be seen")
	}
	tl, _ := s.Timeline(ctx, a.ApplicationID)
	if len(tl) != 4 { // three mails and the interview
		t.Fatalf("timeline has %d items: %+v", len(tl), tl)
	}
}

func TestOrderDoesNotMatter(t *testing.T) {
	s := open_(t, at("2026-12-10 09:00"))
	ingest(t, s, reject) // backfills read newest first
	ingest(t, s, ack)
	apps, _ := s.Applications(ctx, Filter{})
	if len(apps) != 1 || apps[0].Status != "rejected" || apps[0].AppliedOn != "2026-11-02" {
		t.Fatalf("apps = %+v", apps)
	}
}

func TestAskWhichCompanyThenLearn(t *testing.T) {
	s := open_(t, at("2026-12-07 09:00"))
	out := ingest(t, s, anonymous)
	if out.Question != "company" || out.ApplicationID != 0 {
		t.Fatalf("should ask for the company: %+v", out)
	}
	qs, _ := s.Questions(ctx)
	if len(qs) != 1 || qs[0].Mail == nil || qs[0].Mail.Subject != anonymous.Subject {
		t.Fatalf("questions = %+v", qs)
	}
	if err := s.Answer(ctx, qs[0].ID, Answer{Company: "Orbitly", Role: "Platform Engineer"}); err != nil {
		t.Fatal(err)
	}
	apps, _ := s.Applications(ctx, Filter{})
	if len(apps) != 1 || apps[0].Company != "Orbitly" || apps[0].Role != "Platform Engineer" || apps[0].RoleType != "DevOps / Infra" {
		t.Fatalf("apps = %+v", apps)
	}
	if qs, _ := s.Questions(ctx); len(qs) != 0 {
		t.Fatalf("no questions left, got %+v", qs)
	}
	// a shared hiring-system sender is never learned as one company
	m := anonymous
	m.ID, m.ThreadID = "m5", "t5"
	if out := ingest(t, s, m); out.Question != "company" {
		t.Fatalf("a shared sender must still ask: %+v", out)
	}
}

func TestLearnsAPrivateSender(t *testing.T) {
	s := open_(t, at("2026-12-07 09:00"))
	// a recruiter writing from personal mail: no company in it
	m := classify.Mail{ID: "p1", ThreadID: "pt1", Date: at("2026-12-01 10:00"), From: "Ravi K <ravi.k.hires@gmail.com>",
		Subject: "Your application", Body: "Hi Justin, thank you for applying for the Backend Developer role. We have received your application."}
	out := ingest(t, s, m)
	if out.Question != "company" {
		t.Fatalf("should ask: %+v", out)
	}
	qs, _ := s.Questions(ctx)
	if err := s.Answer(ctx, qs[0].ID, Answer{Company: "Kestrel Analytics"}); err != nil {
		t.Fatal(err)
	}
	// gmail is free mail: shared, so it must not be learned either
	m2 := m
	m2.ID, m2.ThreadID = "p2", "pt2"
	if out := ingest(t, s, m2); out.Question != "company" {
		t.Fatalf("free mail must not be learned as a company: %+v", out)
	}
}

func TestWhichApplication(t *testing.T) {
	s := open_(t, at("2026-12-07 09:00"))
	for i, role := range []string{"Backend Engineer", "Data Engineer"} {
		ingest(t, s, classify.Mail{ID: "w" + string(rune('a'+i)), ThreadID: "wt" + string(rune('a'+i)), Date: at("2026-11-10 10:00"),
			From: "Tessellate Careers <careers@tessellate.dev>", Subject: "Application received",
			Body: "Thank you for applying for the " + role + " position at Tessellate."})
	}
	out := ingest(t, s, classify.Mail{ID: "wc", ThreadID: "wtc", Date: at("2026-11-20 10:00"),
		From: "Tessellate Careers <careers@tessellate.dev>", Subject: "Update on your application",
		Body: "Unfortunately, we will not be moving forward with your application."})
	if out.Question != "which" {
		t.Fatalf("two open applications: should ask which, got %+v", out)
	}
	apps, _ := s.Applications(ctx, Filter{Sort: "company"})
	qs, _ := s.Questions(ctx)
	var target int64
	for _, a := range apps {
		if a.Role == "Data Engineer" {
			target = a.ID
		}
	}
	if err := s.Answer(ctx, qs[0].ID, Answer{ApplicationID: target}); err != nil {
		t.Fatal(err)
	}
	app, _ := s.Application(ctx, target)
	if app.Status != "rejected" {
		t.Fatalf("Data Engineer should be rejected: %+v", app)
	}
}

// Reading every mail again keeps the role you picked: the application waits for its mails to come back.
func TestPickedRoleSurvivesReread(t *testing.T) {
	s := open_(t, at("2026-12-07 09:00"))
	out := ingest(t, s, classify.Mail{ID: "r1", ThreadID: "tr1", Date: at("2026-11-02 10:00"),
		From: "Nimbus Labs Careers <careers@nimbuslabs.com>", Subject: "Thanks for applying to Nimbus Labs",
		Body: "Hi Justin, thanks for applying to Nimbus Labs! We have received your application and will be in touch."}) // names no role: you picked one
	if _, err := s.db.ExecContext(ctx, "UPDATE applications SET role = 'Platform Engineer', role_key = 'platform engineer', role_by_you = 1"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.db.ExecContext(ctx, "DELETE FROM settings WHERE key = 'rules_version'"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Reread(ctx); err != nil {
		t.Fatal(err)
	}
	app, err := s.Application(ctx, out.ApplicationID)
	if err != nil || app.Role != "Platform Engineer" {
		t.Fatalf("the role you picked was lost: %+v %v", app, err)
	}
	if apps, _ := s.Applications(ctx, Filter{}); len(apps) != 1 {
		t.Fatalf("the mail should come back to it: %d applications", len(apps))
	}
}

// A role picked from the mail's words doesn't keep an application whose only mail is not about a job.
func TestPickedRoleDoesNotKeepANonJob(t *testing.T) {
	s := open_(t, at("2026-12-07 09:00"))
	out := ingest(t, s, ack)
	if _, err := s.db.ExecContext(ctx, "UPDATE applications SET role = 'Backend Engineer', role_by_you = 1"); err != nil {
		t.Fatal(err)
	}
	if err := s.NotJob(ctx, out.ID); err != nil {
		t.Fatal(err)
	}
	if apps, _ := s.Applications(ctx, Filter{}); len(apps) != 0 {
		t.Fatalf("a picked role alone should not keep it: %+v", apps)
	}
	// a note of yours does keep one
	out = ingest(t, s, interview)
	if _, err := s.db.ExecContext(ctx, "UPDATE applications SET notes = 'met them at a meetup'"); err != nil {
		t.Fatal(err)
	}
	if err := s.NotJob(ctx, out.ID); err != nil {
		t.Fatal(err)
	}
	if apps, _ := s.Applications(ctx, Filter{}); len(apps) != 1 {
		t.Fatalf("an application with your note stays: %+v", apps)
	}
}

func TestNotJobRemovesWhatItMade(t *testing.T) {
	s := open_(t, at("2026-12-07 09:00"))
	out := ingest(t, s, ack)
	if err := s.NotJob(ctx, out.ID); err != nil {
		t.Fatal(err)
	}
	if apps, _ := s.Applications(ctx, Filter{}); len(apps) != 0 {
		t.Fatalf("the application made only from that mail should go: %+v", apps)
	}
	if again := ingest(t, s, ack); !again.Seen {
		t.Fatalf("the mail is still known, so it is not filed again")
	}
}

func TestManualAddStatusAndNudge(t *testing.T) {
	s := open_(t, at("2026-12-20 09:00"))
	company, role, applied, notes := "Lumen Grid", "Forward Deployed Engineer", "2026-11-25", "Referred by a friend"
	id, err := s.AddApplication(ctx, AppInput{Company: &company, Role: &role, AppliedOn: &applied, Notes: &notes})
	if err != nil {
		t.Fatal(err)
	}
	app, _ := s.Application(ctx, id)
	if app.RoleType != "FDE" || !app.Manual || app.Status != "applied" || app.Notes != notes {
		t.Fatalf("app = %+v", app)
	}
	if n, _ := s.Nudges(ctx); len(n) != 1 || n[0].Waiting < 14 {
		t.Fatalf("25 days without a word should nudge: %+v", n)
	}
	snooze := 7
	if err := s.UpdateApplication(ctx, id, AppInput{SnoozeDays: &snooze}); err != nil {
		t.Fatal(err)
	}
	if n, _ := s.Nudges(ctx); len(n) != 0 {
		t.Fatalf("snoozed")
	}
	st := "withdrawn"
	if err := s.UpdateApplication(ctx, id, AppInput{Status: &st}); err != nil {
		t.Fatal(err)
	}
	app, _ = s.Application(ctx, id)
	if app.Status != "withdrawn" {
		t.Fatalf("status = %s", app.Status)
	}
	bad := "Sometimes"
	if err := s.UpdateApplication(ctx, id, AppInput{WorkMode: &bad}); err == nil {
		t.Fatalf("work mode should be checked")
	}
}

func TestWeekAndStreak(t *testing.T) {
	now := at("2026-12-17 09:00") // a Thursday
	s := open_(t, now)
	if _, err := s.SaveSettings(ctx, Settings{WeeklyGoal: 2, NudgeDays: 14, GhostDays: 30, ScanSince: "2025-01-01"}); err != nil {
		t.Fatal(err)
	}
	add := func(day string) {
		c, r := "Co "+day, "Software Engineer"
		if _, err := s.AddApplication(ctx, AppInput{Company: &c, Role: &r, AppliedOn: &day}); err != nil {
			t.Fatal(err)
		}
	}
	// two weeks ago: 2, last week: 2, this week: 1
	for _, d := range []string{"2026-11-30", "2026-12-02", "2026-12-07", "2026-12-08", "2026-12-15"} {
		add(d)
	}
	d, err := s.Dashboard(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if d.Week.Start != "2026-12-14" || d.Week.Done != 1 || d.Week.Days[1] != 1 || d.Week.Streak != 2 || d.Week.Best != 2 {
		t.Fatalf("week = %+v", d.Week)
	}
	add("2026-12-16")
	d, _ = s.Dashboard(ctx)
	if d.Week.Streak != 3 {
		t.Fatalf("goal met this week: streak 3, got %+v", d.Week)
	}
	st, err := s.Stats(ctx, 12)
	if err != nil || st.Total != 6 || len(st.Weekly) != 12 || st.Weekly[11].Applied != 2 {
		t.Fatalf("stats = %+v %v", st, err)
	}
}

func TestCSVQuotesFormulas(t *testing.T) {
	s := open_(t, at("2026-12-20 09:00"))
	c, notes := "Orbitly", "=HYPERLINK(\"http://example.com\")"
	if _, err := s.AddApplication(ctx, AppInput{Company: &c, Notes: &notes}); err != nil {
		t.Fatal(err)
	}
	var b bytes.Buffer
	if err := s.ExportCSV(ctx, &b, Filter{}); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(b.String(), "'=HYPERLINK") {
		t.Fatalf("formula not quoted: %s", b.String())
	}
}

func TestRenameMerges(t *testing.T) {
	s := open_(t, at("2026-12-20 09:00"))
	a, b := "Orbitly", "Orbitly Inc"
	ida, _ := s.AddApplication(ctx, AppInput{Company: &a})
	idb, _ := s.AddApplication(ctx, AppInput{Company: &b})
	appB, _ := s.Application(ctx, idb)
	appA, _ := s.Application(ctx, ida)
	if appA.CompanyID != appB.CompanyID { // "Orbitly Inc" has the same key as "Orbitly"
		t.Fatalf("Orbitly and Orbitly Inc should be one company")
	}
	c := "Kestrel"
	idc, _ := s.AddApplication(ctx, AppInput{Company: &c})
	appC, _ := s.Application(ctx, idc)
	if err := s.UpdateCompany(ctx, appC.CompanyID, CompanyInput{Name: &a}); err != nil {
		t.Fatal(err)
	}
	cs, _ := s.Companies(ctx, "")
	if len(cs) != 1 || cs[0].Apps != 3 {
		t.Fatalf("renaming onto Orbitly should merge: %+v", cs)
	}
}

func TestSessionsAndKeys(t *testing.T) {
	s := open_(t, at("2026-12-20 09:00"))
	sess, _ := s.NewSession(ctx)
	if !s.ValidSession(ctx, sess) || s.ValidSession(ctx, sess+"x") {
		t.Fatal("session check")
	}
	s.Now = func() time.Time { return at("2026-12-20 09:00").AddDate(0, 0, SessionDays+1) }
	if s.ValidSession(ctx, sess) {
		t.Fatal("expired session accepted")
	}
	_, key, _ := s.NewKey(ctx, "Apps Script")
	if !s.ValidKey(ctx, key) || s.ValidKey(ctx, "cb_nope") || s.ValidKey(ctx, key[3:]) {
		t.Fatal("key check")
	}
}

func TestRoleSimilarity(t *testing.T) {
	if RoleSimilarity("Backend Software Engineer", "Software Engineer, Backend") != 1 {
		t.Error("same words, any order")
	}
	if RoleSimilarity("SDE I", "SDE II") >= 0.75 {
		t.Error("SDE I and SDE II are different roles")
	}
	if RoleSimilarity("Sr. Data Engineer", "Senior Data Engineer") != 1 {
		t.Error("Sr. is Senior")
	}
}

func TestDefaultScanSince(t *testing.T) {
	s := open_(t, at("2026-12-19 10:00"))
	ctx := context.Background()
	old := defaults.ScanSince
	t.Cleanup(func() { defaults.ScanSince = old })
	if err := SetDefaultScanSince("Dec 2024"); err == nil {
		t.Fatal("a date that isn't YYYY-MM-DD was taken")
	}
	if err := SetDefaultScanSince("2024-12-01"); err != nil {
		t.Fatal(err)
	}
	got, err := s.Settings(ctx)
	if err != nil || got.ScanSince != "2024-12-01" {
		t.Fatalf("default: %v %v", got.ScanSince, err)
	}
	if _, err := s.SaveSettings(ctx, Settings{WeeklyGoal: 10, NudgeDays: 14, GhostDays: 30, ScanSince: "2025-06-01"}); err != nil {
		t.Fatal(err)
	}
	if got, _ := s.Settings(ctx); got.ScanSince != "2025-06-01" {
		t.Fatalf("a saved date should win over the default, got %v", got.ScanSince)
	}
}

// "Mail checked" is when the collector last called in, not when the newest mail came: a quiet inbox isn't a
// stopped collector.
func TestDashboardSaysWhenGmailWasChecked(t *testing.T) {
	s := open_(t, at("2026-12-21 10:00"))
	ingest(t, s, ack) // the newest mail is from November
	d, _ := s.Dashboard(ctx)
	if d.Checked != nil || d.LastMail == nil {
		t.Fatalf("no collector yet: checked %v, last mail %v", d.Checked, d.LastMail)
	}
	_, key, _ := s.NewKey(ctx, "Apps Script")
	if !s.ValidKey(ctx, key) {
		t.Fatal("key")
	}
	d, _ = s.Dashboard(ctx)
	// the test clock says 10:00 in India: 04:30 UTC
	if d.Checked == nil || !strings.HasPrefix(*d.Checked, "2026-12-21T04:30") || *d.LastMail == *d.Checked {
		t.Fatalf("checked %v, last mail %v", *d.Checked, *d.LastMail)
	}
}
