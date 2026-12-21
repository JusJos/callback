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
	// a brand the job site writes in small letters is still the company
	{"linkedin application sent, small-letter brand", Mail{
		From:    "LinkedIn <jobs-noreply@linkedin.com>",
		Subject: "Justin, your application was sent to quokka",
		Body: `Your application was sent to quokka
SDE 1
quokka
Bengaluru
View job: https://www.linkedin.com/comm/jobs/view/4100000001
---------------------------------------------------------
Applied on March 9, 2026
----------------------------------------------------------------
Now, take these next steps for more success
View similar jobs you may be interested in
Software Developer
Kestrel
Bengaluru
3 connections
View job: https://www.linkedin.com/comm/jobs/view/4100000002`}, want{job: true, status: Applied, company: "Quokka", role: "SDE 1", roleType: "SDE", source: "LinkedIn"}},
	// a note in brackets after the name is not part of it
	{"linkedin application sent, bracket note", Mail{
		From:    "LinkedIn <jobs-noreply@linkedin.com>",
		Subject: "Justin, your application was sent to Zephyr (YC S22)",
		Body: `Your application was sent to Zephyr (YC S22)

Backend Engineer
Zephyr (YC S22) · Bengaluru, Karnataka, India (On-site)

Applied on December 19, 2026`}, want{job: true, status: Applied, company: "Zephyr", role: "Backend Engineer", roleType: "Backend", source: "LinkedIn"}},
	// the company's reply, passed on with nothing in the text but where it came from: an update on that application
	{"linkedin word from the company", Mail{
		From:    "LinkedIn <jobs-noreply@linkedin.com>",
		Subject: "Your application to Backend Engineer at Kestrel Housing Finance Limited",
		Body: `Your update from Kestrel Housing Finance Limited
----------------------------------------
This email was intended for Justin (Backend Developer)
Learn why we included this: https://www.linkedin.com/help/linkedin/answer/4788
You are receiving LinkedIn notification emails.`}, want{job: true, status: Update, company: "Kestrel Housing Finance Limited", role: "Backend Engineer", roleType: "Backend", source: "LinkedIn"}},
	{"linkedin word from the company, the whole role", Mail{
		From:    "LinkedIn <jobs-noreply@linkedin.com>",
		Subject: "Your application to Software Development Engineer in Test at Fernway",
		Body: `Your update from Fernway
----------------------------------------
You are receiving LinkedIn notification emails.`}, want{job: true, status: Update, company: "Fernway", role: "Software Development Engineer in Test", roleType: "SDE", source: "LinkedIn"}},
	{"linkedin application viewed", Mail{
		From:    "LinkedIn <jobs-noreply@linkedin.com>",
		Subject: "Your application was viewed by Fernway",
		Body: `----------------------------------------
This email was intended for Justin (Backend Developer)
You are receiving LinkedIn notification emails.`}, want{job: true, status: Update, company: "Fernway", source: "LinkedIn"}},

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

	{"we are reviewing it is just applied", Mail{
		From:    "Kestrel Analytics Careers <careers@kestrelanalytics.com>",
		Subject: "Your application is under review",
		Body:    "Hi Justin,\n\nYour application for the Data Engineer role is under review. Our hiring team will get back to you if your profile matches.\n\nKestrel Analytics Recruiting"}, want{job: true, status: Applied, company: "Kestrel Analytics", role: "Data Engineer", roleType: "Data"}},

	{"creditor townhall is not an interview", Mail{
		From:    `"Orbit Pay Scheme Manager" <orbitpayscheme@apps.examplefirm.com>`,
		Subject: "Orbit Pay: Next Townhall on Court Application and Next Steps",
		Body:    "Dear Sir / Madam,\n\nThe Scheme Manager intends to hold a Townhall with all Scheme Creditors to discuss the Court Application and next steps. It is on 16 December 2025, 7.30am SGT on Zoom.\n\nZoom link: https://us06web.zoom.us/j/81800000000\n\nAny creditor who wishes to respond may file an affidavit."}, want{job: false}},

	{"placeholder sender domain and a short name", Mail{
		From:    "Amex Recruiting <Amex_Recruiting_AXP@invalidemail.com>",
		Subject: "An update on your application for Software Engineer I - (25012345)",
		Body:    "Dear Justin,\n\nThank you for your interest in the Software Engineer I position at American Express. After careful review, we have decided not to move forward with your application.\n\nAmex Recruiting"}, want{job: true, status: Rejected, company: "American Express", role: "Software Engineer I", roleType: "SDE"}},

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

	// Shapes of mails that fooled the first version, with made-up names.
	{"bank card declined is not a rejection", Mail{
		From:    "Kestrel Bank Alerts <alerts@kestrelbank.example>",
		Subject: "Transaction declined on your Kestrel Bank card",
		Body:    "Dear Customer, your transaction of Rs 1,499 at an internet merchant was declined. Unfortunately we are unable to process this transaction. Your credit card application status is unchanged."}, want{}},

	{"loan application update is not a job", Mail{
		From:    "QuickRupee <updates@mt.quickrupee.example>",
		Subject: "Your application update is ready",
		Body:    "Hi Justin, your personal loan application has been shortlisted for instant approval. Complete your KYC to see your EMI and interest rate. Apply now for an internet-only offer."}, want{alert: true}},

	{"course enrolment is not a job", Mail{
		From:    "SkillNest <hello@edu.skillnest.example>",
		Subject: "Your application for the Data Science bootcamp",
		Body:    "Thank you for applying to the SkillNest Data Science cohort. Your enrolment is under review; pay the course fee to reserve your seat in the batch."}, want{}},

	{"company reviews digest is an alert", Mail{
		From:    "Glassdoor Community <noreply@glassdoor.com>",
		Subject: "Employee reviews: Is Orbitly a good place to work?",
		Body:    "Congratulations on your interest in Orbitly! See what employees say. Read employee reviews and salaries. More jobs for you: Backend Engineer at Orbitly."}, want{alert: true}},

	{"someone's post is an alert", Mail{
		From:    "LinkedIn <notifications-noreply@linkedin.com>",
		Subject: "Justin, view Priya's post and your next steps",
		Body:    "Priya Nair shared a post: we are hiring a Software Engineer at Orbitly. Your next steps: update your profile and apply now to jobs that match."}, want{alert: true}},

	{"job site alert sender saying shortlisted is an ad", Mail{
		From:    "JobSprout Alerts <alerts@jobsalert.jobsprout.example>",
		Subject: "You are shortlisted for 12 new jobs",
		Body:    "Congratulations Justin, you have been shortlisted by recruiters for Backend Developer roles at Nexora and 11 more companies. View jobs."}, want{alert: true}},

	{"cloud sign-up verify is not a job", Mail{
		From:    "Stratus Cloud <no-reply@verify.signup.stratuscloud.example>",
		Subject: "Verify your email to complete your Stratus Cloud account application",
		Body:    "Please verify your email address to finish creating your account. Your sign-up application will expire in 24 hours."}, want{}},

	{"test platform thank you for applying is applied", Mail{
		From:    "TalentTrack for Work <no-reply@talenttrackcareers.example>",
		Subject: "Thank you for applying to Lumen Grid",
		Body:    "Hi Justin, thank you for applying for the Software Engineer position at Lumen Grid. You will receive a coding assessment on HackerRank in the coming days if your profile is shortlisted."}, want{job: true, status: Applied, company: "Lumen Grid", role: "Software Engineer", roleType: "SDE"}},

	{"real test invite is an assessment", Mail{
		From:    "Lumen Grid Recruiting <recruiting@lumengrid.ai>",
		Subject: "Online assessment for Software Engineer",
		Body:    "Hi Justin, you are invited to take the online assessment for the Software Engineer role. Start the test here before Friday 6 PM: https://www.hackerrank.com/test/abc123/login"}, want{job: true, status: Assessment, company: "Lumen Grid", role: "Software Engineer", roleType: "SDE"}},

	{"role with requisition number", Mail{
		From:    "Peregrine Pay Careers <careers@peregrinepay.example>",
		Subject: "Application received",
		Body:    "Thank you for applying to Peregrine Pay. We have received your application for the Position Cloud Engineering Specialist Req 61490 and will review it soon."}, want{job: true, status: Applied, company: "Peregrine Pay", role: "Cloud Engineering Specialist", roleType: "DevOps / Infra"}},

	{"role with job word and duration", Mail{
		From:    "Fernway Logistics Careers <careers@fernway.example>",
		Subject: "Thanks for applying - Data Engineer- 6months",
		Body:    "Thank you for applying to Fernway Logistics. We have received your application."}, want{job: true, status: Applied, company: "Fernway Logistics", role: "Data Engineer", roleType: "Data"}},

	{"practice site contest is not an interview", Mail{
		From:    "CodeDojo <no-reply@codedojo.example>",
		Subject: "Justin, join the CodeDojo Contest and get ready for interview prep!",
		Body:    "Weekly contest this Sunday. Practice the questions top companies ask in interviews."}, want{alert: true}},

	{"role that starts with Application", Mail{
		From:    "Orbitly Recruiting <no-reply@oracle.com>",
		Subject: "We received your application",
		Body:    "Hi Justin, Thank you for your interest in a career at Orbitly! We appreciate you taking the time to submit your application for the role of Application Solution Developer 1 - 352828. If you'd like to review it, sign in."}, want{job: true, status: Applied, company: "Orbitly", role: "Application Solution Developer 1", roleType: "Solutions"}},

	{"loan app status is not a job", Mail{
		From:    "RupeeNest <hello@mt.rupeenest247.example>",
		Subject: "Your application has been approved: Check the amount",
		Body:    "GET FUNDS NOW. Hello, Great news about your application, it has been checked by our partners and you are ready to go! Follow the final steps to see the total amount you'll receive."}, want{}},

	{"course ad dressed as a rejection", Mail{
		From:    "SkillDojo <hello@careercamp.skilldojo.example>",
		Subject: "Update: Confirm your application to become job-ready for analytics roles",
		Body:    "Hey Justin, Thanks for interviewing with us. Unfortunately, we won't be moving forward with your application this time. Tired of hearing this after every interview?"}, want{}},

	{"rejection cut short in a preview", Mail{
		From:    "Orbitly Recruitment <system@successfactors.eu>",
		Subject: "Your application for Position Cloud Engineering Specialist Req 61490\u200b\u200b",
		Body:    "Hi Justin Thanks for taking the time to apply for the position of Cloud Engineering Specialist. After careful consideration, we believe your skills and experience may not fully align with the requirements for this role and therefore will…"}, want{job: true, status: Rejected, company: "Orbitly", role: "Cloud Engineering Specialist", roleType: "DevOps / Infra"}},

	// Older mails, read once the collector sent them all (made-up names, real shapes)
	{"offer letter through a hiring system, with a phone number in it", Mail{
		From:    "RippleHire <noreply@dreamoffers.co>",
		Subject: "Congratulations! Your offer letter from Kestrel Analytics is here",
		Body:    "Hi Justin,\n\nOn behalf of Kestrel Analytics, we are delighted to make an offer to you so that you can join us.\n\nQuestions? Call 020-66500000."}, want{job: true, status: Offer, company: "Kestrel Analytics"}},

	{"community digest is not an interview", Mail{
		From:    "Glassdoor Community <noreply@glassdoor.com>",
		Subject: "Hi Community (Please Advise)",
		Body:    "Hear the hottest real talk. I applied to 40 jobs and had a case interview at a big firm last week. Human Resources said they would call."}, want{alert: true}},

	{"a kind of hire is not the company", Mail{
		From:    "Nimbus Technologies Ltd <NIMORC@workflow.mail.ap1.cloud.oracle.com>",
		Subject: "Status update for job application to FRESHER",
		Body:    "Hi Justin, We greatly appreciate your interest in Nimbus and the time you have put into applying for a role with us. However, your application has not been selected for further consideration at this time."}, want{job: true, status: Rejected, company: "Nimbus Technologies Ltd"}},

	{"own address beats a tracking link", Mail{
		From:    "Peregrine Recruiting <recruiting@jobs.peregrinepay.com>",
		Subject: "Thank you for your interest in Peregrine Pay!",
		Body:    "Hi Justin, Thank you for your interest in a career at Peregrine Pay. Unfortunately, we will not be moving forward with your candidacy at this time.\nhttps://tracking.icims.com/f/a/aS81H~~/AAIB5hA~/h8Kv1W"}, want{job: true, status: Rejected, company: "Peregrine Pay"}},

	{"hiring system sender names the company", Mail{
		From:    `"Workday at Orbit Global" <orbit@myworkday.com>`,
		Subject: "Thank you for your interest in Apprentice - Data Quality",
		Body:    "Hi Justin Joseph, Thank you for expressing an interest in working at Orbit Global and for completing your application for the position of Apprentice - Data Quality. Your application has not been selected for the next stage."}, want{job: true, status: Rejected, company: "Orbit Global", role: "Apprentice", roleType: "Other"}},

	{"a programme is not the company", Mail{
		From:    "noreply@zephyrstanton.tal.net",
		Subject: "Zephyr Stanton Application Update",
		Body:    "Dear Justin, Thank you very much for applying to the 2026 Technology Summer Analyst Program (Mumbai). Zephyr Stanton and its affiliates will not be proceeding with your application."}, want{job: true, status: Rejected, company: "Zephyr Stanton"}},

	{"hiring system name is not the company", Mail{
		From:    "MyNextHire System <no_reply@email.mynexthire.com>",
		Subject: "Thanks for Trying at Fernway! Keep Building",
		Body:    "Hi Justin Joseph, Thank you for taking the time to apply and interview with us at Fernway. After careful consideration, we have decided to move forward with other candidates."}, want{job: true, status: Rejected, company: "Fernway"}},

	{"interview prep newsletter is not an interview", Mail{
		From:    "Sam Lee <sam@datalemur.com>",
		Subject: "Stop ignoring this other type of interview",
		Body:    "I see this interview mistake way too often. Hiring managers for Data Analyst roles ask about it in every technical interview."}, want{}},

	{"job alert's offer is an ad", Mail{
		From:    "Indeed <alert@indeed.com>",
		Subject: "Kestrel Analytics is hiring for CONSULTANT + 20 new fresher jobs",
		Body:    "Indeed Job Alert 20 new fresher vacancies\nSummer Research Intern - Hastus Power - get an offer letter in 30 days\nhttps://in.indeed.com/jobs?q=fresher"}, want{alert: true}},

	{"job site's newsletter", Mail{
		From:    "Talent500 Team <info@talent500.co>",
		Subject: "Talent500 Insider: AI Showdown this Holiday Season",
		Body:    "Talent500 newsletter\nHey, welcome to Talent500 Insider! Take the online assessment to get matched faster. Discover GCC roles at industry leaders like Orbit Global and more. You applied to 3 jobs this month."}, want{alert: true}},

	{"review site about a company you applied to", Mail{
		From:    "AmbitionBox <no-reply@ambitionbox.com>",
		Subject: "You applied to Fernway - see what employees have to say!",
		Body:    "Hi Justin, You've applied for a job at Fernway on Naukri. Check out reviews, salaries, and interview questions.\n\nFernway\n\nSalaries\n\nData Engineer II"}, want{alert: true}},

	{"job site's company guide", Mail{
		From:    "Glassdoor <noreply@glassdoor.com>",
		Subject: "Nimbus: What You Need to Know",
		Body:    "See Salaries, Interviews, and Benefits at Nimbus. Learn more about the companies you applied to.\nDeveloper Associate at Nimbus\nBengaluru"}, want{alert: true}},

	{"hiring system's sender name with a department", Mail{
		From:    "Quokka People Services <quokka@myworkday.com>",
		Subject: "Your application for Senior QA Analyst at Quokka",
		Body:    "Hello Justin, Thank you for expressing interest in Quokka and the Senior QA Analyst position you applied for. We've decided to move forward with other applicants."}, want{job: true, status: Rejected, company: "Quokka", role: "Senior QA Analyst", roleType: "QA"}},

	{"test platform mailing for a company in lower case", Mail{
		From:    "quokka-recruiting <no-reply@panpowered.com>",
		Subject: "NEXT STEPS: Quokka Software Development Engineer Online Assessment",
		Body:    "Hello Future Builder! Thank you for your interest in Software Development Engineering full-time opportunities at Quokka! Please complete the Online Assessment within 5 days."}, want{job: true, status: Assessment, company: "Quokka"}},

	{"vague timeline line is not a role", Mail{
		From:    "Orbitly Talent <talent@orbitly.example>",
		Subject: "Application received",
		Body:    "Thank you for applying to Orbitly. We have received your application. Timelines for review vary by role and location."}, want{job: true, status: Applied, company: "Orbitly"}},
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

