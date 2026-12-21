package classify

import (
	"regexp"
	"strings"
)

// The company's id on a hiring system, from the links in the mail.
var atsSlug = []*regexp.Regexp{
	regexp.MustCompile(`(?:boards|job-boards)(?:\.eu)?\.greenhouse\.io/embed/job_app\?for=([a-z0-9_-]+)`),
	regexp.MustCompile(`(?:boards|job-boards)(?:\.eu)?\.greenhouse\.io/([a-z0-9_-]+)`),
	regexp.MustCompile(`jobs\.(?:eu\.)?lever\.co/([a-z0-9_.-]+)`),
	regexp.MustCompile(`//([a-z0-9-]+)\.wd\d+\.myworkdayjobs\.com`),
	regexp.MustCompile(`//([a-z0-9-]+)\.myworkdayjobs\.com`),
	regexp.MustCompile(`wd\d+\.myworkday\.com/(?:wday/[a-z]+/)?([a-z0-9_-]+)`),
	regexp.MustCompile(`jobs\.ashbyhq\.com/([a-z0-9_.%-]+)`),
	regexp.MustCompile(`(?:jobs|careers)\.smartrecruiters\.com/([a-z0-9_-]+)`),
	regexp.MustCompile(`//(?:careers-)?([a-z0-9-]+)\.icims\.com`),
	regexp.MustCompile(`apply\.workable\.com/([a-z0-9_-]+)`),
	regexp.MustCompile(`//([a-z0-9-]+)\.bamboohr\.com`),
	regexp.MustCompile(`//([a-z0-9-]+)\.recruitee\.com`),
	regexp.MustCompile(`//([a-z0-9-]+)\.teamtailor\.com`),
	regexp.MustCompile(`//([a-z0-9-]+)\.darwinbox\.(?:in|com)`),
	regexp.MustCompile(`//([a-z0-9-]+)\.keka\.com`),
	regexp.MustCompile(`//([a-z0-9-]+)\.zohorecruit\.(?:com|in)`),
	regexp.MustCompile(`//([a-z0-9-]+)\.taleo\.net`),
	regexp.MustCompile(`jobs\.jobvite\.com/([a-z0-9_-]+)`),
	regexp.MustCompile(`//([a-z0-9-]+)\.breezy\.hr`),
	regexp.MustCompile(`//([a-z0-9-]+)\.applytojob\.com`),
	regexp.MustCompile(`//([a-z0-9-]+)\.pinpointhq\.com`),
	regexp.MustCompile(`//([a-z0-9-]+)\.jobs\.personio\.(?:de|com)`),
	regexp.MustCompile(`//([a-z0-9-]+)\.freshteam\.com`),
}

// Sub-domains and paths that are the hiring system itself, not a company.
var notSlug = map[string]bool{
	"www": true, "app": true, "jobs": true, "careers": true, "mail": true, "email": true, "links": true, "click": true,
	"us": true, "eu": true, "api": true, "apply": true, "hire": true, "boards": true, "job-boards": true, "cdn": true,
	"static": true, "images": true, "link": true, "go": true, "t": true, "track": true, "notifications": true,
	"info": true, "support": true, "help": true, "secure": true, "login": true, "auth": true, "sso": true,
	"embed": true, "my": true, "impl": true, "candidate": true, "candidates": true, "portal": true, "account": true,
	"accounts": true, "unsubscribe": true, "settings": true, "privacy": true, "legal": true, "home": true,
	"wday": true, "recruiting": true, "job_app": true, "e": true, "u": true, "ls": true, "em": true, "url": true,
	"tracking": true, "trk": true, "r": true, "clicks": true, "email-tracking": true, "mailer": true,
}

// Hiring systems that put the company in the sender's own host: zephyrstanton.tal.net.
var hostSlug = []string{".tal.net", ".icims.com"}

var (
	rePhoneish = regexp.MustCompile(`^[\d\s()+./-]+$`)
	// "the 2025 Technology Summer Analyst Program" is something you applied to, not who runs it
	reProgram = regexp.MustCompile(`(?i)\b(?:program|programme|summer analyst|internship|graduate scheme|hiring drive)\b`)
)

