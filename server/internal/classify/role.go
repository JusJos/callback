package classify

import (
	"regexp"
	"strings"
)

const role = `([A-Za-z0-9][A-Za-z0-9 /&,+#().'-]{1,90}?)`

// Strong patterns say "position" or "role" themselves, so whatever they capture is a role.
var roleStrong = []*regexp.Regexp{
	regexp.MustCompile(`(?i:\b(?:position|role|post|job) of\s)` + role + `(?i:\s(?:at|with|in|has|is)\s|[.,!\n(]|$)`),
	regexp.MustCompile(`(?i:\b(?:position|role|job title|title|designation)\s*:\s*)` + role + `(?:\s*\n|\s*$|\s*[|,]|\s+(?i:at|with|location)\b)`),
}

// Weak patterns need the captured text to look like a job title.
var roleWeak = []*regexp.Regexp{
	regexp.MustCompile(`(?i:\b(?:for|to) (?:the |our |an? |this )?)` + role + `(?i:\s(?:position|role|opening|vacancy|internship|opportunity|req|requisition)\b)`),
	regexp.MustCompile(`(?i:\bapplication (?:for|to) (?:the |our |an? )?)` + role + `(?i:\s(?:at|with|in)\s|[.,!\n(]|\s-\s|$)`),
	regexp.MustCompile(`(?i:\bapplied (?:for|to) (?:the |our |an? )?)` + role + `(?i:\s(?:at|with|in)\s|[.,!\n(]|$)`),
	regexp.MustCompile(`(?i:\binterview for (?:the |our |an? )?)` + role + `(?i:\s(?:at|with|in)\s|[.,!\n(]|$)`),
	regexp.MustCompile(`(?i:\bassessment for (?:the |our |an? )?)` + role + `(?i:\s(?:at|with|in)\s|[.,!\n(]|$)`),
	regexp.MustCompile(`(?i:\boffer for (?:the |our |an? )?)` + role + `(?i:\s(?:at|with|in)\s|[.,!\n(]|$)`),
}

// Subject lines: "Application received: Backend Engineer", "Backend Engineer - Application", "Backend Engineer at Acme".
var (
	subjRoleAfter  = regexp.MustCompile(`^(?:(?i:re|fwd?):\s*)*(?i:(?:your )?(?:job )?application(?: received| submitted| update| status| confirmation)?|thank you for applying|thanks for applying|interview(?: invitation| request)?|assessment)\s*[|:-]\s*` + role + `\s*$`)
	subjRoleBefore = regexp.MustCompile(`^(?:(?i:re|fwd?):\s*)*` + role + `\s*[|:-]\s*(?i:application|your application|thank you|interview|assessment)`)
)

var (
	rolePrefix = regexp.MustCompile(`(?i)^(?:(?:the|a|an|our)\s+)?(?:(?:position|role|post|job|opening|vacancy)\s+(?:of|for)\s+(?:the\s+|an?\s+)?|position\s*[:-]?\s+|role\s*[:-]\s*|job\s+title\s*[:-]?\s*)`)
	// "Req 61490", "- 26017692", "(R12345)", "#4411", "JR10012306"
	roleID = regexp.MustCompile(`(?i)\s*[-:#(|]*\s*(?:(?:req(?:uisition)?|job\s*id|id|ref(?:erence)?|code)\s*[.#:]?\s*)?[a-z]{0,3}-?\d{3,}\)?\s*$`)
	// "- 6 months", "(6months)", "(Remote)", "- Bengaluru (Hybrid)"
	roleTail = regexp.MustCompile(`(?i)\s*[-,(|]*\s*(?:\d+\s*(?:months?|mos?|weeks?|yrs?|years?)|remote|hybrid|on-?site|in-?office|full[- ]time|part[- ]time|contract|bengaluru|bangalore|hyderabad|pune|chennai|mumbai|delhi|ncr|gurgaon|gurugram|noida|kolkata|ahmedabad|india)\)?\s*$`)
	// "4411023 External Graduate", "JR-104412 Data Engineer"
	roleIDLead = regexp.MustCompile(`^(?:[A-Za-z]{0,3}-?)?\d{5,}\s*[-:|]?\s+`)
	// "Orbit Job Software Engineer": the company and "Job" before the title
	roleJobLead = regexp.MustCompile(`^(?:[A-Z][\w&.'-]*\s+){1,2}Job\s+`)
	roleWord    = regexp.MustCompile(`(?i)\s+(?:job|jobs|opening|openings|position|positions|role|roles|vacancy|vacancies|opportunit\w*(?:\s[a-z])?|posting)$`)
)

