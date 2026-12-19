// Package enrich looks up a company's logo and a few public facts (website, industry, head count, age) so the
// dashboard can show icons and group companies by type. Everything is free: Wikidata for facts; for logos the
// company's own site (the icon it gives phones), then Google's and DuckDuckGo's favicon services. Only company
// names and domains leave the server.
package enrich

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"log/slog"
	"mime"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/JusJos/callback/internal/classify"
	"github.com/JusJos/callback/internal/store"
)

const userAgent = "CallbackJobTracker/1.0 (+https://github.com/JusJos/callback)"

type Enricher struct {
	St      *store.Store
	LogoDir string
	Log     *slog.Logger
	Client  *http.Client

	// overridable in tests
	Wikidata string // https://www.wikidata.org/w/api.php
	Favicons []string
	Home     func(domain string) string // a company's home page
	Now      func() time.Time
}

func New(st *store.Store, logoDir string, log *slog.Logger) *Enricher {
	return &Enricher{St: st, LogoDir: logoDir, Log: log, Client: &http.Client{Timeout: 15 * time.Second},
		Wikidata: "https://www.wikidata.org/w/api.php",
		Favicons: []string{"https://www.google.com/s2/favicons?sz=256&domain=%s", "https://icons.duckduckgo.com/ip3/%s.ico"},
		Home:     func(d string) string { return "https://" + d + "/" },
		Now:      time.Now}
}