// "Acme Recruiting", "Careers at Acme", "Acme via Greenhouse": the company in a sender name.
var (
	senderVia    = regexp.MustCompile(`(?i)^(.+?)\s*[(\[]?\s*via\s+[\w .-]+[)\]]?$`)
	senderFrom   = regexp.MustCompile(`(?i)^[\w.'-]+(?: [\w.'-]+)?\s+(?:from|at|@)\s+(.+)$`)
	senderAt     = regexp.MustCompile(`(?i)^(?:careers|jobs|recruiting|recruitment|talent(?: acquisition)?|hiring(?: team)?|hr|people(?: team)?|the (?:recruiting|hiring|talent) team)\s+(?:at|@|-|\|)\s+(.+)$`)
	senderSuffix = regexp.MustCompile(`(?i)\s*(?:[-|,:]\s*)?(?:global\s+)?(?:talent acquisition(?: team)?|recruiting(?: team)?|recruitment(?: team)?|recruiters?|careers?(?: team)?|hiring(?: team)?|hr(?: team)?|human resources|people(?: team| ops| operations| services)?|talent(?: team)?|jobs|team|notifications?|no-?reply|do not reply|university recruiting|campus recruiting|campus hiring|ta team)$`)
)

// Capitalised words: a company name in running text. Case-sensitive on purpose.
const name = `((?:[A-Z0-9][\w&.'+-]*|[a-z][a-z]*[A-Z][\w&.'+-]*)(?:\s(?:[A-Z0-9&][\w&.'+-]*|of|and|for|de|la|the|&)){0,5})`

var textCompany = []*regexp.Regexp{
	regexp.MustCompile(`(?i:\b(?:positions?|roles?|openings?|jobs?|opportunit(?:y|ies)|vacanc(?:y|ies)|internships?|post)\s(?:here\s)?(?:at|with|in)\s)(?:the\s)?` + name),
	regexp.MustCompile(`(?i:\b(?:applying|applied|application|apply|interest|career)\s(?:to|at|with|in)\s)(?:the\s)?` + name),
	regexp.MustCompile(`(?i:your application (?:was |has been )?(?:sent|submitted) to\s)` + name),
	regexp.MustCompile(name + `(?i:\s(?:has\s)?received your application)`),
	regexp.MustCompile(`(?i:\b(?:careers|jobs|recruiting|talent acquisition|hiring team|recruitment team|talent team)\s(?:at|@)\s)` + name),
	regexp.MustCompile(`(?i:\b(?:the|from)\s)` + name + `(?i:\s(?:recruiting|recruitment|talent acquisition|talent|hiring|people|careers?)\steam)`),
	regexp.MustCompile(`(?i:welcome to\s)` + name + `(?i:(?:'s)?\s(?:candidate|career|careers|talent|job)\s(?:portal|site|community|hub))`),
	regexp.MustCompile(`(?i:\b(?:joining|join)\s)` + name + `(?i:[!.,])`),
	regexp.MustCompile(`(?i:\bteam at\s)` + name),
	regexp.MustCompile(`(?i:\bon behalf of\s)` + name),
	regexp.MustCompile(`(?i:\bwith us at\s)` + name),
	regexp.MustCompile(`(?i:\boffer(?: letter)? from\s)` + name),
	regexp.MustCompile(`(?i:\b(?:engineer|developer|analyst|intern|internship|manager|scientist|sde(?:\s?(?:i{1,3}|\d))?|designer|consultant|architect|lead|associate|trainee)\s(?:at|@)\s)` + name),
}

// "Recruiter call with Acme": often a person ("interview with Priya Raman"), so person-like names are skipped.
var textWith = regexp.MustCompile(`(?i:\b(?:interview|call|chat|conversation|meeting|discussion|screen)\swith\s)` + name)

// Subject lines like "Acme | Application received" or "Interview invitation - Acme".
var (
	subjLead  = regexp.MustCompile(`^(?:(?i:re|fwd?):\s*)*` + name + `\s*[|:-]\s*(?i:application|your application|thank you|thanks|interview|next steps|update|important|offer|assessment)`)
	subjTrail = regexp.MustCompile(`(?i:thank you for applying|thanks for applying|application received|your application|interview(?: invitation| request| schedule)?|assessment|offer(?: letter)?|next steps|update)\s*[|:-]\s*` + name + `\s*$`)
	anyName   = regexp.MustCompile(name)
)