func cleanRole(s string) string {
	// "Fernway\n\nSoftware Development Engineer": a title on its own line, between the company and the place
	if strings.ContainsAny(s, "\r\n") {
		pick := ""
		for _, l := range strings.FieldsFunc(s, func(c rune) bool { return c == '\n' || c == '\r' }) {
			if l = strings.TrimSpace(l); l != "" && (pick == "" || hasJobWord(l)) {
				pick = l
			}
		}
		s = pick
	}
	s = strings.TrimSpace(s)
	s = rolePrefix.ReplaceAllString(s, "")
	s = roleIDLead.ReplaceAllString(s, "")
	if t := roleJobLead.ReplaceAllString(s, ""); t != s && hasJobWord(t) {
		s = t
	}
	for _, cut := range []string{" at ", " with ", " - ", " | ", " in our ", " and we", " and will", " and our", " and are",
		" and is ", " and would", " and has ", " and have ", " and look", " which ", " that ", " has been", " was ", ". "} {
		if i := strings.Index(s, cut); i > 0 {
			s = s[:i]
		}
	}
	s = strings.TrimRight(s, " .,:;-|(")
	for i := 0; i < 3; i++ { // "Data Engineer - 6 months (Remote) - 4411" peels one end at a time
		t := roleWord.ReplaceAllString(roleTail.ReplaceAllString(roleID.ReplaceAllString(s, ""), ""), "")
		t = strings.TrimRight(t, " .,:;-|(")
		if t == s || t == "" {
			break
		}
		s = t
	}
	for _, pre := range []string{"the ", "The ", "our ", "Our ", "a ", "an ", "A ", "An "} {
		s = strings.TrimPrefix(s, pre)
	}
	if strings.Count(s, "(") != strings.Count(s, ")") {
		if i := strings.LastIndex(s, "("); i > 0 {
			s = strings.TrimSpace(s[:i])
		}
	}
	return s
}

// The words after the last "for the", "to", "as a": where a sentence names the job.
func lastSegment(s string) string {
	best := -1
	cut := 0
	for _, sep := range []string{" for the ", " for our ", " for an ", " for a ", " for ", " to the ", " to our ",
		" to ", " as an ", " as a ", " as ", " in the "} {
		if i := strings.LastIndex(s, sep); i > best {
			best, cut = i, i+len(sep)
		}
	}
	if best < 0 {
		return s
	}
	return s[cut:]
}

func okRole(s string, r *Result, strong bool) bool {
	if l := len([]rune(s)); l < 2 || l > 90 || len(strings.Fields(s)) > 10 {
		return false
	}
	low := strings.ToLower(s)
	if notCompany[low] || (r.Company != "" && NameKey(s) == NameKey(r.Company)) {
		return false
	}
	// whole phrases that are never a role, and words that aren't one alone ("Application Solution Developer" is)
	for _, bad := range []string{"your application", "this position", "this role", "the position", "our team", "we ",
		"following", "below", "above", "next step", "an interview", "application for", "application to",
		"application status", "application has", "application was", "interest in"} {
		if low == strings.TrimSpace(bad) || strings.HasPrefix(low, bad+" ") || strings.HasPrefix(low, bad) && strings.HasSuffix(bad, " ") {
			return false
		}
	}
	switch low {
	case "application", "interest", "you", "role", "position", "job":
		return false
	}
	// "For technical issues contact Chakra Support"
	for _, w := range []string{"contact", "support", "technical issue", "click", "unsubscribe", "log in", "login"} {
		if strings.Contains(low, w) {
			return false
		}
	}
	if strings.HasPrefix(low, "applying") || strings.HasPrefix(low, "considering") || strings.HasPrefix(low, "this") ||
		strings.HasPrefix(low, "your ") || strings.HasPrefix(low, "our ") || strings.Contains(" "+low+" ", " your ") ||
		strings.Contains(" "+low+" ", " my ") || strings.Contains(" "+low+" ", " you ") {
		return false
	}
	return strong || hasJobWord(s)
}

var siteRole = regexp.MustCompile(`(?i)^your application to (.+) at .+$`)

