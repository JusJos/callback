package classify

import (
	"strings"
	"testing"
	"time"
)

// Every company and person here is made up. The mails follow the shapes real hiring systems send.
var received = time.Date(2026, 12, 20, 10, 0, 0, 0, defaultZone)

type want struct {
	job      bool
	alert    bool
	status   Status
	company  string
	role     string
	roleType string
	source   string
	jobID    string
	slot     string // "2006-01-02 15:04 MST" or "" for none; "~" prefix: found but not exact
}

var cases = []struct {
	name string
	m    Mail
	w    want
}{
	{"greenhouse thanks for applying", Mail{
		From:    "Nimbus Labs <no-reply@us.greenhouse-mail.io>",
		Subject: "Thank you for applying to Nimbus Labs",
		Body: `Hi Justin,

Thank you for your interest in Nimbus Labs! We've received your application for the Backend Engineer position and our team will review it. If your experience matches what we're looking for, we will reach out to schedule an interview.

View your application: https://job-boards.greenhouse.io/nimbuslabs/jobs/4012345

Best,
Nimbus Labs Recruiting`}, want{job: true, status: Applied, company: "Nimbus Labs", role: "Backend Engineer", roleType: "Backend", source: "Company site"}},

	{"linkedin application sent", Mail{
		From:    "LinkedIn <jobs-noreply@linkedin.com>",
		Subject: "Justin, your application was sent to Orbitly",
		Body: `Your application was sent to Orbitly

Software Engineer II
Orbitly · Bengaluru, Karnataka, India (Hybrid)

Applied on December 3, 2026

Now, take these next steps for more success with your job search.
Top job picks for you: https://www.linkedin.com/jobs/collections/`}, want{job: true, status: Applied, company: "Orbitly", role: "Software Engineer II", roleType: "SDE", source: "LinkedIn"}},

	{"workday received with job id", Mail{
		From:    "Peregrine Pay <peregrinepay@myworkday.com>",
		Subject: "Application Received - Software Development Engineer - JR104233",
		Body: `Dear Justin,

Thank you for applying to Peregrine Pay. We have received your application for Software Development Engineer (JR104233).

You can review your application status at https://peregrinepay.wd5.myworkdayjobs.com/en-US/Careers/userHome`}, want{job: true, status: Applied, company: "Peregrine Pay", role: "Software Development Engineer", roleType: "SDE", jobID: "JR104233", source: "Company site"}},

	{"lever rejection", Mail{
		From:    "Tessellate <no-reply@hire.lever.co>",
		Subject: "Your application to Tessellate",
		Body: `Hi Justin,

Thank you for taking the time to apply for the Platform Engineer role at Tessellate. Unfortunately, we have decided not to move forward with your application at this time.

We appreciate your interest and wish you the best.

https://jobs.lever.co/tessellate/8c1f-77aa`}, want{job: true, status: Rejected, company: "Tessellate", role: "Platform Engineer", roleType: "DevOps / Infra"}},

	{"interview with time range", Mail{
		From:    "Priya Raman <priya.raman@zephyrhealth.com>",
		Subject: "Interview invitation - Zephyr Health",
		Body: `Hi Justin,

Thanks for applying for the Software Engineer, Backend role. We'd like to invite you to a technical interview on Tuesday, 6 January 2027 at 3:00 PM - 4:00 PM IST.

Join: https://meet.google.com/abc-defg-hij

Regards,
Priya Raman
Talent Acquisition, Zephyr Health`}, want{job: true, status: Interview, company: "Zephyr Health", role: "Software Engineer, Backend", roleType: "Backend", slot: "2027-01-06 15:00 IST-16:00"}},

	{"online assessment", Mail{
		From:    "Quantico Systems Hiring <hiring@quanticosystems.com>",
		Subject: "Next step: Online Assessment for Associate Software Engineer",
		Body: `Hello Justin,

Thank you for applying to Quantico Systems. As the next step, please complete the online assessment within 5 days: https://www.hackerrank.com/test/abc123

Best of luck!`}, want{job: true, status: Assessment, company: "Quantico Systems", role: "Associate Software Engineer", roleType: "SDE"}},

	{"offer", Mail{
		From:    "Orbitly People Team <people@orbitly.io>",
		Subject: "Offer letter - Orbitly",
		Body: `Dear Justin,

Congratulations! We are pleased to offer you the position of SDE II at Orbitly. Please find your offer letter attached.`}, want{job: true, status: Offer, company: "Orbitly", role: "SDE II", roleType: "SDE"}},

	{"job alert is not an application", Mail{
		From:    "LinkedIn Job Alerts <jobalerts-noreply@linkedin.com>",
		Subject: "Software Engineer: Nimbus Labs and 12 more jobs in Bengaluru",
		Body: `Jobs you may be interested in

Software Engineer - Nimbus Labs - Bengaluru
Backend Developer - Orbitly - Remote

Apply now`}, want{alert: true}},

	{"loan application is not a job", Mail{
		From:    "Sunrise Bank <alerts@sunrisebank.example>",
		Subject: "Your loan application has been received",
		Body:    `Dear Customer, thank you for applying for a personal loan. Your application has been received and is under review.`}, want{}},

	{"reschedule is not a rejection", Mail{
		From:    "Priya Raman <priya.raman@zephyrhealth.com>",
		Subject: "Re: Interview invitation - Zephyr Health",
		Body: `Hi Justin,

Unfortunately, the interviewer is unavailable, so we need to reschedule your interview to 8 January 2027 at 11:00 AM IST. Please confirm this works.

Thanks,
Priya`}, want{job: true, status: Interview, company: "Zephyr Health", slot: "2027-01-08 11:00 IST-12:00"}},

	{"no company anywhere", Mail{
		From:    "no-reply@greenhouse-mail.io",
		Subject: "Thank you for your application",
		Body:    `Hi Justin, thanks for applying! We have received your application and will be in touch.`}, want{job: true, status: Applied}},

	{"naukri applied", Mail{
		From:    "Naukri <info@naukri.com>",
		Subject: "You have successfully applied to Senior Software Engineer at Kestrel Analytics",
		Body:    "Dear Justin,\n\nYou have successfully applied to the following job.\n\nSenior Software Engineer\nKestrel Analytics, Pune\n\nAll the best!"}, want{job: true, status: Applied, company: "Kestrel Analytics", role: "Senior Software Engineer", roleType: "SDE", source: "Naukri"}},

	{"workday status changed", Mail{
		From:    "Peregrine Pay <peregrinepay@myworkday.com>",
		Subject: "Update on your application",
		Body:    "Your application status has changed. Log in to view it: https://peregrinepay.wd5.myworkdayjobs.com/en-US/Careers/userHome"}, want{job: true, status: Update, company: "Peregrine Pay"}},

	{"if not selected we keep your resume", Mail{
		From:    "Kestrel Analytics Careers <careers@kestrelanalytics.com>",
		Subject: "Application received",
		Body:    "Thank you for applying for the Data Analyst position at Kestrel Analytics. If you are not selected for this role, we will keep your resume on file for future openings."}, want{job: true, status: Applied, company: "Kestrel Analytics", role: "Data Analyst", roleType: "Data", source: "Company site"}},

	{"scam warning is not an offer", Mail{
		From:    "Tessellate Recruiting <jobs@tessellate.dev>",
		Subject: "We received your application",
		Body: `Hi Justin, thanks for applying for the Frontend Engineer role at Tessellate. We have received your application.

Note: Tessellate never asks candidates for money for an offer letter. Beware of fraudulent job offers.`}, want{job: true, status: Applied, company: "Tessellate", role: "Frontend Engineer", roleType: "Frontend", source: "Company site"}},

	{"calendly booking", Mail{
		From:    "Calendly <notifications@calendly.com>",
		Subject: "New Event: Recruiter call with Nimbus Labs",
		Body:    "A new event has been scheduled.\n\nEvent: Recruiter call with Nimbus Labs\nDate: Monday, January 11, 2027\nTime: 10:30am - 11:00am (India Standard Time)"}, want{job: true, status: Interview, company: "Nimbus Labs", slot: "2027-01-11 10:30 IST-11:00"}},

	{"college admission is not a job", Mail{
		From:    "Admissions <admissions@stateuniversity.example>",
		Subject: "Thank you for applying",
		Body:    "Thank you for applying to the MS in Computer Science program at State University. Your application for admission has been received."}, want{}},

	{"interview without a date", Mail{
		From:    "Arjun Mehta <arjun@kestrelanalytics.com>",
		Subject: "Next steps for the Backend Developer role",
		// Only the domain names the company here; the store matches the domain to the company you already have.
		Body: "Hi Justin, we'd like to schedule a technical interview next week. Please share your availability."}, want{job: true, status: Interview, company: "Kestrelanalytics", role: "Backend Developer", roleType: "Backend"}},

	{"interview date without a time", Mail{
		From:    "Zephyr Health Recruiting <recruiting@zephyrhealth.com>",
		Subject: "Your interview with Zephyr Health",
		Body:    "Hi Justin, your interview is scheduled for 12 Jan 2027. We will send the meeting link a day before."}, want{job: true, status: Interview, company: "Zephyr Health", slot: "~2027-01-12"}},

	{"darwinbox submitted", Mail{
		From:    "Kestrel Analytics <no-reply@darwinbox.in>",
		Subject: "Application submitted successfully",
		Body:    "Dear Justin,\n\nYour application for the position of Backend Developer has been submitted successfully.\n\nTrack it at https://kestrelanalytics.darwinbox.in/ms/candidate/careers"}, want{job: true, status: Applied, company: "Kestrel Analytics", role: "Backend Developer", roleType: "Backend", source: "Company site"}},

	{"rejection after interviews", Mail{
		From:    "Nimbus Labs <no-reply@us.greenhouse-mail.io>",
		Subject: "Your application with Nimbus Labs",
		Body: `Hi Justin,

Thank you for interviewing with us for the Backend Engineer position. After careful consideration, we have decided to move forward with other candidates whose experience more closely matches our needs.

https://job-boards.greenhouse.io/nimbuslabs`}, want{job: true, status: Rejected, company: "Nimbus Labs", role: "Backend Engineer", roleType: "Backend", source: "Company site"}},

	{"fde role type", Mail{
		From:    "Lumen Grid Talent <talent@lumengrid.ai>",
		Subject: "Thanks for applying - Forward Deployed Engineer",
		Body:    "Hi Justin, thank you for applying to Lumen Grid. We have received your application for the Forward Deployed Engineer role."}, want{job: true, status: Applied, company: "Lumen Grid", role: "Forward Deployed Engineer", roleType: "FDE", source: "Company site"}},

	{"domain is short for the full name", Mail{
		From:    "Fernway Logistics Careers <careers@fernway.example>",
		Subject: "Application received",
		Body:    "Thank you for applying to Fernway Logistics. We have received your application for Backend Engineer and will review it shortly."}, want{job: true, status: Applied, company: "Fernway Logistics", role: "Backend Engineer", roleType: "Backend", source: "Company site"}},
}