func cleanCompany(s string) string {
	// a name ends at a line break: "Nimbus\nBengaluru" is Nimbus in Bengaluru
	if i := strings.IndexAny(strings.TrimSpace(s), "\r\n"); i > 0 {
		s = strings.TrimSpace(s)[:i]
	}
	s = strings.TrimSpace(s)
	s = strings.TrimRight(s, ".,!:;|-'\" ")
	s = strings.TrimPrefix(s, "the ")
	s = strings.TrimPrefix(s, "The ")
	s = strings.TrimSuffix(s, "'s")
	// cut at words that end a name in running text
	for _, stop := range []string{". ", " for ", " for the", " and we", " and our", " and your", " as ", " to ", " in the ",
		" on ", " via ", " team", " Team", " - ", " | ", " is ", " has ", " we ", " We ", " recruiting", " Recruiting",
		" careers", " Careers", " Talent", " talent", " Hiring", " hiring"} {
		if i := strings.Index(s, stop); i > 0 {
			s = s[:i]
		}
	}
	s = strings.TrimRight(s, ".,!:;|-'\" ")
	if words := strings.Fields(s); len(words) > 5 {
		s = strings.Join(words[:5], " ")
	}
	// a joining word can't end a name: "Zephyr Stanton and" (… and its affiliates)
	for {
		words := strings.Fields(s)
		if len(words) < 2 {
			break
		}
		switch strings.ToLower(words[len(words)-1]) {
		case "and", "of", "for", "de", "la", "the", "&":
			s = strings.Join(words[:len(words)-1], " ")
			continue
		}
		break
	}
	return s
}

func okCompany(s string, r *Result) bool {
	if len([]rune(s)) < 2 || len([]rune(s)) > 60 {
		return false
	}
	low := strings.ToLower(s)
	if notCompany[low] || hireKind[low] || strings.ContainsAny(s, "@/\\<>") || rePhoneish.MatchString(s) || reProgram.MatchString(s) {
		return false
	}
	digits := 0
	for _, c := range s {
		if c >= '0' && c <= '9' {
			digits++
		}
	}
	if digits*2 > len([]rune(s)) {
		return false // "020-66529090", "932"
	}
	for _, sh := range sharedDomains {
		// "MyNextHire System" is the hiring system, not who is hiring
		if strings.EqualFold(sh.Name, s) || (sh.Kind == "ats" && len(sh.Name) >= 5 && strings.Contains(low, strings.ToLower(sh.Name))) {
			return false
		}
	}
	// a role is not a company: "the Software Engineer position at Acme" must not give "Software Engineer"
	if hasJobWord(s) && len(strings.Fields(s)) > 1 && !strings.Contains(low, "technolog") {
		for _, w := range []string{"engineer", "developer", "analyst", "manager", "intern", "scientist", "designer", "consultant"} {
			if strings.Contains(low, w) {
				return false
			}
		}
	}
	first := []rune(s)[0]
	return !(first >= 'a' && first <= 'z') || strings.ContainsAny(s, "ABCDEFGHIJKLMNOPQRSTUVWXYZ")
}

// JunkName says a stored company name is not a company by the rules a mail is read with now ("Tracking",
// "FRESHER", "020-66529090", a hiring system's own name): an older reading made it, and a mail can rename it.
func JunkName(name string) bool { return !okCompany(strings.TrimSpace(name), nil) }

func fromSenderName(n string) string {
	n = strings.TrimSpace(n)
	if n == "" {
		return ""
	}
	if m := senderVia.FindStringSubmatch(n); m != nil {
		n = m[1]
	}
	if m := senderAt.FindStringSubmatch(n); m != nil {
		n = m[1]
	} else if m := senderFrom.FindStringSubmatch(n); m != nil {
		n = m[1]
	}
	// "Acme Human Resources (Do Not Reply)": the note in brackets is not part of the name
	if cut := strings.TrimSpace(reParenTail.ReplaceAllString(n, "")); cut != "" {
		n = cut
	}
	before := n
	for i := 0; i < 3; i++ {
		n = strings.TrimSpace(senderSuffix.ReplaceAllString(n, ""))
	}
	n = strings.Trim(n, " -|,:")
	// "acme-recruiting": a company's hiring address in lower case
	if n != before && n == strings.ToLower(n) && !strings.ContainsAny(n, " .") && len(n) >= 3 {
		n = humanize(n)
	}
	return n
}

