// Package enrich looks up a company's logo and a few public facts (website, industry, head count, age) so the
// dashboard can show icons and group companies by type. Everything is free: Wikidata for facts, Google's and
// DuckDuckGo's favicon services for logos. Only company names and domains leave the server.
package enrich

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"mime"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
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
	Now      func() time.Time
}

func New(st *store.Store, logoDir string, log *slog.Logger) *Enricher {
	return &Enricher{St: st, LogoDir: logoDir, Log: log, Client: &http.Client{Timeout: 15 * time.Second},
		Wikidata: "https://www.wikidata.org/w/api.php",
		Favicons: []string{"https://www.google.com/s2/favicons?sz=128&domain=%s", "https://icons.duckduckgo.com/ip3/%s.ico"},
		Now:      time.Now}
}

// Run looks companies up every few minutes until ctx ends.
func (e *Enricher) Run(ctx context.Context, every time.Duration) {
	t := time.NewTicker(every)
	defer t.Stop()
	for {
		if n, err := e.Pass(ctx, 10); err != nil && ctx.Err() == nil {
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
				logo = "/logos/" + name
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
		business := len(en.Claims["P452"]) > 0 || len(en.Claims["P1128"]) > 0 || len(en.Claims["P856"]) > 0
		if business && classify.NameKey(en.label()) == key {
			same = append(same, en)
		}
	}
	if len(same) == 1 { // two businesses with the name and nothing to tell them apart: take neither
		return same[0], nil
	}
	return nil, nil
}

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

func (e *Enricher) saveLogo(ctx context.Context, id int64, domain string) (string, error) {
	if e.LogoDir == "" {
		return "", errors.New("no logo folder")
	}
	var last error
	for _, f := range e.Favicons {
		body, ext, err := e.fetchImage(ctx, fmt.Sprintf(f, url.QueryEscape(domain)))
		if err != nil {
			last = err
			continue
		}
		name := strconv.FormatInt(id, 10) + "." + ext
		if err := os.MkdirAll(e.LogoDir, 0o755); err != nil {
			return "", err
		}
		tmp := filepath.Join(e.LogoDir, name+".tmp")
		if err := os.WriteFile(tmp, body, 0o644); err != nil {
			return "", err
		}
		return name, os.Rename(tmp, filepath.Join(e.LogoDir, name))
	}
	return "", last
}

var imageExt = map[string]string{"image/png": "png", "image/x-icon": "ico", "image/vnd.microsoft.icon": "ico",
	"image/jpeg": "jpg", "image/webp": "webp", "image/gif": "gif"}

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
