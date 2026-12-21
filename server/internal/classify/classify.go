// Package classify reads one job mail: is it about a job application, what stage it says you are at, which
// company and role it is about, and when an interview is. Rules only, so it is free, fast and explainable;
// what the rules can't tell, the app asks you once (and the store remembers the answer).
package classify

import (
	"net/mail"
	"regexp"
	"strings"
	"time"
)

type Status string

const (
	None       Status = ""
	Applied    Status = "applied"
	Assessment Status = "assessment"
	Interview  Status = "interview"
	Offer      Status = "offer"
	Rejected   Status = "rejected"
	Update     Status = "update" // about your application but moves nothing: "we're reviewing", "next steps soon"
)

// Rank: a mail that says two things counts as the furthest one. Rejected and Offer end an application.
func (s Status) Rank() int {
	switch s {
	case Applied:
		return 1
	case Assessment:
		return 2
	case Interview:
		return 3
	case Offer:
		return 4
	case Rejected:
		return 5
	}
	return 0
}

type Mail struct {
	ID        string    `json:"id"`
	ThreadID  string    `json:"thread_id"`
	From      string    `json:"from"`
	Subject   string    `json:"subject"`
	Body      string    `json:"body"`
	Date      time.Time `json:"date"`
	HasInvite bool      `json:"has_invite"` // a calendar invite is attached: it is on the calendar already
}

type Result struct {
	Job          bool   `json:"job"`
	Alert        bool   `json:"alert,omitempty"` // a job alert or newsletter, not an application
	Status       Status `json:"status"`
	Company      string `json:"company,omitempty"`
	CompanyFrom  string `json:"company_from,omitempty"` // ats, text, sender, domain
	Domain       string `json:"domain,omitempty"`       // the company's own domain, when it mailed you itself
	ATS          string `json:"ats,omitempty"`
	Slug         string `json:"slug,omitempty"` // the company's id on that hiring system ("acme" in jobs.lever.co/acme)
	Role         string `json:"role,omitempty"`
	RoleType     string `json:"role_type,omitempty"`
	JobID        string `json:"job_id,omitempty"`
	Source       string `json:"source,omitempty"` // where you applied: LinkedIn, Naukri, Company site
	SenderAddr   string `json:"sender_addr"`
	SenderName   string `json:"sender_name,omitempty"`
	SenderDomain string `json:"sender_domain"`
	SharedSender bool   `json:"shared_sender"`   // this address mails for many companies: never learn it as one
	Yours        bool   `json:"yours,omitempty"` // it speaks of your own application: "your application was sent to", "you applied for"
	Interview    *Slot  `json:"interview,omitempty"`
	Why          string `json:"why,omitempty"` // the phrase that decided the status
}

type Slot struct {
	Start time.Time `json:"start"`
	End   time.Time `json:"end"`
	Exact bool      `json:"exact"` // a date and a time were both found
}