// A job site's subject names the company outright, to its end: "your application was sent to Acme", "Your
// application to Backend Engineer at Acme", "Your application was viewed by Acme".
var siteSubject = []*regexp.Regexp{
	regexp.MustCompile(`(?i)\byour application (?:was|has been) (?:sent|submitted) to (.+)$`),
	regexp.MustCompile(`(?i)^your application to .+ at (.+)$`),
	regexp.MustCompile(`(?i)^your application was viewed by (.+)$`),
}

var reParenTail = regexp.MustCompile(`\s*\([^()]*\)\s*$`)

// The company a job site's subject names. A brand it writes in small letters ("sent to quokka") counts here,
// where nothing else could be meant; a note in brackets after it ("Zephyr (YC S22)") is not part of the name.
func siteCompany(r *Result, subject string) string {
	if sh, ok := sharedDomains[r.SenderDomain]; !ok || sh.Kind != "portal" {
		return ""
	}
	subject = strings.TrimSpace(subject)
	for _, re := range siteSubject {
		m := re.FindStringSubmatch(subject)
		if m == nil {
			continue
		}
		c := cleanCompany(reParenTail.ReplaceAllString(m[1], ""))
		if rs := []rune(c); len(rs) > 0 && strings.ToLower(c) == c {
			c = strings.ToUpper(string(rs[0])) + string(rs[1:])
		}
		if okCompany(c, r) {
			return c
		}
		return ""
	}
	return ""
}