// Run looks companies up every few minutes until ctx ends.
func (e *Enricher) Run(ctx context.Context, every time.Duration) {
	t := time.NewTicker(every)
	defer t.Stop()
	for {
		if n, err := e.Pass(ctx, 25); err != nil && ctx.Err() == nil {
			e.Log.Warn("enrich", "err", err)
		} else if n > 0 {
			e.Log.Info("enrich", "companies", n)
		}
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}

// Pass looks up to n companies up, and returns how many it did.
func (e *Enricher) Pass(ctx context.Context, n int) (int, error) {
	cs, err := e.St.CompaniesToEnrich(ctx, n)
	if err != nil {
		return 0, err
	}
	for i, c := range cs {
		if ctx.Err() != nil {
			return i, ctx.Err()
		}
		f := e.Lookup(ctx, c.Name, c.Domain)
		logo := ""
		if f.Domain != "" {
			if name, err := e.saveLogo(ctx, c.ID, f.Domain); err == nil {
				logo = "/logos/" + name + "?v=" + strconv.FormatInt(e.Now().Unix(), 36) // a new logo is fetched anew
			} else {
				e.Log.Debug("logo", "company", c.Name, "err", err)
			}
		}
		if err := e.St.SaveEnrichment(ctx, c.ID, f.Domain, logo, f.Size, f.Industry, f.Kind, f.Wikidata); err != nil {
			return i, err
		}
	}
	return len(cs), nil
}

type Facts struct {
	Domain, Size, Industry, Kind, Wikidata string
}

// Lookup finds what Wikidata knows. A company is only taken when its website matches the domain we have, or,
// with no domain, when its name matches exactly and it looks like a business; a wrong logo is worse than none.
func (e *Enricher) Lookup(ctx context.Context, name, domain string) Facts {
	f := Facts{Domain: domain}
	ent, err := e.find(ctx, name, domain)
	if err != nil || ent == nil {
		if f.Domain == "" {
			f.Domain = e.guessDomain(ctx, name)
		}
		return f
	}
	f.Wikidata = ent.ID
	if f.Domain == "" {
		f.Domain = ent.host()
	}
	staff := ent.number("P1128")
	f.Size = SizeBucket(staff)
	labels := e.labels(ctx, ent.ids("P452"))
	f.Industry = strings.Join(labels, ", ")
	if len(f.Industry) > 80 {
		f.Industry = labels[0]
	}
	f.Kind = Kind(labels, staff, ent.year("P571"), e.Now().Year(), ent.ids("P31"))
	return f
}

// ---- Wikidata

type entity struct {
	ID     string `json:"id"`
	Labels map[string]struct {
		Value string `json:"value"`
	} `json:"labels"`
	Claims map[string][]claim `json:"claims"`
}

type claim struct {
	Rank     string `json:"rank"`
	Mainsnak struct {
		Datavalue struct {
			Value json.RawMessage `json:"value"`
		} `json:"datavalue"`
	} `json:"mainsnak"`
}

// best keeps the preferred values if there are any, as Wikidata intends.
func (en *entity) best(p string) []claim {
	var pref, normal []claim
	for _, c := range en.Claims[p] {
		switch c.Rank {
		case "preferred":
			pref = append(pref, c)
		case "normal":
			normal = append(normal, c)
		}
	}
	if len(pref) > 0 {
		return pref
	}
	return normal
}

func (en *entity) str(p string) string {
	for _, c := range en.best(p) {
		var s string
		if json.Unmarshal(c.Mainsnak.Datavalue.Value, &s) == nil && s != "" {
			return s
		}
	}
	return ""
}

func (en *entity) ids(p string) []string {
	var out []string
	for _, c := range en.best(p) {
		var v struct {
			ID string `json:"id"`
		}
		if json.Unmarshal(c.Mainsnak.Datavalue.Value, &v) == nil && v.ID != "" {
			out = append(out, v.ID)
		}
	}
	return out
}

// number is the largest value, which for head counts given over several years is usually the latest.
func (en *entity) number(p string) int {
	best := 0
	for _, c := range en.best(p) {
		var v struct {
			Amount string `json:"amount"`
		}
		if json.Unmarshal(c.Mainsnak.Datavalue.Value, &v) == nil {
			if f, err := strconv.ParseFloat(strings.TrimPrefix(v.Amount, "+"), 64); err == nil && int(f) > best {
				best = int(f)
			}
		}
	}
	return best
}

func (en *entity) year(p string) int {
	for _, c := range en.best(p) {
		var v struct {
			Time string `json:"time"`
		}
		if json.Unmarshal(c.Mainsnak.Datavalue.Value, &v) == nil && len(v.Time) >= 5 {
			if y, err := strconv.Atoi(strings.SplitN(strings.TrimPrefix(v.Time, "+"), "-", 2)[0]); err == nil {
				return y
			}
		}
	}
	return 0
}

func (en *entity) host() string {
	u, err := url.Parse(en.str("P856"))
	if err != nil || u.Hostname() == "" {
		return ""
	}
	return classify.BaseDomain(u.Hostname())
}

func (en *entity) label() string {
	if l, ok := en.Labels["en"]; ok {
		return l.Value
	}
	return ""
}

func (e *Enricher) get(ctx context.Context, q url.Values, out any) error {
	q.Set("format", "json")
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, e.Wikidata+"?"+q.Encode(), nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", userAgent)
	res, err := e.Client.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return fmt.Errorf("wikidata: %s", res.Status)
	}
	return json.NewDecoder(io.LimitReader(res.Body, 4<<20)).Decode(out)
}

func (e *Enricher) find(ctx context.Context, name, domain string) (*entity, error) {
	var found struct {
		Search []struct {
			ID string `json:"id"`
		} `json:"search"`
	}
	if err := e.get(ctx, url.Values{"action": {"wbsearchentities"}, "search": {name}, "language": {"en"},
		"type": {"item"}, "limit": {"7"}}, &found); err != nil {
		return nil, err
	}
	if len(found.Search) == 0 {
		return nil, nil
	}
	var ids []string
	for _, s := range found.Search {
		ids = append(ids, s.ID)
	}
	var got struct {
		Entities map[string]*entity `json:"entities"`
	}
	if err := e.get(ctx, url.Values{"action": {"wbgetentities"}, "ids": {strings.Join(ids, "|")},
		"props": {"labels|claims"}, "languages": {"en"}}, &got); err != nil {
		return nil, err
	}
	key := classify.NameKey(name)
	var same []*entity
	for _, id := range ids { // in search order, the best match first
		en := got.Entities[id]
		if en == nil {
			continue
		}
		if domain != "" {
			if h := en.host(); h != "" && h == classify.BaseDomain(domain) {
				return en, nil
			}
			continue
		}
		// a business: it has an industry or a head count, or Wikidata says it is a company. A website alone is
		// not enough: libraries and apps have those ("Zepto" the JavaScript library).
		business := len(en.Claims["P452"]) > 0 || len(en.Claims["P1128"]) > 0
		for _, id := range en.ids("P31") {
			business = business || businessClass[id]
		}
		if business && classify.NameKey(en.label()) == key {
			same = append(same, en)
		}
	}
	if len(same) == 1 { // two businesses with the name and nothing to tell them apart: take neither
		return same[0], nil
	}
	return nil, nil
}