func findRole(r *Result, subject, body string) {
	head := body
	if len(head) > 4000 {
		head = head[:4000]
	}
	try := func(res []*regexp.Regexp, strong bool, srcs ...string) bool {
		for _, src := range srcs {
			for _, re := range res {
				for _, m := range re.FindAllStringSubmatch(src, 4) {
					// a lazy capture from the first "for" can swallow "taking the time to apply for the X": X is the role
					for _, c := range []string{cleanRole(lastSegment(m[1])), cleanRole(m[1])} {
						if okRole(c, r, strong) {
							r.Role = c
							return true
						}
					}
				}
			}
		}
		return false
	}
	// a job site's "Your application to <role> at <company>": all of it is the role ("… Engineer in Test")
	if m := siteRole.FindStringSubmatch(strings.TrimSpace(subject)); m != nil && siteCompany(r, subject) != "" {
		if c := strings.Join(strings.Fields(m[1]), " "); okRole(c, r, true) {
			r.Role = c
			return
		}
	}
	if try([]*regexp.Regexp{subjRoleAfter, subjRoleBefore}, false, subject) {
		return
	}
	if try(roleStrong, true, subject, head) || try(roleWeak, false, subject, head) {
		return
	}
	// LinkedIn: the role is the line above "Acme · Bengaluru", "Acme (YC S22) · Bengaluru", or "acme" on a line
	// of its own
	if r.Company != "" {
		re := regexp.MustCompile(`(?m)^\s*([^\n]{3,90}?)\s*\n\s*(?i:` + regexp.QuoteMeta(r.Company) + `)(?:\s*\([^()\n]*\))?(?:\s*[·•|-]|[ \t]*\n)`)
		if m := re.FindStringSubmatch(head); m != nil {
			if c := cleanRole(m[1]); okRole(c, r, false) {
				r.Role = c
				return
			}
		}
		// "Backend Engineer at Acme" in the subject
		re = regexp.MustCompile(`^(?:(?i:re|fwd?):\s*)*` + role + `\s(?i:at|@)\s` + regexp.QuoteMeta(r.Company) + `\b`)
		if m := re.FindStringSubmatch(subject); m != nil {
			if c := cleanRole(m[1]); okRole(c, r, false) {
				r.Role = c
			}
		}
	}
}

// What kind of job a title is, for the stats. First match wins, so the specific kinds come first.
var roleKinds = []struct {
	kind  string
	words []string
}{
	{"FDE", []string{"forward deployed", "forward-deployed", " fde"}},
	{"Solutions", []string{"solutions engineer", "solution engineer", "solutions architect", "solution architect",
		"sales engineer", "customer engineer", "implementation", "technical consultant", "solutions consultant",
		"customer success engineer", "integration engineer", "solution developer", "pre-sales", "presales"}},
	{"ML / AI", []string{"machine learning", " ml ", "ml engineer", "ai engineer", " ai ", "data scientist",
		"applied scientist", "research scientist", "deep learning", "nlp", "computer vision", "llm", "genai", "gen ai"}},
	{"Data", []string{"data engineer", "data analyst", "analytics", "business intelligence", " bi ", "etl",
		"data platform", "big data", "data warehouse"}},
	{"DevOps / Infra", []string{"devops", " sre", "site reliability", "platform engineer", "infrastructure",
		"cloud engineer", "systems engineer", "network engineer", "kubernetes", "release engineer"}},
	{"Security", []string{"security", "appsec", "penetration", "soc analyst"}},
	{"Mobile", []string{"android", " ios ", "ios developer", "ios engineer", "mobile", "flutter", "react native"}},
	{"Frontend", []string{"frontend", "front-end", "front end", "ui engineer", "ui developer", "web developer", "react developer"}},
	{"Full stack", []string{"full stack", "fullstack", "full-stack", "mern", "mean stack"}},
	{"Backend", []string{"backend", "back-end", "back end", "server-side", "api engineer", "java developer",
		"golang", "python developer", "node developer", "c++ developer"}},
	{"QA", []string{" qa", "quality", "sdet", "test engineer", "automation tester", "tester"}},
	{"Product", []string{"product manager", "program manager", "project manager", " tpm", "product owner", "scrum master"}},
	{"Design", []string{"designer", "ux", "ui/ux"}},
	{"SDE", []string{"software", "sde", "swe", "developer", "engineer", "programmer", "member of technical staff", "mts", "coder"}},
}

func RoleType(title string) string {
	if strings.TrimSpace(title) == "" {
		return ""
	}
	t := " " + strings.ToLower(title) + " "
	for _, k := range roleKinds {
		for _, w := range k.words {
			if strings.Contains(t, w) {
				return k.kind
			}
		}
	}
	return "Other"
}

// CleanRole tidies a role someone typed or a mail gave: no "Position", no requisition number, no "job" at the end.
func CleanRole(s string) string { return cleanRole(s) }

// LooksLikeRole: could this be a job title?
func LooksLikeRole(s string) bool { return okRole(s, &Result{}, false) }
