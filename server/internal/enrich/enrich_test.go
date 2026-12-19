package enrich

import (
	"bytes"
	"context"
	"image"
	"image/png"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/JusJos/callback/internal/classify"
	"github.com/JusJos/callback/internal/store"
)

// A made-up company on a fake Wikidata: Q1 is the right one, Q2 shares the name but has another website.
const search = `{"search":[{"id":"Q2"},{"id":"Q1"}]}`
const entities = `{"entities":{
 "Q1":{"id":"Q1","labels":{"en":{"value":"Orbitly"}},"claims":{
   "P856":[{"rank":"normal","mainsnak":{"datavalue":{"value":"https://www.orbitly.io/"}}}],
   "P452":[{"rank":"normal","mainsnak":{"datavalue":{"value":{"id":"Q100"}}}}],
   "P1128":[{"rank":"normal","mainsnak":{"datavalue":{"value":{"amount":"+120"}}}},
            {"rank":"normal","mainsnak":{"datavalue":{"value":{"amount":"+340"}}}}],
   "P571":[{"rank":"normal","mainsnak":{"datavalue":{"value":{"time":"+2019-03-01T00:00:00Z"}}}}]}},
 "Q2":{"id":"Q2","labels":{"en":{"value":"Orbitly"}},"claims":{
   "P31":[{"rank":"normal","mainsnak":{"datavalue":{"value":{"id":"Q4830453"}}}}],
   "P856":[{"rank":"normal","mainsnak":{"datavalue":{"value":"https://orbitly-band.example"}}}]}}}}`
const industry = `{"entities":{"Q100":{"id":"Q100","labels":{"en":{"value":"software industry"}}}}}`

// "Zepto" is also a JavaScript library with a website: not a company, so not taken.
const zeptoSearch = `{"search":[{"id":"Q9"}]}`
const zeptoEntities = `{"entities":{"Q9":{"id":"Q9","labels":{"en":{"value":"Zepto"}},"claims":{
   "P31":[{"rank":"normal","mainsnak":{"datavalue":{"value":{"id":"Q783866"}}}}],
   "P856":[{"rank":"normal","mainsnak":{"datavalue":{"value":"https://zeptojs.example/"}}}]}}}}`

func pngOf(size int) []byte {
	var b bytes.Buffer
	png.Encode(&b, image.NewRGBA(image.Rect(0, 0, size, size)))
	return append(b.Bytes(), bytes.Repeat([]byte{0}, 100)...) // over the 100-byte floor
}

func fake(t *testing.T) (*httptest.Server, *int) {
	small, big := pngOf(16), pngOf(180)
	calls := 0
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		if !strings.HasPrefix(r.UserAgent(), "CallbackJobTracker/") || strings.Contains(r.UserAgent(), "@") {
			t.Errorf("user agent %q", r.UserAgent())
		}
		q := r.URL.Query()
		switch {
		case r.URL.Path == "/icon" && (q.Get("domain") == "orbitly.io" || q.Get("domain") == "kestrel.in"):
			w.Header().Set("Content-Type", "image/png")
			w.Write(small)
		case r.URL.Path == "/icon":
			w.Header().Set("Content-Type", "image/png")
			w.WriteHeader(404)
			w.Write(small)
		// orbitly.io's own page offers a phone icon; kestrel.in names itself; kestrel.com is parked
		case r.URL.Path == "/site/orbitly.io/":
			io.WriteString(w, `<html><head><title>Orbitly</title><link rel="icon" href="/favicon.ico"><link rel="apple-touch-icon" sizes="180x180" href="/touch/orbitly.png"></head></html>`)
		case r.URL.Path == "/touch/orbitly.png":
			w.Header().Set("Content-Type", "image/png")
			w.Write(big)
		case r.URL.Path == "/site/kestrel.com/":
			io.WriteString(w, `<title>kestrel.com is for sale | buy this domain</title>`)
		case r.URL.Path == "/site/kestrel.in/":
			io.WriteString(w, `<title>Kestrel – payments for India</title>`)
		case q.Get("action") == "wbsearchentities" && q.Get("search") == "Zepto":
			io.WriteString(w, zeptoSearch)
		case q.Get("action") == "wbgetentities" && q.Get("ids") == "Q9":
			io.WriteString(w, zeptoEntities)
		case q.Get("action") == "wbsearchentities" && q.Get("search") == "Kestrel":
			io.WriteString(w, `{"search":[]}`)
		case q.Get("action") == "wbsearchentities":
			io.WriteString(w, search)
		case q.Get("action") == "wbgetentities" && q.Get("ids") == "Q100":
			io.WriteString(w, industry)
		case q.Get("action") == "wbgetentities":
			io.WriteString(w, entities)
		default:
			http.NotFound(w, r)
		}
	})), &calls
}