// What Wikidata calls companies: business, enterprise, company, public and private company, startup, technology,
// software, IT, consulting and financial companies, banks, subsidiaries.
var businessClass = map[string]bool{"Q4830453": true, "Q6881511": true, "Q783794": true, "Q891723": true,
	"Q1589009": true, "Q18388277": true, "Q1058914": true, "Q2101636": true, "Q17377208": true, "Q22687": true,
	"Q658255": true, "Q166280": true, "Q2005696": true, "Q1137109": true, "Q65770884": true, "Q21980538": true}

func (e *Enricher) labels(ctx context.Context, ids []string) []string {
	if len(ids) == 0 {
		return nil
	}
	if len(ids) > 5 {
		ids = ids[:5]
	}
	var got struct {
		Entities map[string]*entity `json:"entities"`
	}
	if err := e.get(ctx, url.Values{"action": {"wbgetentities"}, "ids": {strings.Join(ids, "|")},
		"props": {"labels"}, "languages": {"en"}}, &got); err != nil {
		return nil
	}
	var out []string
	for _, id := range ids {
		if en := got.Entities[id]; en != nil && en.label() != "" {
			l := en.label()
			out = append(out, strings.ToUpper(l[:1])+l[1:])
		}
	}
	return out
}

// ---- sorting companies into kinds

func SizeBucket(staff int) string {
	switch {
	case staff <= 0:
		return ""
	case staff <= 50:
		return "1–50"
	case staff <= 200:
		return "51–200"
	case staff <= 1000:
		return "201–1k"
	case staff <= 10000:
		return "1k–10k"
	}
	return "10k+"
}

var kindWords = []struct{ tag, words string }{
	{"IT services", "consult|outsourc|it service|information technology service|professional service"},
	{"Bank", "bank"},
	{"Fintech", "financial technology|fintech|payment|financial service|insurance"},
	{"Product", "software|internet|e-commerce|online|saas|cloud|video game|artificial intelligence"},
	{"Hardware", "semiconductor|hardware|electronics|telecommunication"},
	{"Health", "health|pharma|biotech|medical"},
	{"Auto / Aero", "automotive|aerospace|aviation|automobile"},
	{"Education", "education|university"},
}

// Kind tags a company from its industries, head count and age: a few comma-separated words the user can edit.
func Kind(industries []string, staff, founded, thisYear int, instanceOf []string) string {
	var tags []string
	have := map[string]bool{}
	add := func(t string) {
		if !have[t] {
			have[t] = true
			tags = append(tags, t)
		}
	}
	text := strings.ToLower(strings.Join(industries, " | "))
	for _, k := range kindWords {
		for _, w := range strings.Split(k.words, "|") {
			if strings.Contains(text, w) {
				add(k.tag)
				break
			}
		}
	}
	for _, id := range instanceOf {
		switch id {
		case "Q22687": // bank
			add("Bank")
		case "Q3918", "Q875538", "Q902104": // university, public university, private university
			add("Education")
		}
	}
	young := founded > 0 && thisYear-founded <= 12
	switch {
	case staff > 0 && staff <= 1000 && young, staff == 0 && young:
		add("Startup")
	case staff >= 10000:
		add("Large")
	}
	return strings.Join(tags, ",")
}

// ---- logos