var (
	rejectPhrases = []string{
		"not fully align", "may not align", "do not align with", "does not align with", "doesn't align with",
		"not align with the requirements", "not closely align", "not the best match", "not a strong match",
		"regret to inform", "not to move forward", "not be moving forward", "not moving forward with your",
		"won't be moving forward", "will not be moving forward", "decided to move forward with other",
		"move forward with other candidates", "moving forward with other candidates", "pursue other candidates",
		"decided to pursue", "proceed with other candidates", "not been selected", "were not selected",
		"not selected for", "have not been shortlisted", "not been shortlisted", "position has been filled",
		"role has been filled", "no longer considering", "not be progressing", "won't be progressing",
		"not progress your application", "not be taking your application", "unable to offer you",
		"not able to offer you", "will not be proceeding", "not proceed with your application",
		"decided not to proceed", "application was not successful", "application has been unsuccessful",
		"application was unsuccessful", "were unsuccessful", "have decided to go with", "decided to go with another",
		"more closely match", "more closely matches", "better match our", "not the right fit", "not a fit at this time",
		"not a match at this time", "not an exact match", "not be considered further", "will not be considered",
		"closed your application", "your application has been closed", "decided to close", "not selected to move",
		"other applicants whose", "candidates whose experience", "we will keep your resume on file",
		"keep your resume on file", "keep your profile on file", "keep your details on file",
	}
	unfortunately = regexp.MustCompile(`unfortunately[^.!?]{0,200}?\b(not|won't|unable|other candidates|decided|regret|filled|pursue|another candidate|no longer)\b`)
	offerPhrases  = []string{
		"pleased to offer you", "happy to offer you", "delighted to offer you", "excited to offer you",
		"thrilled to offer you", "extend an offer", "extend you an offer", "extending an offer", "extending you an offer",
		"offer of employment", "offer letter", "employment offer", "verbal offer", "formal offer", "your offer",
		"accept the offer", "accept our offer",
	}
	congratsOffer   = regexp.MustCompile(`congratulations[^.!?]{0,120}?offer`)
	interviewPhrase = []string{
		"schedule an interview", "schedule a call", "schedule your interview", "schedule the interview",
		"interview invitation", "invite you to an interview", "invite you to interview", "invite you for an interview",
		"invitation to interview", "invite you for a", "would like to interview you", "like to invite you",
		"phone screen", "phone interview", "video interview", "technical interview", "virtual interview",
		"onsite interview", "on-site interview", "in-person interview", "final round", "next round", "first round",
		"second round", "third round", "round of interview", "interview round", "interview with", "interview is scheduled",
		"interview has been scheduled", "interview scheduled", "interview confirmation", "interview details",
		"interview on", "interview at", "share your availability", "your availability", "book a time", "pick a time",
		"select a time", "choose a time", "time slot", "calendar invite", "meeting link", "join the interview",
		"recruiter call", "recruiter screen", "intro call", "introductory call", "screening call", "hr round",
		"hr discussion", "managerial round", "panel interview", "coding interview", "system design interview",
	}
	interviewLinks = []string{"calendly.com", "goodtime.io", "meet.google.com", "zoom.us/j", "teams.microsoft.com/l/meetup", "karat.io", "karat.com", "webex.com/meet"}
	assessPhrases  = []string{
		"online assessment", "coding assessment", "technical assessment", "assessment link", "complete the assessment",
		"complete an assessment", "complete this assessment", "complete the following assessment", "take-home",
		"take home", "coding challenge", "coding test", "coding round", "online test", "aptitude test",
		"technical test", "programming test", "skills test", "skill assessment", "test link", "assignment",
		"take the test", "start the test", "start your test", "attempt the test", "hackerrank test", "codility test",
		"hackerrank assessment", "codesignal assessment", "hackerearth assessment", "mettl assessment", "invited to take",
	}
	assessLinks = []string{"hackerrank.com/test", "hr.gs/", "app.codility.com", "codility.com/test", "codesignal.com/test",
		"app.codesignal.com", "hackerearth.com/challenges", "assessment.hackerearth.com", "tests.mettl.com", "mettl.com/test",
		"app.testgorilla.com", "testgorilla.com/test", "imocha.io/test", "coderbyte.com/sl"}
	appliedPhrase = []string{
		"thank you for applying", "thanks for applying", "thank you for your application", "thanks for your application",
		"thank you for submitting", "thanks for submitting", "application received", "received your application",
		"application has been received", "application was received", "application has been submitted",
		"application was submitted", "application is submitted", "successfully applied", "successfully submitted",
		"your application was sent", "application sent", "application confirmation", "confirming your application",
		"submitted your application", "you applied", "you have applied", "you've applied", "we got your application",
		"application is in", "application submitted", "submitted successfully", "has been submitted",
		"for applying to", "for applying for", "for your interest in", "time to apply for", "taking the time to apply",
	}
	// "we got it and we're looking at it": an acknowledgment, still just applied, not a reply
	ackPhrase = []string{
		"under review", "being reviewed", "will be reviewed", "reviewing your application", "review your application",
		"reviewing your profile", "review your profile", "still reviewing", "currently reviewing", "in process",
		"will be in touch", "we'll be in touch", "will get back to you", "will reach out to you", "will contact you if",
		"if your profile matches", "if your skills match", "if your qualifications match", "if there is a match",
	}
	updatePhrase = []string{
		"next steps", "next step", "shortlisted", "move forward with your application", "moving forward with your application",
		"move forward with your candidacy", "moving forward with your candidacy", "application status",
		"status of your application", "update on your application", "update regarding your application",
		"on hold", "following up on your application", "follow up on your application",
		"regarding your application", "about your application",
	}
	alertPhrases = []string{
		// practice sites: "Join the contest and get ready for interview prep"
		"interview prep", "mock interview", "coding contest", "weekly contest", "biweekly contest", "join contest",
		"leetcode contest", "coding challenge today",
		"job alert", "jobs you may be interested in", "recommended jobs", "recommended for you", "new jobs for you",
		"jobs matching", "jobs for you", "jobs based on your", "is hiring", "are hiring", "people also viewed",
		"top job picks", "new job openings", "jobs near you", "your job search", "similar jobs", "apply to these",
		"saved job", "job recommendations", "who viewed your profile", "weekly digest",
		"employee reviews", "company reviews", "salary insights", "more fresher jobs", "more jobs", "new jobs",
		"jobs and your next steps", "'s post", "your profile was viewed", "people are viewing", "trending jobs",
		"jobs in your area", "apply now", "unsubscribe from job alerts", "manage alerts", "job matches",
	}
	// Loans, cards, banks: their "applications" and "declined" aren't about jobs.
	financeWords = []string{
		"loan", "loans", "emi", "credit card", "credit limit", "credit facility", "kyc", "disbursal", "disbursed",
		"disbursement", "nbfc", "cibil", "credit score", "repayment", "lender", "instant cash", "salary advance",
		"mobile banking", "net banking", "internet banking", "transaction", "debit card", "upi", "account balance",
		"fixed deposit", "mutual fund", "demat", "insurance", "mortgage", "credit line", "cashback", "rupay",
	}
	financeSender = []string{"paisa", "fincorp", "finance", "finserv", "loan", "loans", "credit", "bank", "capital",
		"money", "cash", "lending", "insurance", "cards", "card", "wallet", "pay later", "salary on time"}
	// Courses, bootcamps and webinars "confirm your application" too.
	// edtech senders that dress course ads as "your application" or even a rejection
	learnSender = []string{"codingninjas", "careercamp", "upgrad", "simplilearn", "scaler", "greatlearning", "coursera",
		"udemy", "edureka", "intellipaat", "guvi", "geeksforgeeks", "unacademy", "skillshare", "masaischool", "almabetter",
		"datalemur", "interviewquery", "neetcode", "algoexpert", "educative", "interviewbit", "takeuforward", "bytebytego",
		"newtonschool", "courses.", "edu.", "learn."}
	learnWords = []string{"bootcamp", "course", "courses", "webinar", "masterclass", "upskill", "upskilling", "workshop",
		"job-ready", "job ready", "placement assistance", "placement guarantee",
		"certification", "live class", "free class", "batch starts", "enrol", "enroll", "enrolment", "enrollment",
		"admission", "semester", "scholarship", "syllabus", "curriculum", "learn how"}
	// Sign-ups and accounts.
	accountWords = []string{"verify your email", "verification code", "one-time password", "one time password", "otp",
		"reset your password", "password reset", "confirm your email", "activate your account", "free trial",
		"create your account", "create your oracle cloud account", "your subscription", "invoice", "order confirmed"}
	// What says a mail is about a job you applied for, not an ad: the words of hiring and a job title.
	hiringWords = []string{"position", "role", "job", "candidate", "candidacy", "hiring", "recruiter", "recruiting",
		"recruitment", "interview", "resume", "cv", "vacancy", "job opening", "requisition", "hiring manager",
		"talent acquisition", "offer letter", "joining date", "assessment"}
	titleWords = []string{"engineer", "engineering", "developer", "analyst", "scientist", "architect", "designer",
		"consultant", "specialist", "intern", "internship", "manager", "programmer", "sde", "swe", "sre", "devops",
		"administrator", "associate", "tester", "sdet", "researcher", "trainee", "fresher", "graduate"}
	// A job site's mail is about you only if it says so; otherwise it's an alert or an ad.
	ownApplication = []string{"your application", "you applied", "you've applied", "you have applied",
		"application was sent", "application has been sent", "application was viewed", "applied to", "applied for",
		"application to", "application for", "applied on"}
	// a job or review site writing about a company you applied to, not about your application
	insightPhrases = []string{"see what employees", "what employees have to say", "what you need to know",
		"learn more about the companies you applied", "check out reviews, salaries", "see salaries, interviews"}
	jobContext = []string{
		"position", "role", "job", "candidate", "candidacy", "hiring", "recruit", "career", "opening", "resume",
		"cv", "talent", "vacancy", "interview", "employment", "opportunity", "applying", "applied", "application",
		"engineer", "developer", "intern", "assessment", "offer",
	}
	notJobContext = []string{
		"loan", "credit card", "visa application", "passport", "insurance", "admission", "enrol", "scholarship",
		"apartment", "rental", "mortgage", "account opening", "kyc", "credit limit", "pan card", "university",
		"college", "semester", "mutual fund", "demat",
		// court cases and creditor claims: "the Court Application", "next steps", a Zoom townhall
		"creditor", "creditors", "affidavit", "insolvency", "liquidator", "liquidation", "bankruptcy", "high court",
		"court application", "scheme manager", "proof of debt", "litigation", "class action", "shareholder", "shareholders",
		"income tax", "tax refund", "itr",
	}
)

