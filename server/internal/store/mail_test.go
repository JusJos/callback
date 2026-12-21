package store

import (
	"database/sql"
	"strings"
	"testing"
	"time"

	"github.com/JusJos/callback/internal/classify"
)

func count(t *testing.T, s *Store, q string, args ...any) int {
	t.Helper()
	var n int
	if err := s.db.QueryRowContext(ctx, q, args...).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func TestMailTextAndSummaryAreKept(t *testing.T) {
	s := open_(t, at("2026-11-25 09:00"))
	ingest(t, s, interview)
	m, err := s.Mail(ctx, interview.ID)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(m.Text, "technical interview") || !strings.HasPrefix(m.Headline, "Interview for Backend Engineer") ||
		m.Gist == "" || m.Company != "Nimbus Labs" {
		t.Fatalf("mail = %+v", m)
	}
	acts, err := s.Activity(ctx, ActivityFilter{})
	if err != nil || len(acts) != 1 || acts[0].Headline != m.Headline {
		t.Fatalf("activity = %+v %v", acts, err)
	}
}

// A newsletter from a company's own address: you say it isn't a job, and the next one stays out, but under
// "Left out", and a real interview from the same address still comes through.
func TestNotJobIsLearnedAndNothingIsLost(t *testing.T) {
	s := open_(t, at("2026-12-10 09:00"))
	news := func(id, day string) classify.Mail {
		return classify.Mail{ID: id, Date: at(day + " 09:00"), From: "Orbitly <hello@orbitly.example>",
			Subject: "Orbitly product update: new hiring dashboard",
			Body:    "Thank you for your interest in Orbitly. Our hiring dashboard helps recruiters review each candidate application faster. Read the product update."}
	}
	a := ingest(t, s, news("n1", "2026-12-01"))
	if !a.Job {
		t.Skip("the rules already leave this one out")
	}
	if err := s.NotJob(ctx, "n1"); err != nil {
		t.Fatal(err)
	}
	b := ingest(t, s, news("n2", "2026-12-08"))
	if b.Job {
		t.Fatalf("a mail like one you said isn't a job came back: %+v", b)
	}
	left, err := s.LeftOut(ctx, 0)
	if err != nil {
		t.Fatal(err)
	}
	why := map[string]string{}
	for _, l := range left {
		why[l.ID] = l.LeftOut
	}
	if why["n1"] != "you" || why["n2"] != "rule" {
		t.Fatalf("left out = %v", why)
	}
	// a real interview from the same sender is never hidden by that guess
	inv := ingest(t, s, classify.Mail{ID: "n3", Date: at("2026-12-09 09:00"), From: "Orbitly <hello@orbitly.example>",
		Subject: "Interview invitation", Body: "Hi Justin, we would like to invite you to an interview for the Platform Engineer role at Orbitly on 15 December 2026 at 11:00 AM IST."})
	if !inv.Job {
		t.Fatalf("interview was hidden by a not-job rule: %+v", inv)
	}
	// and a left-out mail can be brought back
	if _, err := s.Rescue(ctx, "n2"); err != nil {
		t.Fatal(err)
	}
	if count(t, s, "SELECT job FROM messages WHERE id = 'n2'") != 1 || count(t, s, "SELECT COUNT(*) FROM notjob") != 0 {
		t.Fatal("rescue should make it a job mail and forget the rule")
	}
}

// A job site mails for everyone: saying one of its mails isn't a job leaves out that kind of subject only.
func TestNotJobOnSharedSenderIsBySubject(t *testing.T) {
	s := open_(t, at("2026-12-10 09:00"))
	if sh := subjectShape("Justin, view Priya's post and your next steps"); sh != "justin view post and your next steps" {
		t.Fatalf("shape = %q", sh)
	}
	ingest(t, s, ack)
	r := classify.Classify(ack)
	sender, shape := notJobKeys(r, ack.Subject)
	if sender != "" || !strings.HasPrefix(shape, "shape:no-reply@us.greenhouse-mail.io|thank you for applying to") {
		t.Fatalf("keys = %q %q", sender, shape)
	}
}

// You said one "your application was sent to …" mail isn't a job. Each of those is an application of its own:
// the next one, sent to another company, is still filed, and so are the ones already filed when everything is
// read again. Only the mail you tapped stays out.
func TestNotJobOnOneApplicationNeverHidesTheNext(t *testing.T) {
	s := open_(t, at("2026-12-20 09:00"))
	sent := func(id, company, day string) classify.Mail {
		return classify.Mail{ID: id, Date: at(day + " 09:00"), From: "LinkedIn <jobs-noreply@linkedin.com>",
			Subject: "Justin, your application was sent to " + company,
			Body: "Your application was sent to " + company + "\n\nBackend Engineer\n" + company +
				" · Bengaluru, Karnataka, India (Hybrid)\n\nApplied on " + day + "\n"}
	}
	if a := ingest(t, s, sent("s1", "Fernway", "2026-12-01")); !a.Job {
		t.Fatalf("first confirmation not filed: %+v", a)
	}
	ingest(t, s, sent("s2", "Nimbus", "2026-12-02"))
	if err := s.NotJob(ctx, "s1"); err != nil {
		t.Fatal(err)
	}
	if b := ingest(t, s, sent("s3", "Orbit Global", "2026-12-19")); !b.Job || b.ApplicationID == 0 {
		t.Fatalf("an application to another company was hidden by the tap on Fernway: %+v", b)
	}
	if _, err := s.db.ExecContext(ctx, "UPDATE settings SET value = '0' WHERE key = 'rules_version'"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Reread(ctx); err != nil {
		t.Fatal(err)
	}
	for id, want := range map[string]string{"s1": "you", "s2": "", "s3": ""} {
		var left string
		var job int
		s.db.QueryRowContext(ctx, "SELECT leftout, job FROM messages WHERE id = ?", id).Scan(&left, &job)
		if left != want || (want == "") != (job == 1) {
			t.Errorf("%s: left out %q job %d, want left out %q", id, left, job, want)
		}
	}
	if n := count(t, s, "SELECT COUNT(*) FROM applications"); n != 2 {
		t.Fatalf("applications = %d, want Nimbus and Orbit Global", n)
	}
}

// Mails read before the server kept their text are read again when the collector sends them, and the
// application they made is rebuilt from the better reading.
func TestRefetchRereadsAndFixesTheApplication(t *testing.T) {
	s := open_(t, at("2026-12-10 09:00"))
	// as the old server stored it: subject and a short snippet, no text, and a role with junk
	ingest(t, s, ack)
	if _, err := s.db.ExecContext(ctx, `UPDATE messages SET body = '', fetched = 0, version = 1 WHERE id = ?`, ack.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := s.db.ExecContext(ctx, `UPDATE applications SET role = 'Backend Engineer Req 4411', role_key = 'x'`); err != nil {
		t.Fatal(err)
	}
	ids, err := s.ToRefetch(ctx, 10)
	if err != nil || len(ids) != 1 {
		t.Fatalf("refetch = %v %v", ids, err)
	}
	out := ingest(t, s, ack)
	if out.Seen || !out.Job || out.ApplicationID == 0 {
		t.Fatalf("refetched = %+v", out)
	}
	var role string
	s.db.QueryRowContext(ctx, "SELECT role FROM applications").Scan(&role)
	if role != "Backend Engineer" || count(t, s, "SELECT COUNT(*) FROM applications") != 1 {
		t.Fatalf("role = %q", role)
	}
	if again := ingest(t, s, ack); !again.Seen {
		t.Fatal("a mail with its text kept is not read again")
	}
}

// When the rules change, everything is read again, but what you decided stays.
func TestRereadKeepsYourAnswers(t *testing.T) {
	s := open_(t, at("2026-12-10 09:00"))
	ingest(t, s, ack)
	ingest(t, s, anonymous) // asks which company
	qs, _ := s.Questions(ctx)
	var qid int64
	for _, q := range qs {
		if q.Kind == "company" {
			qid = q.ID
		}
	}
	if qid == 0 {
		t.Fatal("expected a company question")
	}
	if err := s.Answer(ctx, qid, Answer{Company: "Fernway Logistics", Role: "Data Engineer"}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.db.ExecContext(ctx, "DELETE FROM settings WHERE key = 'rules_version'"); err != nil {
		t.Fatal(err)
	}
	n, err := s.Reread(ctx)
	if err != nil || n < 2 {
		t.Fatalf("reread %d %v", n, err)
	}
	var company, role string
	if err := s.db.QueryRowContext(ctx, `SELECT c.name, a.role FROM messages m JOIN applications a ON a.id = m.application_id
		JOIN companies c ON c.id = a.company_id WHERE m.id = ?`, anonymous.ID).Scan(&company, &role); err != nil {
		t.Fatal(err)
	}
	if company != "Fernway Logistics" || role != "Data Engineer" {
		t.Fatalf("your answer moved: %s / %s", company, role)
	}
	if n, _ := s.Reread(ctx); n != 0 {
		t.Fatal("read again with the same rules")
	}
}

// Role questions offer what the mail says first.
func TestRoleSuggestionsComeFromTheMail(t *testing.T) {
	s := open_(t, at("2026-12-10 09:00"))
	ingest(t, s, classify.Mail{ID: "r1", Date: at("2026-12-09 09:00"), From: "Kestrel Talent <talent@kestrel.example>",
		Subject: "Your application", Body: "Thank you for applying to Kestrel. Our team is reviewing candidates for Senior Platform Engineer and Site Reliability Engineer openings."})
	qs, err := s.Questions(ctx)
	if err != nil {
		t.Fatal(err)
	}
	for _, q := range qs {
		if q.Kind == "role" {
			if len(q.Suggest) == 0 || q.Suggest[0] != "Senior Platform Engineer" {
				t.Fatalf("suggest = %q", q.Suggest)
			}
			return
		}
	}
	t.Fatalf("no role question: %+v", qs)
}

// A question you skipped is not asked again when the mails are read again, though the application it was on is
// made again.
func TestSkippedQuestionStaysSkipped(t *testing.T) {
	s := open_(t, at("2026-12-10 09:00"))
	ingest(t, s, classify.Mail{ID: "r1", Date: at("2026-12-09 09:00"), From: "Kestrel Talent <talent@kestrel.example>",
		Subject: "Your application", Body: "Thank you for applying to Kestrel. Our team is reviewing candidates for Senior Platform Engineer and Site Reliability Engineer openings."})
	open := func() []Question {
		qs, err := s.Questions(ctx)
		if err != nil {
			t.Fatal(err)
		}
		return qs
	}
	qs := open()
	if len(qs) != 1 || qs[0].Kind != "role" {
		t.Fatalf("questions = %+v", qs)
	}
	if err := s.Answer(ctx, qs[0].ID, Answer{Skip: true}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.db.ExecContext(ctx, "DELETE FROM settings WHERE key = 'rules_version'"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Reread(ctx); err != nil {
		t.Fatal(err)
	}
	if qs := open(); len(qs) != 0 {
		t.Fatalf("a skipped question came back: %+v", qs)
	}
	if count(t, s, "SELECT COUNT(*) FROM applications") != 1 {
		t.Fatal("the application should still be there")
	}
}

// Deleting an application keeps its mails, under "Left out".
func TestDeleteKeepsMails(t *testing.T) {
	s := open_(t, at("2026-12-10 09:00"))
	out := ingest(t, s, ack)
	if err := s.DeleteApplication(ctx, out.ApplicationID); err != nil {
		t.Fatal(err)
	}
	var subject sql.NullString
	s.db.QueryRowContext(ctx, "SELECT subject FROM messages WHERE id = ?", ack.ID).Scan(&subject)
	if subject.String == "" {
		t.Fatal("the mail's text was dropped")
	}
}

// Marking a stage: the same mark twice is one line; changing your mind before any new mail replaces the line;
// a step back (interview → assessment) takes.
func TestMarksDontRepeat(t *testing.T) {
	s := open_(t, at("2026-11-25 09:00"))
	ingest(t, s, ack)
	out := ingest(t, s, interview)
	app := out.ApplicationID
	marks := func() int {
		return count(t, s, "SELECT COUNT(*) FROM events WHERE application_id = ?", app)
	}
	status := func() (st, stage string) {
		s.db.QueryRowContext(ctx, "SELECT status, stage FROM applications WHERE id = ?", app).Scan(&st, &stage)
		return
	}
	if st, _ := status(); st != "interview" {
		t.Fatalf("status %s", st)
	}
	for _, m := range []string{"interview", "interview"} {
		if err := s.UpdateApplication(ctx, app, AppInput{Status: &m}); err != nil {
			t.Fatal(err)
		}
	}
	if marks() != 0 {
		t.Fatalf("marking what it already is added %d line(s)", marks())
	}
	for _, m := range []string{"assessment", "assessment", "offer", "assessment"} {
		if err := s.UpdateApplication(ctx, app, AppInput{Status: &m}); err != nil {
			t.Fatal(err)
		}
	}
	if st, stage := status(); st != "assessment" || stage != "assessment" || marks() != 1 {
		t.Fatalf("status %s stage %s, %d line(s)", st, stage, marks())
	}
	// a mail after the mark, then a new mark: a new line
	s.Now = func() time.Time { return at("2026-12-06 10:00") }
	ingest(t, s, reject)
	m := "interview"
	if err := s.UpdateApplication(ctx, app, AppInput{Status: &m}); err != nil {
		t.Fatal(err)
	}
	if st, _ := status(); st != "interview" || marks() != 2 {
		t.Fatalf("status %s, %d line(s)", st, marks())
	}
}

// An application you touched keeps its place but takes its role from the mails again, unless you typed it.
func TestRereadFixesRoleOnAppYouTouched(t *testing.T) {
	s := open_(t, at("2026-12-10 09:00"))
	out := ingest(t, s, ack)
	if _, err := s.db.ExecContext(ctx, "UPDATE applications SET role = 'review vary by' WHERE id = ?", out.ApplicationID); err != nil {
		t.Fatal(err)
	}
	if _, err := s.db.ExecContext(ctx, "UPDATE messages SET by_you = 1 WHERE id = ?", ack.ID); err != nil {
		t.Fatal(err)
	}
	s.db.ExecContext(ctx, "DELETE FROM settings WHERE key = 'rules_version'")
	if _, err := s.Reread(ctx); err != nil {
		t.Fatal(err)
	}
	var role string
	s.db.QueryRowContext(ctx, "SELECT role FROM applications WHERE id = ?", out.ApplicationID).Scan(&role)
	if role != "Backend Engineer" {
		t.Fatalf("role = %q", role)
	}
}

func TestTidyRoles(t *testing.T) {
	s := open_(t, at("2026-12-10 09:00"))
	a := ingest(t, s, ack)
	s.db.ExecContext(ctx, "UPDATE applications SET role = 'Forward Deployed Engineer job', role_by_you = 1 WHERE id = ?", a.ApplicationID)
	if err := tidyRoles(s.db); err != nil {
		t.Fatal(err)
	}
	var role string
	var yours int
	s.db.QueryRowContext(ctx, "SELECT role, role_by_you FROM applications WHERE id = ?", a.ApplicationID).Scan(&role, &yours)
	if role != "Forward Deployed Engineer" || yours != 1 {
		t.Fatalf("role %q yours %d", role, yours)
	}
	s.db.ExecContext(ctx, "UPDATE applications SET role = 'Hchcjc' WHERE id = ?", a.ApplicationID)
	tidyRoles(s.db)
	s.db.QueryRowContext(ctx, "SELECT role_by_you FROM applications WHERE id = ?", a.ApplicationID).Scan(&yours)
	if yours != 0 {
		t.Fatal("a role that isn't a job title stayed yours")
	}
}

// "We've received it" and "we're reviewing it" are not hearing back; a test, an interview or a no is.
func TestAcknowledgmentIsNotHeardBack(t *testing.T) {
	s := open_(t, at("2026-11-25 09:00"))
	a := ingest(t, s, ack)
	review := classify.Mail{ID: "m9", ThreadID: "t9", Date: at("2026-11-04 10:00"),
		From: "Nimbus Labs <no-reply@us.greenhouse-mail.io>", Subject: "Your application is under review",
		Body: "Hi Justin, your application for the Backend Engineer position at Nimbus Labs is under review. We will get back to you soon.\n\nhttps://job-boards.greenhouse.io/nimbuslabs"}
	if out := ingest(t, s, review); out.ApplicationID != a.ApplicationID {
		t.Fatalf("the review mail should join the application: %+v", out)
	}
	app, _ := s.Application(ctx, a.ApplicationID)
	if app.HeardBack || app.Status != "applied" {
		t.Fatalf("an acknowledgment is not an answer: %+v", app)
	}
	d, err := s.Dashboard(ctx)
	if err != nil || d.Replied != 0 || d.Waiting != 1 || d.ReplyEvery != 0 || d.DaysToReply != -1 {
		t.Fatalf("dashboard = %+v %v", d, err)
	}
	ingest(t, s, interview)
	app, _ = s.Application(ctx, a.ApplicationID)
	if !app.HeardBack {
		t.Fatalf("an interview invite is an answer: %+v", app)
	}
	d, _ = s.Dashboard(ctx)
	if d.Replied != 1 || d.MovedOn != 1 || d.ReplyEvery != 1 || d.DaysToReply != 18.5 || d.SinceLast != 23 {
		t.Fatalf("dashboard = replied %d moved %d every %d days %v since %d", d.Replied, d.MovedOn, d.ReplyEvery, d.DaysToReply, d.SinceLast)
	}
}

// An older reading stored fernway.com's company as "Tracking": the next mail that names Fernway renames it.
func TestJunkCompanyNameGivesWay(t *testing.T) {
	s := open_(t, at("2026-12-20 09:00"))
	if _, err := s.db.ExecContext(ctx, `INSERT INTO companies(name, key, domain, created_at) VALUES ('Tracking', 'tracking', 'fernway.com', '2026-12-01T00:00:00Z')`); err != nil {
		t.Fatal(err)
	}
	out := ingest(t, s, classify.Mail{ID: "j1", ThreadID: "tj1", Date: at("2026-12-10 10:00"),
		From: "Fernway Recruiting <recruiting@jobs.fernway.com>", Subject: "Thank you for your Application!",
		Body: "Hi Justin, Thank you for applying to the Software Engineer position at Fernway! We're reviewing your application."})
	app, _ := s.Application(ctx, out.ApplicationID)
	if app.Company != "Fernway" || app.Domain != "fernway.com" {
		t.Fatalf("company = %q (%s), want Fernway (fernway.com)", app.Company, app.Domain)
	}
}

func TestLeads(t *testing.T) {
	var rs []row
	add := func(src, role string, n, replied int) {
		for i := 0; i < n; i++ {
			rs = append(rs, row{src: src, roleType: role, appliedOn: "2026-11-01", heardBack: i < replied})
		}
	}
	add("Referral", "Backend", 3, 2)
	add("LinkedIn", "Backend", 6, 0)
	add("Company site", "Data", 4, 1)
	d := Dashboard{Total: len(rs), Replied: 3}
	leads(&d, rs)
	if d.Works == nil || d.Works.Name != "Referral" || d.Works.Replied != 2 || d.Works.Times != 2.9 {
		t.Fatalf("works = %+v", d.Works)
	}
	if d.Cold == nil || d.Cold.Name != "LinkedIn" || d.Cold.Applied != 6 {
		t.Fatalf("cold = %+v", d.Cold)
	}
}

func TestReadableText(t *testing.T) {
	in := "Hi Justin,&nbsp;thanks for applying to Fernway &amp; Co.\r\n\r\n--------------------------------\r\n" +
		"View job: https://jobs.fernway.com/view/123?trk=abc%3D%3D \r\n* * * * * * * *\r\n\r\n\r\n\r\nRegards\u200b"
	want := "Hi Justin, thanks for applying to Fernway & Co.\n\nView job: https://jobs.fernway.com/view/123?trk=abc%3D%3D\n\nRegards"
	if got := readable(in); got != want {
		t.Fatalf("readable =\n%q\nwant\n%q", got, want)
	}
	if got := readable("Step 1 - apply\nA - B"); got != "Step 1 - apply\nA - B" {
		t.Fatalf("a line with words is not a divider: %q", got)
	}
}
