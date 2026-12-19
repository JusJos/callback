package classify

import "strings"

// A sender domain that sends for many companies: a hiring system, a job site, a test platform.
type shared struct {
	Name   string
	Kind   string // "ats", "portal", "assessment", "scheduler"
	Source string // where you applied, for job sites: "LinkedIn"
}

var sharedDomains = map[string]shared{
	// hiring systems: the company is in the link or the sender name
	"greenhouse.io":       {"Greenhouse", "ats", ""},
	"greenhouse-mail.io":  {"Greenhouse", "ats", ""},
	"lever.co":            {"Lever", "ats", ""},
	"myworkday.com":       {"Workday", "ats", ""},
	"myworkdayjobs.com":   {"Workday", "ats", ""},
	"workday.com":         {"Workday", "ats", ""},
	"ashbyhq.com":         {"Ashby", "ats", ""},
	"smartrecruiters.com": {"SmartRecruiters", "ats", ""},
	"icims.com":           {"iCIMS", "ats", ""},
	"workable.com":        {"Workable", "ats", ""},
	"workablemail.com":    {"Workable", "ats", ""},
	"bamboohr.com":        {"BambooHR", "ats", ""},
	"recruitee.com":       {"Recruitee", "ats", ""},
	"teamtailor.com":      {"Teamtailor", "ats", ""},
	"teamtailor-mail.com": {"Teamtailor", "ats", ""},
	"darwinbox.in":        {"Darwinbox", "ats", ""},
	"darwinbox.com":       {"Darwinbox", "ats", ""},
	"keka.com":            {"Keka", "ats", ""},
	"zohorecruit.com":     {"Zoho Recruit", "ats", ""},
	"zohorecruit.in":      {"Zoho Recruit", "ats", ""},
	"successfactors.com":  {"SuccessFactors", "ats", ""},
	"successfactors.eu":   {"SuccessFactors", "ats", ""},
	"taleo.net":           {"Taleo", "ats", ""},
	"jobvite.com":         {"Jobvite", "ats", ""},
	"breezy.hr":           {"Breezy", "ats", ""},
	"applytojob.com":      {"JazzHR", "ats", ""},
	"jazzhr.com":          {"JazzHR", "ats", ""},
	"pinpointhq.com":      {"Pinpoint", "ats", ""},
	"personio.de":         {"Personio", "ats", ""},
	"personio.com":        {"Personio", "ats", ""},
	"freshteam.com":       {"Freshteam", "ats", ""},
	"phenompeople.com":    {"Phenom", "ats", ""},
	"avature.net":         {"Avature", "ats", ""},
	"eightfold.ai":        {"Eightfold", "ats", ""},
	"oraclecloud.com":     {"Oracle Recruiting", "ats", ""},
	"oracle.com":          {"Oracle Recruiting", "ats", ""}, // Oracle's hiring system mails for many companies from oracle.com
	"taleo.com":           {"Taleo", "ats", ""},
	"ultipro.com":         {"UKG", "ats", ""},
	"ukg.com":             {"UKG", "ats", ""},
	"paradox.ai":          {"Paradox", "ats", ""},
	"beamery.com":         {"Beamery", "ats", ""},
	"zwayam.com":          {"Zwayam", "ats", ""},
	"springrecruit.com":   {"Spring Recruit", "ats", ""},
	"recruitcrm.io":       {"Recruit CRM", "ats", ""},
	"gem.com":             {"Gem", "ats", ""},
	"hirequotient.com":    {"HireQuotient", "ats", ""},
	"mynexthire.com":      {"MyNextHire", "ats", ""},
	"ripplehire.com":      {"RippleHire", "ats", ""},
	"dreamoffers.co":      {"RippleHire", "ats", ""}, // RippleHire's offer letters
	"csod.com":            {"Cornerstone OnDemand", "ats", ""},
	"tal.net":             {"Oleeo", "ats", ""},      // acme.tal.net
	"panpowered.com":      {"PanPowered", "ats", ""}, // "acme-recruiting <no-reply@panpowered.com>"
	// job sites: where you applied
	"linkedin.com":       {"LinkedIn", "portal", "LinkedIn"},
	"naukri.com":         {"Naukri", "portal", "Naukri"},
	"indeed.com":         {"Indeed", "portal", "Indeed"},
	"indeedemail.com":    {"Indeed", "portal", "Indeed"},
	"instahyre.com":      {"Instahyre", "portal", "Instahyre"},
	"wellfound.com":      {"Wellfound", "portal", "Wellfound"},
	"angel.co":           {"Wellfound", "portal", "Wellfound"},
	"cutshort.io":        {"Cutshort", "portal", "Cutshort"},
	"hirist.tech":        {"Hirist", "portal", "Hirist"},
	"hirist.com":         {"Hirist", "portal", "Hirist"},
	"iimjobs.com":        {"iimjobs", "portal", "iimjobs"},
	"foundit.in":         {"Foundit", "portal", "Foundit"},
	"monsterindia.com":   {"Foundit", "portal", "Foundit"},
	"glassdoor.com":      {"Glassdoor", "portal", "Glassdoor"},
	"glassdoor.co.in":    {"Glassdoor", "portal", "Glassdoor"},
	"apna.co":            {"apna", "portal", "apna"},
	"internshala.com":    {"Internshala", "portal", "Internshala"},
	"unstop.com":         {"Unstop", "portal", "Unstop"},
	"workatastartup.com": {"Work at a Startup", "portal", "Work at a Startup"},
	"ycombinator.com":    {"Work at a Startup", "portal", "Work at a Startup"},
	"uplers.com":         {"Uplers", "portal", "Uplers"},
	"turing.com":         {"Turing", "portal", "Turing"},
	"hired.com":          {"Hired", "portal", "Hired"},
	"otta.com":           {"Welcome to the Jungle", "portal", "Welcome to the Jungle"},
	"shine.com":          {"Shine", "portal", "Shine"},
	"bayt.com":           {"Bayt", "portal", "Bayt"},
	"timesjobs.com":      {"TimesJobs", "portal", "TimesJobs"},
	"freshersworld.com":  {"Freshersworld", "portal", "Freshersworld"},
	"workindia.in":       {"WorkIndia", "portal", "WorkIndia"},
	"monster.com":        {"Monster", "portal", "Monster"},
	"ziprecruiter.com":   {"ZipRecruiter", "portal", "ZipRecruiter"},
	"talent500.co":       {"Talent500", "portal", "Talent500"},
	"weekday.works":      {"Weekday", "portal", "Weekday"},
	"hirect.in":          {"Hirect", "portal", "Hirect"},
	"ambitionbox.com":    {"AmbitionBox", "portal", "AmbitionBox"}, // reviews and salaries of companies you applied to
	// tests and scheduling: say what stage you are at, never which company
	"hackerrank.com":        {"HackerRank", "assessment", ""},
	"hackerrankforwork.com": {"HackerRank", "assessment", ""},
	"codility.com":          {"Codility", "assessment", ""},
	"codesignal.com":        {"CodeSignal", "assessment", ""},
	"hackerearth.com":       {"HackerEarth", "assessment", ""},
	"mettl.com":             {"Mercer Mettl", "assessment", ""},
	"testgorilla.com":       {"TestGorilla", "assessment", ""},
	"imocha.io":             {"iMocha", "assessment", ""},
	"karat.io":              {"Karat", "scheduler", ""},
	"karat.com":             {"Karat", "scheduler", ""},
	"calendly.com":          {"Calendly", "scheduler", ""},
	"goodtime.io":           {"GoodTime", "scheduler", ""},
}