// A job site's subject about your own application, with nothing in the mail but where it came from.
var siteUpdate = regexp.MustCompile(`^(your application to) .+ at .+$|^(your application was viewed by) .+$`)

// Version of the rules. Mails read by older rules are read again when it goes up.
const Version = 10

// Classify one mail. Never fails: a mail it can't place comes back with Job false.
func Classify(m Mail) Result { return classify(m, false) }

// AsJob reads a mail you said is about a job: the company, role and stage it can find, even when the rules alone
// would have left it out.
func AsJob(m Mail) Result { return classify(m, true) }

func classify(m Mail, force bool) Result {
	var r Result
	r.SenderName, r.SenderAddr = parseFrom(m.From)
	if at := strings.LastIndex(r.SenderAddr, "@"); at >= 0 {
		r.SenderDomain = baseDomain(r.SenderAddr[at+1:])
	}
	sh, isShared := sharedDomains[r.SenderDomain]
	r.SharedSender = isShared || freeMail[r.SenderDomain] || placeholderMail[r.SenderDomain]
	if isShared {
		if sh.Kind == "ats" {
			r.ATS = sh.Name
		}
		r.Source = sh.Source
	}

	body := cleanBody(m.Body)
	subject := strings.TrimSpace(m.Subject)
	text := flat(subject + "\n" + body)
	links := strings.ToLower(strings.Join(reURL.FindAllString(body, -1), " "))

	// Stage: the furthest the mail says, counting only what it says happened, not what might ("if shortlisted,
	// we will schedule an interview" is in half of all "thanks for applying" mails).
	ack := false
	if p := hit(text, rejectPhrases); p != "" {
		r.Status, r.Why = Rejected, p
	} else if s := unfortunately.FindString(text); s != "" {
		r.Status, r.Why = Rejected, short(s)
	} else if p := hit(text, offerPhrases); p != "" {
		r.Status, r.Why = Offer, p
	} else if s := congratsOffer.FindString(text); s != "" && !conditional(text, strings.Index(text, s)) {
		r.Status, r.Why = Offer, short(s)
	} else if p := hit(text, interviewPhrase); p != "" {
		r.Status, r.Why = Interview, p
	} else if p := firstIn(links, interviewLinks); p != "" || (isShared && sh.Kind == "scheduler") {
		r.Status, r.Why = Interview, p
	} else if p := hit(text, assessPhrases); p != "" {
		r.Status, r.Why = Assessment, p
	} else if p := firstIn(links, assessLinks); p != "" || (isShared && sh.Kind == "assessment") {
		r.Status, r.Why = Assessment, p
	} else if p := firstIn(text, appliedPhrase); p != "" { // "thank you for applying" is never a maybe
		r.Status, r.Why = Applied, p
	} else if p := firstIn(text, ackPhrase); p != "" {
		r.Status, r.Why, ack = Applied, p, true
	} else if p := hit(text, updatePhrase); p != "" {
		r.Status, r.Why = Update, p
	} else if m := siteUpdate.FindStringSubmatch(strings.ToLower(subject)); m != nil && isShared && sh.Kind == "portal" {
		// "Your application to Backend Engineer at Acme" and "Your application was viewed by Acme": the job site
		// passes on word from the company; when it says nothing more, that is an update
		r.Status, r.Why = Update, m[1]+m[2]
	}

	done := func(r Result) Result {
		if !force {
			return r
		}
		if r.Status == None {
			r.Status = Update
		}
		r.Alert, r.Job = false, true
		details(&r, m, subject, body, links)
		return r
	}
	portal := isShared && sh.Kind == "portal"
	mine := anyWord(text, ownApplication) != ""
	r.Yours = mine
	// A job alert is not an application, unless it also clearly says something happened to one.
	strong := r.Status == Rejected || r.Status == Offer || (r.Status == Applied && !ack && !strings.HasPrefix(r.Why, "for "))
	if portal && !mine {
		strong = false // a job site's "offer letter in 30 days" is an ad; it only reports what happened to yours
	}
	// a newsletter, whoever sends it: "Acme Insider: ...", a body that opens with "Acme newsletter"
	opening := text
	if len(opening) > 200 {
		opening = opening[:200]
	}
	newsletter := alertName(r.SenderName) || strings.Contains(opening, "newsletter") ||
		containsAny(strings.ToLower(subject), []string{"newsletter", "digest", "insider", "community"})
	if newsletter && !(strong && mine) {
		r.Alert, r.Status, r.Why = true, None, ""
		return done(r)
	}
	if portal && containsAny(text, insightPhrases) && r.Status != Rejected && r.Status != Offer && r.Status != Interview {
		r.Alert, r.Status, r.Why = true, None, ""
		return done(r)
	}
	if containsAny(text, alertPhrases) && !strong {
		r.Alert, r.Status, r.Why = true, None, ""
		return done(r)
	}
	if r.Status == None {
		return done(r)
	}
	host := ""
	if at := strings.LastIndex(r.SenderAddr, "@"); at >= 0 {
		host = r.SenderAddr[at+1:]
	}
	// Alert senders (jobalert.indeed.com, jobsalert.shine.com, match.indeed.com, minis.naukri.com) send ads that
	// say "shortlisted" and "next steps"; a company's own alert address counts if the mail is about your application.
	if alertHost(host, r.SenderAddr) && !strong && (portal || !mine) {
		r.Alert, r.Status, r.Why = true, None, ""
		return done(r)
	}
	// A job site mails about your own application ("your application was sent to Acme"), or it's an ad.
	if portal && !mine && !strong {
		r.Alert, r.Status, r.Why = true, None, ""
		return done(r)
	}
	// Loans, cards, courses, sign-ups and visas have "applications" too. Hiring words and a job title, a hiring
	// system or a careers sender outweigh them: a bank or a school hiring is still hiring.
	lowHost := strings.ToLower(host)
	// interview-prep and course sites write about interviews and hiring all day; only your own application counts
	if containsAny(lowHost, learnSender) && !mine {
		r.Status, r.Why = None, ""
		return done(r)
	}
	hiringSender := containsAny(strings.ToLower(r.SenderName), []string{"careers", "hiring", "talent", "recruit", "jobs", "people team"})
	hiring := anyWord(text, hiringWords) != ""
	// a job site naming the company you applied to ("sent to Acme Housing Finance") is hiring, whatever the name says
	evidence := hiringSender || isShared && sh.Kind != "portal" && sh.Kind != "" && hiring ||
		hiring && anyWord(text, titleWords) != "" || portal && siteCompany(&r, subject) != ""
	if !evidence && (anyWord(text, financeWords) != "" || anyWord(strings.ToLower(r.SenderName), financeSender) != "" ||
		containsAny(lowHost, financeSender) || containsAny(lowHost, learnSender) ||
		anyWord(text, learnWords) != "" || anyWord(text, accountWords) != "" || anyWord(text, notJobContext) != "") {
		r.Status, r.Why = None, ""
		return done(r)
	}
	// "Your application status is available" with not one word about a job, a hiring system or a careers sender:
	// loans and sign-ups say that too. "Thank you for applying" is enough on its own.
	if (r.Status == Applied || r.Status == Update) && !evidence && !hiring && anyWord(text, titleWords) == "" &&
		!(isShared && sh.Kind != "") && !strings.Contains(r.Why, "applying") && !strings.Contains(r.Why, "application was sent") {
		r.Status, r.Why = None, ""
		return done(r)
	}
	jobish := isShared && sh.Kind != "" || anyWord(text, jobContext) != ""
	if !jobish {
		r.Status, r.Why = None, ""
		return done(r)
	}
	// "Thank you for your interest in" alone is too weak without a hiring system or job words next to it.
	if r.Status == Applied && strings.HasPrefix(r.Why, "for ") && !isShared && !containsAny(text, []string{"position", "role", "application", "applied"}) {
		r.Status, r.Why = None, ""
		return done(r)
	}
	r.Job = true
	details(&r, m, subject, body, links)
	return r
}