func TestClassify(t *testing.T) {
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			c.m.Date = received
			r := Classify(c.m)
			w := c.w
			check := func(field, got, want string) {
				if got != want {
					t.Errorf("%s = %q, want %q (why %q)", field, got, want, r.Why)
				}
			}
			if r.Job != w.job || r.Alert != w.alert {
				t.Fatalf("job/alert = %v/%v, want %v/%v (status %q why %q)", r.Job, r.Alert, w.job, w.alert, r.Status, r.Why)
			}
			if !w.job {
				return
			}
			check("status", string(r.Status), string(w.status))
			check("company", r.Company, w.company)
			check("role", r.Role, w.role)
			check("role type", r.RoleType, w.roleType)
			if w.source != "" {
				check("source", r.Source, w.source)
			}
			if w.jobID != "" {
				check("job id", r.JobID, w.jobID)
			}
			got := ""
			if s := r.Interview; s != nil {
				if s.Exact {
					got = s.Start.Format("2006-01-02 15:04 MST") + "-" + s.End.Format("15:04")
				} else {
					got = "~" + s.Start.Format("2006-01-02")
				}
			}
			check("interview", got, w.slot)
		})
	}
}

func TestNameKey(t *testing.T) {
	for in, want := range map[string]string{"Acme, Inc.": "acme", "ACME Pvt Ltd": "acme", "Zephyr Health": "zephyrhealth", "Kestrel Analytics Private Limited": "kestrelanalytics"} {
		if got := NameKey(in); got != want {
			t.Errorf("NameKey(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestSnippetNeverWhole(t *testing.T) {
	long := strings.Repeat("word ", 400)
	if s := Snippet(long, 200); len([]rune(s)) > 201 {
		t.Fatalf("snippet is %d runes", len([]rune(s)))
	}
}

func TestBaseDomain(t *testing.T) {
	for in, want := range map[string]string{"us.greenhouse-mail.io": "greenhouse-mail.io", "mail.acme.co.in": "acme.co.in", "hire.lever.co": "lever.co", "acme.com": "acme.com"} {
		if got := baseDomain(in); got != want {
			t.Errorf("baseDomain(%q) = %q, want %q", in, got, want)
		}
	}
}