// Personal mail: the sender's domain says nothing about the company.
var freeMail = map[string]bool{
	"gmail.com": true, "googlemail.com": true, "yahoo.com": true, "yahoo.co.in": true, "ymail.com": true,
	"outlook.com": true, "hotmail.com": true, "live.com": true, "msn.com": true, "icloud.com": true, "me.com": true,
	"proton.me": true, "protonmail.com": true, "rediffmail.com": true, "zohomail.com": true, "zohomail.in": true,
	"aol.com": true, "gmx.com": true, "mail.com": true,
}

// Made-up sender domains hiring systems put on no-reply mail ("Amex_Recruiting@invalidemail.com"): many companies
// share them, so the domain says nothing about the company, but the sender name still does.
var placeholderMail = map[string]bool{
	"invalidemail.com": true, "invalid.com": true, "noemail.com": true, "example.com": true, "donotreply.com": true,
	"no-reply.com": true, "noreply.com": true,
}

// Short names people and mails use for a company, to the name it goes by, so both land on one company.
var companyAlias = map[string]string{
	"amex": "American Express", "axp": "American Express", "american express company": "American Express",
	"jpmc": "JPMorgan Chase", "jp morgan": "JPMorgan Chase", "j.p. morgan": "JPMorgan Chase", "jpmorgan": "JPMorgan Chase",
	"jpmorgan chase & co": "JPMorgan Chase", "jp morgan chase": "JPMorgan Chase",
	"bofa": "Bank of America", "tcs": "Tata Consultancy Services", "infy": "Infosys", "p&g": "Procter & Gamble",
	"facebook": "Meta", "meta platforms": "Meta", "hpe": "Hewlett Packard Enterprise",
}

// Canonical: the name a company goes by, for a short name ("Amex" is American Express).
func Canonical(name string) string {
	if full, ok := companyAlias[strings.ToLower(strings.TrimSpace(name))]; ok {
		return full
	}
	return name
}