// Company, role, job id, where you applied, and the interview time.
func details(r *Result, m Mail, subject, body, links string) {
	text := flat(subject + "\n" + body)
	findCompany(r, subject, body, links)
	r.Company = Canonical(r.Company)
	findRole(r, subject, body)
	r.RoleType = RoleType(r.Role)
	r.JobID = findJobID(subject + "\n" + body)
	if r.Source == "" {
		r.Source = findSource(text, *r)
	}
	if r.Status == Interview {
		r.Interview = findSlot(subject+"\n"+body, m.Date)
	}
}

// Words that make the rest of a sentence a maybe: "if selected, ...", "we will reach out to schedule ...".
var maybeMarkers = []string{
	"if", "should you", "should your", "should we", "should there", "once you", "once we", "once the", "whether",
	"will reach out", "will contact", "will be in touch", "will get in touch", "will notify", "will let you know",
	"will be contacted", "may reach out", "may contact", "may be contacted", "might", "in case",
	"shortlisted candidates", "selected candidates", "successful candidates", "candidates who", "only shortlisted",
	"typically", "usually", "process includes", "process consists", "our process", "process may", "may include",
	"will include", "steps include", "can expect", "in the event", "unless",
	// what will be sent later isn't here yet: "you will receive a coding assessment"
	"will receive", "will be sent", "will send", "will share", "you'll receive", "you'll get", "shortly receive",
	"in the coming days",
}