// The best logo for a domain: the icon the company's site gives phones (usually its real logo, 180 px), else
// the favicon services. Small icons are taken only when nothing bigger is found.
func (e *Enricher) saveLogo(ctx context.Context, id int64, domain string) (string, error) {
	if e.LogoDir == "" {
		return "", errors.New("no logo folder")
	}
	var urls []string
	if e.Home != nil {
		if page, err := e.page(ctx, e.Home(domain)); err == nil {
			urls = append(urls, page.icons...)
		}
		if u, err := url.Parse(e.Home(domain)); err == nil {
			urls = append(urls, u.ResolveReference(&url.URL{Path: "/apple-touch-icon.png"}).String())
		}
	}
	for _, f := range e.Favicons {
		urls = append(urls, fmt.Sprintf(f, url.QueryEscape(domain)))
	}
	var best []byte
	bestExt, bestSize := "", -1
	var last error
	seen := map[string]bool{}
	for _, u := range urls {
		if seen[u] {
			continue
		}
		seen[u] = true
		body, ext, err := e.fetchImage(ctx, u)
		if err != nil {
			last = err
			continue
		}
		size := imageSize(body, ext)
		if size > bestSize {
			best, bestExt, bestSize = body, ext, size
		}
		if size >= 96 || size == 0 { // big enough (0: a kind we can't measure, like webp: trust it)
			break
		}
	}
	if best == nil {
		return "", last
	}
	for _, old := range []string{"png", "ico", "jpg", "webp", "gif"} { // a new kind of file replaces the old one
		if old != bestExt {
			os.Remove(filepath.Join(e.LogoDir, strconv.FormatInt(id, 10)+"."+old))
		}
	}
	name := strconv.FormatInt(id, 10) + "." + bestExt
	if err := os.MkdirAll(e.LogoDir, 0o755); err != nil {
		return "", err
	}
	tmp := filepath.Join(e.LogoDir, name+".tmp")
	if err := os.WriteFile(tmp, best, 0o644); err != nil {
		return "", err
	}
	return name, os.Rename(tmp, filepath.Join(e.LogoDir, name))
}

// Width of an image in pixels; 0 if it can't tell.
func imageSize(b []byte, ext string) int {
	if ext == "ico" && len(b) >= 6 {
		n := int(binary.LittleEndian.Uint16(b[4:6]))
		w := 0
		for i := 0; i < n && 6+16*i+16 <= len(b); i++ {
			v := int(b[6+16*i])
			if v == 0 {
				v = 256
			}
			w = max(w, v)
		}
		return w
	}
	if cfg, _, err := image.DecodeConfig(bytes.NewReader(b)); err == nil {
		return min(cfg.Width, cfg.Height)
	}
	return 0
}

// ---- a company's own site

type homePage struct {
	title string
	icons []string // apple-touch-icon first, then big icons
}

var (
	reTitle    = regexp.MustCompile(`(?is)<title[^>]*>(.*?)</title>`)
	reSiteName = regexp.MustCompile(`(?is)<meta[^>]+property=["']og:site_name["'][^>]*content=["']([^"']+)["']`)
	reLink     = regexp.MustCompile(`(?is)<link\b[^>]*>`)
	reAttr     = regexp.MustCompile(`(?is)\b(rel|href|sizes|type)\s*=\s*["']([^"']*)["']`)
	parked     = []string{"domain is for sale", "buy this domain", "domain for sale", "parked", "hugedomains", "sedo",
		"dan.com", "afternic", "godaddy", "this domain", "coming soon", "under construction", "index of /"}
)