func rig(t *testing.T) (*Enricher, *store.Store) {
	srv, _ := fake(t)
	t.Cleanup(srv.Close)
	st, err := store.Open(filepath.Join(t.TempDir(), "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	e := New(st, filepath.Join(t.TempDir(), "logos"), slog.New(slog.NewTextHandler(io.Discard, nil)))
	e.Wikidata = srv.URL + "/w/api.php"
	e.Favicons = []string{srv.URL + "/icon?domain=%s"}
	e.Home = func(d string) string { return srv.URL + "/site/" + d + "/" }
	e.Now = func() time.Time { return time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC) }
	return e, st
}

func TestLookupByName(t *testing.T) {
	e, _ := rig(t)
	// two businesses called Orbitly and no domain to tell them apart: neither is taken
	if f := e.Lookup(context.Background(), "Orbitly", ""); f.Wikidata != "" {
		t.Fatalf("guessed between two: %+v", f)
	}
}

func TestLookupByDomain(t *testing.T) {
	e, _ := rig(t)
	f := e.Lookup(context.Background(), "Orbitly", "careers.orbitly.io")
	if f.Wikidata != "Q1" || f.Domain != "careers.orbitly.io" || f.Size != "201–1k" || f.Industry != "Software industry" {
		t.Fatalf("facts %+v", f)
	}
	if f.Kind != "Product,Startup" {
		t.Errorf("kind %q", f.Kind)
	}
	if f := e.Lookup(context.Background(), "Orbitly", "nothing-like-it.com"); f.Wikidata != "" {
		t.Errorf("took a company with another website: %+v", f)
	}
}

func TestPassSavesLogoAndFacts(t *testing.T) {
	e, st := rig(t)
	ctx := context.Background()
	if _, err := st.Ingest(ctx, classify.Mail{ID: "m1", ThreadID: "t1", From: "Orbitly <jobs@orbitly.io>",
		Subject: "Thank you for applying to Orbitly", Body: "Thanks for applying for the Backend Engineer role at Orbitly.",
		Date: time.Now()}); err != nil {
		t.Fatal(err)
	}
	n, err := e.Pass(ctx, 10)
	if err != nil || n != 1 {
		t.Fatalf("pass %d %v", n, err)
	}
	cs, err := st.Companies(ctx, "")
	if err != nil || len(cs) != 1 {
		t.Fatalf("companies %v %v", cs, err)
	}
	c := cs[0]
	if !strings.HasPrefix(c.Logo, "/logos/"+itoa(c.ID)+".png?v=") || c.Size != "201–1k" || c.Kind != "Product,Startup" {
		t.Fatalf("company %+v", c)
	}
	// the site's 180 px phone icon, not the 16 px favicon
	if b, err := os.ReadFile(filepath.Join(e.LogoDir, itoa(c.ID)+".png")); err != nil || imageSize(b, "png") != 180 {
		t.Errorf("logo file: %v, %d px", err, imageSize(b, "png"))
	}
	if n, _ := e.Pass(ctx, 10); n != 0 {
		t.Errorf("looked up again straight away: %d", n)
	}
}

func itoa(i int64) string { return strconv.FormatInt(i, 10) }

func TestSizeAndKind(t *testing.T) {
	for staff, want := range map[int]string{0: "", 12: "1–50", 51: "51–200", 900: "201–1k", 5000: "1k–10k", 300000: "10k+"} {
		if got := SizeBucket(staff); got != want {
			t.Errorf("%d: %q", staff, got)
		}
	}
	if got := Kind([]string{"Information technology consulting"}, 300000, 1968, 2026, nil); got != "IT services,Large" {
		t.Errorf("services: %q", got)
	}
	if got := Kind([]string{"Banking"}, 0, 0, 2026, []string{"Q22687"}); got != "Bank" {
		t.Errorf("bank: %q", got)
	}
	if got := Kind(nil, 0, 0, 2026, nil); got != "" {
		t.Errorf("nothing known: %q", got)
	}
}

func TestNotACompanyIsNotTaken(t *testing.T) {
	e, _ := rig(t)
	if f := e.Lookup(context.Background(), "Zepto", ""); f.Wikidata != "" || f.Domain != "" {
		t.Fatalf("took a library for a company: %+v", f)
	}
}

func TestGuessDomainSkipsParked(t *testing.T) {
	e, _ := rig(t)
	if f := e.Lookup(context.Background(), "Kestrel", ""); f.Domain != "kestrel.in" {
		t.Fatalf("domain %q", f.Domain)
	}
}