// And after it: "we will schedule an interview if your profile matches".
var maybeAfter = []string{"if", "should your", "should you", "in case", "provided", "subject to", "unless"}

// Is the phrase at i inside a sentence that only says what might happen?
func conditional(text string, i int) bool {
	start := strings.LastIndexAny(text[:i], ".!?;\n") + 1
	end := strings.IndexAny(text[i:], ".!?;\n")
	if end < 0 {
		end = len(text) - i
	}
	before, after := " "+text[start:i]+" ", " "+text[i:i+end]+" "
	for _, m := range maybeMarkers {
		if strings.Contains(before, " "+m+" ") || strings.Contains(before, " "+m+",") {
			return true
		}
	}
	for _, m := range maybeAfter {
		if strings.Contains(after, " "+m+" ") {
			return true
		}
	}
	return false
}

// The first phrase that occurs at least once as a plain statement.
func hit(text string, phrases []string) string {
	for _, p := range phrases {
		for from := 0; ; {
			i := strings.Index(text[from:], p)
			if i < 0 {
				break
			}
			if !conditional(text, from+i) {
				return p
			}
			from += i + len(p)
		}
	}
	return ""
}

func firstIn(s string, needles []string) string {
	for _, n := range needles {
		if strings.Contains(s, n) {
			return n
		}
	}
	return ""
}

