package classify

import (
	"regexp"
	"sort"
	"strings"
)

// Summary of one mail for the timeline: a headline that says what happened, and the one sentence of the mail
// that says it best. Both come from the mail itself, so nothing is made up.
type Summary struct {
	Headline string `json:"headline"`
	Gist     string `json:"gist"`
}

func Summarize(r Result, subject, body string) Summary {
	return Summary{Headline: headline(r, subject), Gist: gist(r, body)}
}

func headline(r Result, subject string) string {
	role := r.Role
	at := ""
	if r.Company != "" {
		at = " at " + r.Company
	}
	of := func(pre, fallback string) string {
		if role != "" {
			return pre + role + at
		}
		return fallback + at
	}
	switch r.Status {
	case Applied:
		return of("Applied for ", "Application received")
	case Assessment:
		return of("Assessment for ", "Assessment to take")
	case Interview:
		if r.Interview != nil {
			return of("Interview for ", "Interview") + " · " + slotText(r.Interview)
		}
		return of("Interview for ", "Interview invite")
	case Offer:
		return of("Offer for ", "Offer")
	case Rejected:
		return of("Not moving ahead with ", "Not moving ahead")
	case Update:
		return of("Update on ", "Update on your application")
	}
	s := strings.TrimSpace(reSubjectPrefix.ReplaceAllString(subject, ""))
	if s == "" {
		return "(no subject)"
	}
	return clip(s, 120)
}

var reSubjectPrefix = regexp.MustCompile(`^(?i:(?:re|fwd?|fw)\s*:\s*)+`)

func slotText(s *Slot) string {
	t := s.Start.In(defaultZone)
	if !s.Exact {
		return t.Format("Mon 2 Jan")
	}
	return t.Format("Mon 2 Jan, 3:04 PM")
}

var (
	reSentence = regexp.MustCompile(`[^.!?\n]+[.!?]*`)
	reHasDate  = regexp.MustCompile(`(?i)\b(?:\d{1,2}(?::\d{2})?\s*(?:am|pm)|mon(?:day)?|tue(?:sday)?|wed(?:nesday)?|thu(?:rsday)?|fri(?:day)?|sat(?:urday)?|sun(?:day)?|tomorrow|deadline|by \d|within \d+ (?:days|hours))\b`)
	boiler     = []string{"unsubscribe", "privacy", "all rights reserved", "©", "view in browser", "do not reply",
		"don't reply", "this email was sent", "this is an automated", "auto-generated", "you are receiving",
		"you received this", "manage your", "preferences", "terms of", "copyright", "follow us", "download the app",
		"get the app", "click here", "if you have any questions", "feel free to", "best regards", "kind regards",
		"warm regards", "regards", "sincerely", "cheers", "thanks,", "thank you,", "the team", "team at"}
	statusWords = map[Status][]string{
		Applied:    {"received your application", "application has been received", "application was sent", "applied", "submitted", "thank you for applying", "thanks for applying"},
		Assessment: {"assessment", "test", "challenge", "assignment", "coding", "complete", "deadline", "hackerrank", "codility", "online"},
		Interview:  {"interview", "schedule", "call", "meet", "slot", "round", "zoom", "google meet", "teams", "available"},
		Offer:      {"offer", "congratulations", "pleased to", "delighted", "compensation", "joining"},
		Rejected:   {"unfortunately", "not to move forward", "other candidates", "not be moving", "decided", "regret", "not selected"},
		Update:     {"reviewing", "under review", "update", "next steps", "status", "shortlisted", "progress"},
	}
)