// Two-part public suffixes, so mail.acme.co.in is acme.co.in.
var twoPartSuffix = map[string]bool{
	"co.in": true, "co.uk": true, "com.au": true, "ac.in": true, "org.in": true, "net.in": true, "gov.in": true,
	"co.jp": true, "com.sg": true, "com.br": true, "co.nz": true, "org.uk": true, "com.mx": true, "co.za": true,
}

// Registrable domain: the part a company owns. "us.greenhouse-mail.io" → "greenhouse-mail.io".
func baseDomain(host string) string {
	host = strings.TrimSuffix(strings.ToLower(strings.TrimSpace(host)), ".")
	parts := strings.Split(host, ".")
	if len(parts) <= 2 {
		return host
	}
	if twoPartSuffix[strings.Join(parts[len(parts)-2:], ".")] {
		return strings.Join(parts[len(parts)-3:], ".")
	}
	return strings.Join(parts[len(parts)-2:], ".")
}

// Words that are never a company name on their own.
var notCompany = map[string]bool{
	"we": true, "our": true, "your": true, "you": true, "us": true, "the": true, "this": true, "that": true,
	"team": true, "hiring": true, "recruiting": true, "recruitment": true, "talent": true, "careers": true,
	"career": true, "jobs": true, "job": true, "hr": true, "no-reply": true, "noreply": true, "notifications": true,
	"notification": true, "do not reply": true, "donotreply": true, "candidate": true, "applicant": true,
	"application": true, "position": true, "role": true, "it": true, "them": true, "people": true, "info": true,
	"mail": true, "support": true, "admin": true, "the team": true, "a": true, "an": true, "my": true,
}

// A role or a kind of hire, never who is hiring: "your application to FRESHER", "interest in Apprentice".
// (They can be roles, so only company names are checked against these.)
var hireKind = map[string]bool{
	"human resources": true, "fresher": true, "freshers": true, "apprentice": true, "apprentices": true,
	"intern": true, "interns": true, "internship": true, "trainee": true, "trainees": true, "graduate": true,
	"graduates": true, "campus": true, "tracking": true, "experienced": true, "lateral": true,
}

// A sender that writes to many people about jobs in general: digests, newsletters, community posts.
func alertName(name string) bool {
	low := strings.ToLower(name)
	for _, w := range []string{"community", "newsletter", "digest", "insider", "weekly", "daily", "job alert"} {
		if strings.Contains(low, w) {
			return true
		}
	}
	return false
}

// Words a role name usually has; a captured phrase without one is checked harder.
var jobWords = []string{
	"engineer", "developer", "sde", "swe", "programmer", "analyst", "scientist", "architect", "manager", "intern",
	"associate", "consultant", "designer", "lead", "specialist", "administrator", "devops", "sre", "qa", "tester",
	"sdet", "product", "data", "backend", "back-end", "frontend", "front-end", "full stack", "fullstack",
	"full-stack", "mobile", "android", "ios", "cloud", "security", "staff", "principal", "director", "head of",
	"officer", "executive", "trainee", "graduate", "member of technical staff", "mts", "technician", "researcher",
	"deployed", "solutions", "support", "ml", "ai", "platform", "infrastructure", "software", "web", "java",
	"python", "golang", "c++", "react", "node", "salesforce", "sap", "embedded", "firmware", "game", "writer",
	"recruiter", "coordinator", "partner", "representative", "advocate", "operations", "marketing", "sales",
}

func hasJobWord(s string) bool {
	s = " " + strings.ToLower(s) + " "
	for _, w := range jobWords {
		if strings.Contains(s, " "+w+" ") || strings.Contains(s, " "+w+",") || strings.Contains(s, " "+w+"/") ||
			strings.Contains(s, "("+w) || strings.Contains(s, " "+w+")") || strings.Contains(s, "-"+w+" ") ||
			(len(w) > 4 && strings.Contains(s, w)) {
			return true
		}
	}
	return false
}

// BaseDomain is the registrable part of a host: careers.acme.co.in → acme.co.in.
func BaseDomain(host string) string { return baseDomain(strings.ToLower(strings.TrimSpace(host))) }

// FreeMail says whether a domain is a personal mail service (gmail.com and the like): its senders are people.
func FreeMail(domain string) bool { return freeMail[strings.ToLower(domain)] }

// Addresses that send alerts and ads, not news about an application you made.
func alertHost(host, addr string) bool {
	for _, w := range []string{"jobalert", "jobsalert", "jobalerts", "alerts.", "alert.", "match.", "minis.", "newsletter",
		"digest", "marketing", "promo", "news.", "community."} {
		if strings.Contains(host+".", w) {
			return true
		}
	}
	local := addr
	if at := strings.Index(addr, "@"); at >= 0 {
		local = addr[:at]
	}
	for _, w := range []string{"jobalert", "jobsalert", "job-alert", "alert", "newsletter", "digest", "marketing", "news"} {
		if strings.Contains(local, w) {
			return true
		}
	}
	return false
}
