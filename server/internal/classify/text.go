package classify

import (
	"regexp"
	"strings"
	"unicode"
)

var (
	reQuoted     = regexp.MustCompile(`(?m)^\s*>.*$`)
	reWrote      = regexp.MustCompile(`(?i)\n\s*on [^\n]{6,160}wrote:`)
	reOriginal   = regexp.MustCompile(`(?i)\n\s*-{2,}\s*(original message|forwarded message)\s*-{2,}`)
	reSpaces     = regexp.MustCompile(`[ \t\x{00a0}\x{2007}\x{202f}]+`)
	reBlankLines = regexp.MustCompile(`\n{3,}`)
	reURL        = regexp.MustCompile(`https?://[^\s<>()"']+`)
)

// Lines that warn about fake offers mention "offer letter" and "interview" without being either.
var warningWords = []string{"fraud", "scam", "beware", "fake", "never ask", "does not charge", "do not charge",
	"never charge", "will never request", "not charge any", "phishing", "impersonat"}

// The part of a mail that is this message: no quoted replies, no forwarded history, no scam warnings,
// tidy spaces. Links are kept: the hiring system's link names the company.
func cleanBody(body string) string {
	body = strings.ReplaceAll(body, "\r\n", "\n")
	body = strings.Map(func(r rune) rune {
		switch r {
		case '\u2018', '\u2019', '\u201b', '\u2032':
			return '\''
		case '\u201c', '\u201d', '\u2033':
			return '"'
		case '\u2013', '\u2014', '\u2212':
			return '-'
		case '\u200b', '\u200c', '\u200d', '\ufeff':
			return -1
		}
		return r
	}, body)
	if loc := reWrote.FindStringIndex(body); loc != nil && loc[0] > 0 {
		body = body[:loc[0]]
	}
	if loc := reOriginal.FindStringIndex(body); loc != nil && loc[0] > 0 {
		body = body[:loc[0]]
	}
	body = reQuoted.ReplaceAllString(body, "")
	lines := strings.Split(body, "\n")
	kept := lines[:0]
	for _, l := range lines {
		low := strings.ToLower(l)
		warn := false
		for _, w := range warningWords {
			if strings.Contains(low, w) {
				warn = true
				break
			}
		}
		if !warn {
			kept = append(kept, strings.TrimSpace(reSpaces.ReplaceAllString(l, " ")))
		}
	}
	return strings.TrimSpace(reBlankLines.ReplaceAllString(strings.Join(kept, "\n"), "\n\n"))
}

// For phrase matching: lower case, links removed, one space between words.
func flat(s string) string {
	s = reURL.ReplaceAllString(s, " ")
	s = strings.ToLower(s)
	return strings.Join(strings.Fields(s), " ")
}

func containsAny(s string, phrases []string) bool {
	for _, p := range phrases {
		if strings.Contains(s, p) {
			return true
		}
	}
	return false
}

// Snippet: the start of the message, for showing next to a question. Never the whole mail.
func Snippet(body string, n int) string {
	s := strings.Join(strings.Fields(reURL.ReplaceAllString(cleanBody(body), "")), " ")
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	cut := string(r[:n])
	if i := strings.LastIndex(cut, " "); i > n/2 {
		cut = cut[:i]
	}
	return cut + "…"
}

// Key for comparing names: "Acme, Inc." and "acme inc" and "ACME" are all "acme".
func NameKey(s string) string {
	s = strings.ToLower(s)
	for _, suf := range []string{" private limited", " pvt. ltd.", " pvt ltd", " pvt. ltd", " limited", " ltd.", " ltd",
		" inc.", " inc", " llc", " l.l.c.", " corp.", " corp", " corporation", " gmbh", " plc", " co.", " s.a.",
		" technologies pvt"} {
		s = strings.TrimSuffix(strings.TrimSuffix(s, ","), suf)
	}
	var b strings.Builder
	for _, r := range s {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			b.WriteRune(r)
		}
	}
	return b.String()
}

// "acme-corp" → "Acme Corp"; short all-letter slugs ("ibm") are kept as capitals.
func humanize(slug string) string {
	slug = strings.Trim(strings.ToLower(slug), "-_. ")
	for _, suf := range []string{"careers", "career", "jobs", "recruiting", "hiring", "hq"} {
		for _, sep := range []string{"-", "_", ".", ""} {
			if s := strings.TrimSuffix(slug, sep+suf); s != slug && len(s) >= 2 {
				slug = s
			}
		}
	}
	words := strings.FieldsFunc(slug, func(r rune) bool { return r == '-' || r == '_' || r == '.' || r == ' ' })
	if len(words) == 1 && len(words[0]) <= 3 {
		return strings.ToUpper(words[0])
	}
	for i, w := range words {
		if w == "" {
			continue
		}
		r := []rune(w)
		r[0] = unicode.ToUpper(r[0])
		words[i] = string(r)
	}
	return strings.Join(words, " ")
}

// wordAt: is the phrase at s[i:j] a whole word or words, not part of a longer one ("intern" isn't in "internet")?
func wordAt(s string, i, j int) bool {
	return (i == 0 || !wordByte(s[i-1])) && (j >= len(s) || !wordByte(s[j]))
}

func wordByte(b byte) bool {
	return b >= 'a' && b <= 'z' || b >= 'A' && b <= 'Z' || b >= '0' && b <= '9'
}

// hasWord: the phrase occurs in s as whole words.
func hasWord(s, phrase string) bool {
	for from := 0; from < len(s); {
		i := strings.Index(s[from:], phrase)
		if i < 0 {
			return false
		}
		i += from
		if wordAt(s, i, i+len(phrase)) {
			return true
		}
		from = i + 1
	}
	return false
}

// anyWord: the first of the phrases that occurs in s as whole words, or "".
func anyWord(s string, phrases []string) string {
	for _, p := range phrases {
		if hasWord(s, p) {
			return p
		}
	}
	return ""
}
