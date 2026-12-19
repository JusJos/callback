package classify

import (
	"regexp"
	"strconv"
	"strings"
	"time"
)

// IST unless the mail says otherwise.
var defaultZone = time.FixedZone("IST", 5*3600+1800)

var zones = map[string]int{ // minutes east of UTC
	"ist": 330, "utc": 0, "gmt": 0, "bst": 60, "cet": 60, "cest": 120, "eet": 120, "pst": -480, "pdt": -420,
	"mst": -420, "mdt": -360, "cst": -360, "cdt": -300, "est": -300, "edt": -240, "sgt": 480, "jst": 540,
	"aest": 600, "aedt": 660, "gst": 240, "pt": -480, "et": -300, "ct": -360,
}

var months = map[string]time.Month{
	"jan": 1, "feb": 2, "mar": 3, "apr": 4, "may": 5, "jun": 6, "jul": 7, "aug": 8, "sep": 9, "sept": 9, "oct": 10, "nov": 11, "dec": 12,
}

const mon = `(jan(?:uary)?|feb(?:ruary)?|mar(?:ch)?|apr(?:il)?|may|june?|july?|aug(?:ust)?|sep(?:t(?:ember)?)?|oct(?:ober)?|nov(?:ember)?|dec(?:ember)?)\b\.?`

var (
	reDayMonth = regexp.MustCompile(`(?i)\b(\d{1,2})(?:st|nd|rd|th)?\s+(?:of\s+)?` + mon + `,?(?:\s+(\d{4}))?`)
	reMonthDay = regexp.MustCompile(`(?i)\b` + mon + `\s+(\d{1,2})(?:st|nd|rd|th)?(?:,?\s+(\d{4}))?`)
	reISO      = regexp.MustCompile(`\b(\d{4})-(\d{2})-(\d{2})\b`)
	reSlash    = regexp.MustCompile(`\b(\d{1,2})[/.](\d{1,2})[/.](\d{4})\b`)
	reTime     = regexp.MustCompile(`(?i)\b(\d{1,2})(?:[:.](\d{2}))?\s*(a\.?m\.?|p\.?m\.?)|\b([01]?\d|2[0-3]):([0-5]\d)\b`)
	reZone     = regexp.MustCompile(`(?i)^\s*\(?\s*(?:(ist|utc|gmt|bst|cest|cet|eet|pst|pdt|mst|mdt|cst|cdt|est|edt|sgt|jst|aest|aedt|gst|pt|et|ct)\b|(?:gmt|utc)\s*([+-])\s*(\d{1,2})(?::?(\d{2}))?)`)
	reRangeEnd = regexp.MustCompile(`(?i)^\s*(?:-|to|until|till)\s*(\d{1,2})(?:[:.](\d{2}))?\s*(a\.?m\.?|p\.?m\.?)?`)
	reMinutes  = regexp.MustCompile(`(?i)\b(\d{2,3})[ -]?(?:min|mins|minutes)\b`)
)

type dateHit struct {
	at   int // where it ends in the text
	from int
	y    int
	m    time.Month
	d    int
}