// The sentence that says the most: the phrase that decided the stage, a date or time, the role.
func gist(r Result, body string) string {
	text := cleanBody(body)
	text = reURL.ReplaceAllString(text, "")
	why := strings.ToLower(r.Why)
	type cand struct {
		s     string
		score int
		at    int
	}
	var best *cand
	for i, raw := range reSentence.FindAllString(text, 60) {
		s := strings.Join(strings.Fields(raw), " ")
		low := strings.ToLower(s)
		n := len(strings.Fields(s))
		if n < 4 || n > 60 || strings.HasPrefix(low, "hi ") || strings.HasPrefix(low, "hello") ||
			strings.HasPrefix(low, "dear ") || strings.HasPrefix(low, "hey ") || containsAny(low, boiler) {
			continue
		}
		score := 0
		if why != "" && strings.Contains(low, why) {
			score += 10
		}
		for _, w := range statusWords[r.Status] {
			if strings.Contains(low, w) {
				score += 3
			}
		}
		if r.Status == Interview || r.Status == Assessment {
			if reHasDate.MatchString(s) {
				score += 3
			}
		}
		if r.Role != "" && strings.Contains(low, strings.ToLower(r.Role)) {
			score += 2
		}
		if r.Company != "" && strings.Contains(low, strings.ToLower(r.Company)) {
			score++
		}
		if strings.HasPrefix(low, "thank you for your interest") || strings.HasPrefix(low, "we appreciate") {
			score -= 2
		}
		score -= i / 8 // earlier lines say the news; footers come last
		if best == nil || score > best.score {
			best = &cand{s, score, i}
		}
	}
	if best == nil {
		return Snippet(body, 200)
	}
	return clip(best.s, 220)
}

func clip(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	cut := string(r[:n])
	if i := strings.LastIndex(cut, " "); i > n/2 {
		cut = cut[:i]
	}
	return strings.TrimRight(cut, " ,;:-") + "…"
}

// A title: up to five capitalised words that end in what the job is ("Senior Backend Engineer", "SDE II",
// "Forward Deployed Engineer", "Data Analyst Intern").
var (
	headNouns = `(?:Engineer|Developer|Analyst|Scientist|Architect|Designer|Consultant|Specialist|Intern|Manager|` +
		`Programmer|Administrator|Associate|Tester|SDET|SDE|SWE|SRE|Researcher|Trainee|Lead|Officer|Executive|` +
		`Representative|Strategist|Coordinator|Advocate|Technician|Staff|Partner|Writer|Recruiter)`
	reTitle = regexp.MustCompile(`\b((?:(?:[A-Z][A-Za-z+#./&-]*|[A-Z]{2,}|of|and|&|\(|\))\s+){0,5}` + headNouns +
		`(?:\s+(?:I{1,3}|IV|V|[1-5]|L[1-7]|Intern|Trainee))?)\b`)
)

// RoleCandidates: what the mail might call the job, best first. For the "which role?" question, so you tap
// one instead of typing.
func RoleCandidates(subject, body string) []string {
	var r Result
	seen := map[string]bool{}
	type scored struct {
		s     string
		score int
		order int
	}
	var out []scored
	add := func(s string, score int) {
		s = cleanRole(s)
		k := strings.ToLower(s)
		if seen[k] || !okRole(s, &r, false) || len(strings.Fields(s)) > 7 {
			return
		}
		for _, bad := range []string{"team", "the ", "our ", "dear", "hiring manager", "recruiting", "talent", "regards"} {
			if strings.HasPrefix(k, bad) || k == strings.TrimSpace(bad) {
				return
			}
		}
		seen[k] = true
		out = append(out, scored{s, score, len(out)})
	}
	b := cleanBody(body)
	if len(b) > 6000 {
		b = b[:6000]
	}
	var found Result
	findRole(&found, subject, b)
	if found.Role != "" {
		add(found.Role, 10)
	}
	for _, src := range []struct {
		s     string
		bonus int
	}{{subject, 3}, {b, 0}} {
		for _, res := range [][]*regexp.Regexp{roleStrong, roleWeak} {
			for _, re := range res {
				for _, m := range re.FindAllStringSubmatch(src.s, 6) {
					add(lastSegment(m[1]), 5+src.bonus)
				}
			}
		}
		for _, m := range reTitle.FindAllStringSubmatch(src.s, 12) {
			add(strings.Trim(m[1], "() "), 2+src.bonus)
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].score != out[j].score {
			return out[i].score > out[j].score
		}
		return out[i].order < out[j].order
	})
	var res []string
	for _, c := range out {
		res = append(res, c.s)
		if len(res) == 5 {
			break
		}
	}
	return res
}