func (e *Enricher) page(ctx context.Context, u string) (homePage, error) {
	var p homePage
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return p, err
	}
	req.Header.Set("User-Agent", userAgent)
	req.Header.Set("Accept", "text/html")
	res, err := e.Client.Do(req)
	if err != nil {
		return p, err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return p, fmt.Errorf("home: %s", res.Status)
	}
	b, err := io.ReadAll(io.LimitReader(res.Body, 512<<10))
	if err != nil {
		return p, err
	}
	doc := string(b)
	if m := reSiteName.FindStringSubmatch(doc); m != nil {
		p.title = html.UnescapeString(strings.TrimSpace(m[1]))
	}
	if m := reTitle.FindStringSubmatch(doc); m != nil {
		p.title = strings.TrimSpace(p.title + " " + html.UnescapeString(strings.Join(strings.Fields(m[1]), " ")))
	}
	type icon struct {
		href  string
		score int
	}
	var icons []icon
	for _, tag := range reLink.FindAllString(doc, 200) {
		at := map[string]string{}
		for _, a := range reAttr.FindAllStringSubmatch(tag, -1) {
			at[strings.ToLower(a[1])] = a[2]
		}
		rel, href := strings.ToLower(at["rel"]), html.UnescapeString(at["href"])
		if href == "" || strings.HasSuffix(strings.ToLower(strings.SplitN(href, "?", 2)[0]), ".svg") || strings.Contains(at["type"], "svg") {
			continue // an svg could carry script: never kept
		}
		size := 0
		if f := strings.Fields(at["sizes"]); len(f) > 0 {
			fmt.Sscanf(f[len(f)-1], "%dx", &size)
		}
		switch {
		case strings.Contains(rel, "apple-touch-icon"):
			icons = append(icons, icon{href, 1000 + size})
		case strings.Contains(rel, "icon") && size >= 96:
			icons = append(icons, icon{href, size})
		}
	}
	sort.SliceStable(icons, func(i, j int) bool { return icons[i].score > icons[j].score })
	base := res.Request.URL // after redirects
	for _, ic := range icons {
		if r, err := base.Parse(ic.href); err == nil && (r.Scheme == "https" || r.Scheme == "http") {
			p.icons = append(p.icons, r.String())
		}
	}
	return p, nil
}

// With no domain from a mail or Wikidata: try name.com, .in, .io, .ai, .co, and take one whose own page names
// the company and isn't a parked domain.
func (e *Enricher) guessDomain(ctx context.Context, name string) string {
	key := classify.NameKey(name)
	if len(key) < 3 || e.Home == nil {
		return ""
	}
	for _, tld := range []string{"com", "in", "io", "ai", "co"} {
		d := key + "." + tld
		c, cancel := context.WithTimeout(ctx, 6*time.Second)
		p, err := e.page(c, e.Home(d))
		cancel()
		if err != nil {
			continue
		}
		low := strings.ToLower(p.title)
		if strings.Contains(classify.NameKey(p.title), key) || strings.Contains(strings.ReplaceAll(low, " ", ""), key) {
			if containsAny(low, parked) {
				continue
			}
			return d
		}
	}
	return ""
}

func containsAny(s string, list []string) bool {
	for _, w := range list {
		if strings.Contains(s, w) {
			return true
		}
	}
	return false
}

var imageExt = map[string]string{"image/png": "png", "image/x-icon": "ico", "image/vnd.microsoft.icon": "ico",
	"image/jpeg": "jpg", "image/webp": "webp", "image/gif": "gif", "image/ico": "ico"}

func (e *Enricher) fetchImage(ctx context.Context, u string) ([]byte, string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return nil, "", err
	}
	req.Header.Set("User-Agent", userAgent)
	res, err := e.Client.Do(req)
	if err != nil {
		return nil, "", err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK { // both services answer a stand-in globe with 404 when they have nothing
		return nil, "", fmt.Errorf("logo: %s", res.Status)
	}
	ct, _, _ := mime.ParseMediaType(res.Header.Get("Content-Type"))
	ext, ok := imageExt[ct]
	if !ok {
		return nil, "", fmt.Errorf("logo: not an image (%s)", ct)
	}
	body, err := io.ReadAll(io.LimitReader(res.Body, 256<<10+1))
	if err != nil {
		return nil, "", err
	}
	if len(body) > 256<<10 || len(body) < 100 {
		return nil, "", errors.New("logo: odd size")
	}
	return body, ext, nil
}