// The interview's time: a date and a time near each other, in the next 120 days. Without a time it is not
// exact, and the app asks instead of putting a guess on your calendar.
func findSlot(text string, received time.Time) *Slot {
	if received.IsZero() {
		received = time.Now()
	}
	text = strings.ReplaceAll(text, "\u00a0", " ")
	var dates []dateHit
	add := func(from, to, y int, m time.Month, d int) {
		if m >= 1 && m <= 12 && d >= 1 && d <= 31 {
			dates = append(dates, dateHit{to, from, y, m, d})
		}
	}
	for _, x := range reDayMonth.FindAllStringSubmatchIndex(text, -1) {
		add(x[0], x[1], atoi(sub(text, x, 3)), months[strings.ToLower(sub(text, x, 2)[:3])], atoi(sub(text, x, 1)))
	}
	for _, x := range reMonthDay.FindAllStringSubmatchIndex(text, -1) {
		add(x[0], x[1], atoi(sub(text, x, 3)), months[strings.ToLower(sub(text, x, 1)[:3])], atoi(sub(text, x, 2)))
	}
	for _, x := range reISO.FindAllStringSubmatchIndex(text, -1) {
		add(x[0], x[1], atoi(sub(text, x, 1)), time.Month(atoi(sub(text, x, 2))), atoi(sub(text, x, 3)))
	}
	for _, x := range reSlash.FindAllStringSubmatchIndex(text, -1) { // India writes the day first
		add(x[0], x[1], atoi(sub(text, x, 3)), time.Month(atoi(sub(text, x, 2))), atoi(sub(text, x, 1)))
	}
	if len(dates) == 0 {
		return nil
	}
	recvDay := time.Date(received.Year(), received.Month(), received.Day(), 0, 0, 0, 0, defaultZone)
	var best *Slot
	for _, dh := range dates {
		y := dh.y
		if y == 0 { // no year: the next time that date comes round
			y = received.Year()
			if time.Date(y, dh.m, dh.d, 0, 0, 0, 0, defaultZone).Before(recvDay.AddDate(0, 0, -1)) {
				y++
			}
		}
		day := time.Date(y, dh.m, dh.d, 0, 0, 0, 0, defaultZone)
		if day.Month() != dh.m || day.Before(recvDay.AddDate(0, 0, -1)) || day.After(recvDay.AddDate(0, 0, 120)) {
			continue
		}
		// a time within 80 characters after the date, or 40 before it
		lo, hi := dh.from-40, dh.at+80
		if lo < 0 {
			lo = 0
		}
		if hi > len(text) {
			hi = len(text)
		}
		win := text[lo:hi]
		for _, t := range reTime.FindAllStringSubmatchIndex(win, -1) {
			h, mi, ok := clock(win, t)
			if !ok {
				continue
			}
			rest := win[t[1]:]
			e := reRangeEnd.FindStringSubmatch(rest)
			// the zone follows the start ("3 PM IST - 4 PM") or the end ("3 - 4 PM IST")
			zone, found := zoneAt(rest)
			if !found && e != nil {
				zone, _ = zoneAt(rest[len(e[0]):])
			}
			start := time.Date(y, dh.m, dh.d, h, mi, 0, 0, zone)
			end := start.Add(time.Hour)
			if e != nil {
				eh, em := atoi(e[1]), atoi(e[2])
				switch strings.ToLower(strings.ReplaceAll(e[3], ".", "")) {
				case "pm":
					if eh < 12 {
						eh += 12
					}
				case "am":
					if eh == 12 {
						eh = 0
					}
				case "": // "3 - 4 pm": same half of the day as the start, unless that ends before it starts
					if h >= 12 && eh < 12 {
						eh += 12
					}
				}
				if et := time.Date(y, dh.m, dh.d, eh, em, 0, 0, zone); et.After(start) && et.Sub(start) <= 8*time.Hour {
					end = et
				}
			} else if mm := reMinutes.FindStringSubmatch(win); mm != nil {
				if n := atoi(mm[1]); n >= 15 && n <= 480 {
					end = start.Add(time.Duration(n) * time.Minute)
				}
			}
			return &Slot{Start: start, End: end, Exact: true}
		}
		if best == nil {
			best = &Slot{Start: day.Add(10 * time.Hour), End: day.Add(11 * time.Hour), Exact: false}
		}
	}
	return best
}

func zoneAt(s string) (*time.Location, bool) {
	z := reZone.FindStringSubmatch(s)
	if z == nil {
		return defaultZone, false
	}
	if z[1] != "" {
		return time.FixedZone(strings.ToUpper(z[1]), zones[strings.ToLower(z[1])]*60), true
	}
	off := atoi(z[3])*60 + atoi(z[4])
	if z[2] == "-" {
		off = -off
	}
	return time.FixedZone("GMT"+z[2]+z[3], off*60), true
}

func clock(s string, t []int) (h, m int, ok bool) {
	if t[2] >= 0 { // 12-hour with am/pm
		h, m = atoi(s[t[2]:t[3]]), 0
		if t[4] >= 0 {
			m = atoi(s[t[4]:t[5]])
		}
		if h < 1 || h > 12 || m > 59 {
			return 0, 0, false
		}
		ap := strings.ToLower(strings.ReplaceAll(s[t[6]:t[7]], ".", ""))
		if ap == "pm" && h < 12 {
			h += 12
		}
		if ap == "am" && h == 12 {
			h = 0
		}
		return h, m, true
	}
	if t[8] >= 0 { // 24-hour
		return atoi(s[t[8]:t[9]]), atoi(s[t[10]:t[11]]), true
	}
	return 0, 0, false
}

func sub(s string, x []int, g int) string {
	if x[2*g] < 0 {
		return ""
	}
	return s[x[2*g]:x[2*g+1]]
}

func atoi(s string) int {
	n, _ := strconv.Atoi(s)
	return n
}