func TestCleanRole(t *testing.T) {
	for in, want := range map[string]string{
		"Position Cloud Engineering Specialist Req 61490":           "Cloud Engineering Specialist",
		"Forward Deployed Engineer job":                             "Forward Deployed Engineer",
		"role of Application Solution Engineer":                     "Application Solution Engineer",
		"Data Engineer- 6months":                                    "Data Engineer",
		"Backend Developer - 26017692":                              "Backend Developer",
		"SDE II (R12345)":                                           "SDE II",
		"Platform Engineer (Remote)":                                "Platform Engineer",
		"Software Engineer II":                                      "Software Engineer II",
		"Software Development Engineering full-time opportunitie s": "Software Development Engineering",
		"Fernway\n\nSoftware Development Engineer":                  "Software Development Engineer",
		"4411023 External Graduate":                                 "External Graduate",
		"Orbit Job Software Engineer":                               "Software Engineer",
	} {
		if got := cleanRole(in); got != want {
			t.Errorf("cleanRole(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestNotARole(t *testing.T) {
	for _, s := range []string{"technical issues contact Chakra Support", "click here to log in"} {
		if LooksLikeRole(s) {
			t.Errorf("%q should not be a role", s)
		}
	}
	for _, s := range []string{"Apprentice", "Intern", "Graduate Engineer Trainee"} {
		if !LooksLikeRole(s) && !LooksLikeRole(s+" Engineer") {
			t.Errorf("%q should still be a role", s)
		}
	}
}

func TestSummarize(t *testing.T) {
	m := Mail{
		From:    "Nimbus Labs <no-reply@us.greenhouse-mail.io>",
		Subject: "Interview invitation - Backend Engineer",
		Body: `Hi Justin,

Thanks for your time so far. We would like to invite you to a technical interview for the Backend Engineer position on Monday, 22 December 2026 at 3:00 PM IST on Google Meet.

Best regards,
Nimbus Labs Recruiting`,
		Date: received,
	}
	r := Classify(m)
	s := Summarize(r, m.Subject, m.Body)
	if !strings.HasPrefix(s.Headline, "Interview for Backend Engineer at Nimbus Labs") {
		t.Errorf("headline = %q", s.Headline)
	}
	if !strings.Contains(s.Gist, "technical interview") {
		t.Errorf("gist = %q", s.Gist)
	}
	n := Summarize(Result{}, "Re: Fwd: Your weekly digest", "Hello there,\n\nHere is the news this week about many things.")
	if n.Headline != "Your weekly digest" {
		t.Errorf("non-job headline = %q", n.Headline)
	}
}

func TestRoleCandidates(t *testing.T) {
	got := RoleCandidates("Your application to Orbitly", "Thank you for applying. We are reviewing applications for Senior Backend Engineer and Data Platform Engineer roles. Our Hiring Manager will reach out.")
	if len(got) < 2 || got[0] != "Senior Backend Engineer" {
		t.Fatalf("candidates = %q", got)
	}
	for _, c := range got {
		if strings.Contains(strings.ToLower(c), "hiring manager") {
			t.Errorf("junk candidate %q", c)
		}
	}
}

// A note in brackets after a sender's name is not part of the company's name.
func TestSenderNameNote(t *testing.T) {
	for in, want := range map[string]string{
		"Kestrel Human Resources (Do Not Reply)": "Kestrel",
		"Nimbus Careers (via Greenhouse)":        "Nimbus",
		"Orbit Global":                           "Orbit Global",
	} {
		if got := fromSenderName(in); got != want {
			t.Errorf("fromSenderName(%q) = %q, want %q", in, got, want)
		}
	}
}
