package classify

import (
	"sort"
	"strings"
)

// GmailQueries are what the collector searches Gmail for: the hiring tools' senders, then job words in subjects,
// then the sentences company mails use. The collector adds "after:" itself and drops repeats across them, and
// the classifier decides what each mail really is, so these can afford to catch a little too much.
func GmailQueries() []string {
	var from []string
	for d, sh := range sharedDomains {
		switch {
		case d == "linkedin.com":
			from = append(from, "jobs-noreply@linkedin.com")
		case sh.Kind == "ats", sh.Kind == "assessment", sh.Kind == "scheduler", sh.Kind == "portal":
			from = append(from, d)
		}
	}
	sort.Strings(from)
	return []string{
		"from:(" + strings.Join(from, " OR ") + ") -from:me",
		`subject:(application OR applying OR applied OR interview OR assessment OR candidacy OR shortlisted OR ` +
			`"next steps" OR "your interest" OR "offer letter") -category:promotions -from:me`,
		`("thank you for applying" OR "thanks for applying" OR "received your application" OR "your application for" OR ` +
			`"regret to inform" OR "not to move forward" OR "other candidates" OR "pleased to offer") -category:promotions -from:me`,
	}
}