// Pick the company from everything the mail offers, best source first. A slug gives the most certain answer
// but the worst spelling ("acme-corp"); when another source names the same company, its spelling is used.
func findCompany(r *Result, subject, body, links string) {
	if c := siteCompany(r, subject); c != "" {
		r.Company, r.CompanyFrom = c, "text"
		return
	}
	type cand struct{ name, from string }
	var cands []cand

	for _, re := range atsSlug {
		for _, m := range re.FindAllStringSubmatch(links, -1) {
			if s := strings.ToLower(m[1]); !notSlug[s] && len(s) >= 2 {
				if r.Slug == "" {
					r.Slug = s
				}
			}
		}
		if r.Slug != "" {
			break
		}
	}
	if r.Slug == "" {
		if at := strings.LastIndex(r.SenderAddr, "@"); at >= 0 {
			host := strings.ToLower(r.SenderAddr[at+1:])
			for _, suf := range hostSlug {
				if label := strings.TrimSuffix(host, suf); label != host && !strings.Contains(label, ".") && !notSlug[label] && len(label) >= 2 {
					r.Slug = label
				}
			}
		}
	}
	atsSender := r.SharedSender && r.ATS != "" // the mail itself came from a hiring system
	if r.Slug != "" && r.ATS == "" {
		r.ATS = "hiring system"
	}

	head := body
	if len(head) > 3000 {
		head = head[:3000]
	}
	if m := subjLead.FindStringSubmatch(subject); m != nil {
		cands = append(cands, cand{cleanCompany(m[1]), "text"})
	}
	if m := subjTrail.FindStringSubmatch(subject); m != nil {
		cands = append(cands, cand{cleanCompany(m[1]), "text"})
	}
	for _, src := range []string{subject, head} {
		for _, re := range textCompany {
			for _, m := range re.FindAllStringSubmatch(src, 3) {
				cands = append(cands, cand{cleanCompany(m[1]), "text"})
			}
		}
		for _, m := range textWith.FindAllStringSubmatch(src, 3) {
			if c := cleanCompany(m[1]); !looksLikePerson(c) {
				cands = append(cands, cand{c, "text"})
			}
		}
	}
	// a personal address (gmail and the like) is a person, whatever the name says
	if sn := fromSenderName(r.SenderName); sn != "" && !freeMail[r.SenderDomain] {
		cands = append(cands, cand{sn, "sender"})
	}
	if !r.SharedSender && r.SenderDomain != "" {
		r.Domain = r.SenderDomain
		label := strings.Split(r.SenderDomain, ".")[0]
		cands = append(cands, cand{humanize(label), "domain"})
	}

	var good []cand
	for _, c := range cands {
		if okCompany(c.name, r) {
			good = append(good, c)
		}
	}

	// Any capitalised words in the mail that spell the given key: "Zephyr Health" for zephyrhealth.com.
	spelled := func(key string) string {
		if len(key) < 3 {
			return ""
		}
		for _, src := range []string{subject, head, r.SenderName} {
			for _, m := range anyName.FindAllString(src, -1) {
				words := strings.Fields(cleanCompany(m))
				for i := range words { // every run of words inside the capitalised phrase
					for j := i + 1; j <= len(words) && j <= i+4; j++ {
						if c := strings.Join(words[i:j], " "); NameKey(c) == key && okCompany(c, r) {
							return c
						}
					}
				}
			}
		}
		return ""
	}

	// the company in a hiring system's sender name: "Workday at Orbit Global", "Nimbus Technologies <...@oracle.com>"
	senderCompany := ""
	if atsSender {
		for _, c := range good {
			if c.from == "sender" && !looksLikePerson(c.name) {
				senderCompany = c.name
				break
			}
		}
	}

	// the hiring-system slug, spelled the way the mail spells it if it does
	bySlug := func() bool {
		if r.Slug == "" {
			return false
		}
		key := NameKey(strings.ReplaceAll(r.Slug, "-", ""))
		for _, c := range good {
			if k := NameKey(c.name); k == key || (len(key) >= 4 && (strings.HasPrefix(k, key) || strings.HasPrefix(key, k)) && len(k) >= 3) {
				r.Company, r.CompanyFrom = c.name, "ats"
				return true
			}
		}
		if c := spelled(key); c != "" {
			r.Company, r.CompanyFrom = c, "ats"
			return true
		}
		if senderCompany != "" { // "orbitg" says less than "Orbit Global"
			r.Company, r.CompanyFrom = senderCompany, "sender"
			return true
		}
		r.Company, r.CompanyFrom = humanize(r.Slug), "ats"
		return true
	}
	// the company's own domain, spelled by the sender name or text when they agree with it
	byDomain := func() bool {
		if r.Domain == "" {
			return false
		}
		key := NameKey(strings.Split(r.Domain, ".")[0])
		for _, c := range good {
			if c.from != "domain" && NameKey(c.name) == key {
				r.Company, r.CompanyFrom = c.name, "domain"
				return true
			}
		}
		// the full name the domain is short for: "Fernway Logistics" from fernway.com
		for _, c := range good {
			if k := NameKey(c.name); c.from != "domain" && len(key) >= 4 && strings.HasPrefix(k, key) && strings.HasPrefix(strings.ToLower(c.name), key) {
				r.Company, r.CompanyFrom = c.name, "domain"
				return true
			}
		}
		if c := spelled(key); c != "" {
			r.Company, r.CompanyFrom = c, "domain"
			return true
		}
		return false
	}
	// a mail from the company's own address beats a link's name ("tracking.icims.com" in Fernway's mail)
	if !r.SharedSender && byDomain() {
		return
	}
	if bySlug() || byDomain() {
		return
	}
	if senderCompany != "" {
		r.Company, r.CompanyFrom = senderCompany, "sender"
		return
	}
	// 3. text, then the sender name, then the bare domain
	for _, from := range []string{"text", "sender", "domain"} {
		for _, c := range good {
			if c.from == from {
				// a recruiter's own name ("Priya Sharma <priya@acme.com>") is not a company: the domain is
				if from == "sender" && looksLikePerson(c.name) {
					continue
				}
				r.Company, r.CompanyFrom = c.name, from
				return
			}
		}
	}
}

// "Priya Sharma": two capitalised words and nothing company-like. Not certain, so it only stops a guess.
func looksLikePerson(n string) bool {
	w := strings.Fields(n)
	if len(w) != 2 {
		return false
	}
	low := strings.ToLower(n)
	for _, k := range []string{"team", "careers", "jobs", "hiring", "recruit", "talent", "hr", "labs", "tech", "inc", "ltd",
		" ai", "hq", "group", "systems", "health", "analytics", "pay", "bank", "solutions", "software", "digital", "data",
		"cloud", "network", "media", "capital", "energy", "foods", "motors", "consult", "services", "global", "india",
		"studio", "games", "security", "finance", "fintech", "logistics", "robotics", "ventures", "partners", "works",
		"industries", "electronics", "pharma", "bio", "retail", "commerce", "markets", "insurance", "airlines", "mobility"} {
		if strings.Contains(low, k) {
			return false
		}
	}
	for _, x := range w {
		r := []rune(x)
		if len(r) < 2 || r[0] < 'A' || r[0] > 'Z' || strings.ToUpper(x) == x {
			return false
		}
	}
	return true
}