func short(s string) string {
	if r := []rune(s); len(r) > 60 {
		return string(r[:60]) + "…"
	}
	return s
}

func parseFrom(from string) (name, addr string) {
	if a, err := mail.ParseAddress(from); err == nil {
		return strings.Trim(strings.TrimSpace(a.Name), `"'`), strings.ToLower(a.Address)
	}
	from = strings.TrimSpace(from)
	if i, j := strings.LastIndex(from, "<"), strings.LastIndex(from, ">"); i >= 0 && j > i {
		return strings.Trim(strings.TrimSpace(from[:i]), `"'`), strings.ToLower(strings.TrimSpace(from[i+1 : j]))
	}
	return "", strings.ToLower(from)
}

func findSource(text string, r Result) string {
	for _, s := range []struct{ phrase, source string }{
		{"via linkedin", "LinkedIn"}, {"on linkedin", "LinkedIn"}, {"through linkedin", "LinkedIn"},
		{"via naukri", "Naukri"}, {"on naukri", "Naukri"}, {"through naukri", "Naukri"},
		{"via indeed", "Indeed"}, {"on indeed", "Indeed"}, {"via instahyre", "Instahyre"},
		{"via wellfound", "Wellfound"}, {"referral", "Referral"}, {"referred by", "Referral"},
	} {
		if strings.Contains(text, s.phrase) {
			return s.source
		}
	}
	if r.ATS != "" || (r.Domain != "" && !r.SharedSender) {
		return "Company site"
	}
	return ""
}

var reJobID = []*regexp.Regexp{
	regexp.MustCompile(`(?i)\b(?:job|req|requisition|position|reference|ref)\.?\s*(?:id|#|no\.?|number|code)\s*[:#-]?\s*([A-Z0-9][A-Z0-9_-]{2,24})\b`),
	regexp.MustCompile(`\b(JR-?\d{4,9}|R-?\d{5,9}|REQ-?\d{3,9})\b`),
}

func findJobID(s string) string {
	for _, re := range reJobID {
		if m := re.FindStringSubmatch(s); m != nil {
			id := strings.ToUpper(m[1])
			if strings.ContainsAny(id, "0123456789") {
				return id
			}
		}
	}
	return ""
}
