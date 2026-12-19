package api

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/JusJos/callback/internal/store"
)

type rig struct {
	t      *testing.T
	st     *store.Store
	srv    *Server
	cookie string
}

func newRig(t *testing.T) *rig {
	t.Helper()
	st, err := store.Open(filepath.Join(t.TempDir(), "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	srv, err := New(Config{Origin: "http://localhost:8080", SetupCode: "letmein-123", LogoDir: t.TempDir()}, st, log)
	if err != nil {
		t.Fatal(err)
	}
	return &rig{t: t, st: st, srv: srv}
}

func (g *rig) signIn() {
	secret, err := g.st.NewSession(context.Background())
	if err != nil {
		g.t.Fatal(err)
	}
	g.cookie = secret
}

type resp struct {
	code int
	head http.Header
	body []byte
}

func (r resp) json(t *testing.T, v any) {
	t.Helper()
	if err := json.Unmarshal(r.body, v); err != nil {
		t.Fatalf("not JSON (%d): %s", r.code, r.body)
	}
}

func (g *rig) do(method, path string, body any, head ...string) resp {
	g.t.Helper()
	var rd io.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		rd = bytes.NewReader(b)
	}
	req := httptest.NewRequest(method, path, rd)
	req.RemoteAddr = "203.0.113.9:5555"
	if g.cookie != "" {
		req.AddCookie(&http.Cookie{Name: sessionCookie, Value: g.cookie})
	}
	for i := 0; i+1 < len(head); i += 2 {
		req.Header.Set(head[i], head[i+1])
	}
	w := httptest.NewRecorder()
	g.srv.ServeHTTP(w, req)
	return resp{w.Code, w.Header(), w.Body.Bytes()}
}

func TestHealthAndHeaders(t *testing.T) {
	g := newRig(t)
	r := g.do("GET", "/health", nil)
	if r.code != 200 {
		t.Fatalf("health %d", r.code)
	}
	for _, h := range []string{"Content-Security-Policy", "X-Content-Type-Options", "X-Frame-Options"} {
		if r.head.Get(h) == "" {
			t.Errorf("missing %s", h)
		}
	}
	if got := g.do("GET", "/", nil); got.code != 200 || !strings.Contains(string(got.body), "running") {
		t.Errorf("no web app should still answer: %d %s", got.code, got.body)
	}
}

func TestSignInNeeded(t *testing.T) {
	g := newRig(t)
	for _, p := range []string{"/api/dashboard", "/api/applications", "/api/stats", "/api/export.csv", "/api/keys", "/logos/1.png"} {
		if r := g.do("GET", p, nil); r.code != 401 {
			t.Errorf("%s without a session: %d", p, r.code)
		}
	}
	g.cookie = "made-up"
	if r := g.do("GET", "/api/dashboard", nil); r.code != 401 {
		t.Errorf("fake session: %d", r.code)
	}
	var st struct {
		SignedIn bool `json:"signed_in"`
		SetUp    bool `json:"set_up"`
	}
	g.do("GET", "/api/auth/status", nil).json(t, &st)
	if st.SignedIn || st.SetUp {
		t.Errorf("status %+v", st)
	}
}

func TestFirstPasskeyNeedsSetupCode(t *testing.T) {
	g := newRig(t)
	if r := g.do("POST", "/api/auth/register/begin", map[string]string{"setup_code": "wrong"}); r.code != 403 {
		t.Fatalf("wrong code: %d %s", r.code, r.body)
	}
	r := g.do("POST", "/api/auth/register/begin", map[string]string{"setup_code": "letmein-123"})
	if r.code != 200 {
		t.Fatalf("right code: %d %s", r.code, r.body)
	}
	if !strings.Contains(string(r.body), `"challenge"`) || !strings.Contains(r.head.Get("Set-Cookie"), "cb_ceremony") {
		t.Errorf("no ceremony: %s", r.body)
	}
	// finishing with nothing to show fails and does not sign in
	if r := g.do("POST", "/api/auth/register/finish", map[string]any{}); r.code < 400 {
		t.Errorf("finish without a passkey: %d", r.code)
	}
}

func TestAppFlow(t *testing.T) {
	g := newRig(t)
	g.signIn()

	add := map[string]any{"company": "Nimbus Labs", "role": "Backend Engineer", "source": "Referral", "work_mode": "Remote"}
	if r := g.do("POST", "/api/applications", add); r.code != 403 {
		t.Fatalf("POST without X-Callback: %d", r.code)
	}
	r := g.do("POST", "/api/applications", add, "X-Callback", "1")
	if r.code != 201 {
		t.Fatalf("add: %d %s", r.code, r.body)
	}
	var app struct {
		ID      int64  `json:"id"`
		Company string `json:"company"`
		Status  string `json:"status"`
	}
	r.json(t, &app)
	if app.Company != "Nimbus Labs" || app.Status != "applied" {
		t.Fatalf("added %+v", app)
	}
	if r := g.do("POST", "/api/applications", map[string]any{"company": "X", "surprise": 1}, "X-Callback", "1"); r.code != 400 {
		t.Errorf("unknown field: %d", r.code)
	}

	id := jsonID(app.ID)
	r = g.do("PATCH", "/api/applications/"+id, map[string]any{"status": "interview", "notes": "Round 1 with Priya"}, "X-Callback", "1")
	if r.code != 200 {
		t.Fatalf("update: %d %s", r.code, r.body)
	}
	if r := g.do("PATCH", "/api/applications/"+id, map[string]any{"work_mode": "Moon"}, "X-Callback", "1"); r.code != 400 {
		t.Errorf("bad work mode: %d %s", r.code, r.body)
	}
	if r := g.do("GET", "/api/applications/999", nil); r.code != 404 {
		t.Errorf("missing app: %d", r.code)
	}
	if r := g.do("GET", "/api/applications/abc", nil); r.code != 404 {
		t.Errorf("bad id: %d", r.code)
	}

	var list struct {
		Applications []map[string]any `json:"applications"`
	}
	g.do("GET", "/api/applications?q=nimbus&status=open", nil).json(t, &list)
	if len(list.Applications) != 1 {
		t.Errorf("search found %d", len(list.Applications))
	}
	var dash map[string]any
	g.do("GET", "/api/dashboard", nil).json(t, &dash)
	if dash["week"] == nil || dash["funnel"] == nil {
		t.Errorf("dashboard: %v", dash)
	}
	if r := g.do("GET", "/api/stats?weeks=8", nil); r.code != 200 {
		t.Errorf("stats: %d", r.code)
	}

	csv := g.do("GET", "/api/export.csv", nil)
	if csv.code != 200 || !strings.HasPrefix(csv.head.Get("Content-Type"), "text/csv") ||
		!bytes.HasPrefix(csv.body, []byte("\ufeff")) || !bytes.Contains(csv.body, []byte("Nimbus Labs")) {
		t.Errorf("csv: %d %q", csv.code, csv.body)
	}

	if r := g.do("PUT", "/api/settings", map[string]any{"weekly_goal": 0}, "X-Callback", "1"); r.code != 400 {
		t.Errorf("goal 0: %d %s", r.code, r.body)
	}
	if r := g.do("DELETE", "/api/applications/"+id, nil, "X-Callback", "1"); r.code != 200 {
		t.Errorf("delete: %d", r.code)
	}
}

func jsonID(id int64) string { b, _ := json.Marshal(id); return string(b) }

func TestCollector(t *testing.T) {
	g := newRig(t)
	if r := g.do("GET", "/api/collect/config", nil); r.code != 401 {
		t.Fatalf("no key: %d", r.code)
	}
	g.signIn()
	var k struct {
		Key string `json:"key"`
	}
	r := g.do("POST", "/api/keys", nil, "X-Callback", "1")
	if r.code != 201 {
		t.Fatalf("new key: %d %s", r.code, r.body)
	}
	r.json(t, &k)
	g.cookie = "" // the collector has no session, only the key
	auth := []string{"Authorization", "Bearer " + k.Key}

	var cfg struct {
		ScanSince string   `json:"scan_since"`
		Queries   []string `json:"queries"`
	}
	g.do("GET", "/api/collect/config", nil, auth...).json(t, &cfg)
	if cfg.ScanSince != "2025-01-01" || len(cfg.Queries) < 2 || !strings.Contains(cfg.Queries[0], "greenhouse") {
		t.Fatalf("config %+v", cfg)
	}

	when := time.Now().In(store.Zone).Add(-48 * time.Hour)
	slot := time.Now().In(store.Zone).AddDate(0, 0, 10).Format("2 January 2006")
	mails := []map[string]any{
		{"id": "m1", "thread_id": "t1", "from": "Orbitly Careers <no-reply@orbitly.io>", "subject": "Thank you for applying to Orbitly",
			"body": "Hi, thanks for applying for the Software Engineer, Platform role at Orbitly. We will review your application.", "date": when},
		{"id": "m2", "thread_id": "t2", "from": "Orbitly Careers <no-reply@orbitly.io>", "subject": "Interview invitation – Software Engineer, Platform",
			"body": "We would like to invite you to an interview for the Software Engineer, Platform role on " + slot + " at 3:00 PM IST on Google Meet.",
			"date": when.Add(24 * time.Hour)},
	}
	var out struct {
		Results []struct {
			ID            string `json:"id"`
			Job           bool   `json:"job"`
			ApplicationID int64  `json:"application_id"`
		} `json:"results"`
		Calendar []struct {
			ID int64 `json:"id"`
		} `json:"calendar"`
	}
	r = g.do("POST", "/api/collect", map[string]any{"messages": mails}, auth...)
	if r.code != 200 {
		t.Fatalf("collect: %d %s", r.code, r.body)
	}
	r.json(t, &out)
	if len(out.Results) != 2 || !out.Results[0].Job || out.Results[0].ApplicationID == 0 ||
		out.Results[0].ApplicationID != out.Results[1].ApplicationID {
		t.Fatalf("results %s", r.body)
	}

	var kn struct {
		Known []string `json:"known"`
	}
	g.do("POST", "/api/collect/known", map[string]any{"ids": []string{"m2", "nope", "m1"}}, auth...).json(t, &kn)
	if strings.Join(kn.Known, ",") != "m1,m2" && strings.Join(kn.Known, ",") != "m2,m1" {
		t.Fatalf("known %v", kn.Known)
	}
	if r := g.do("POST", "/api/collect/known", map[string]any{"ids": make([]string, 1001)}, auth...); r.code != 400 {
		t.Fatalf("1001 ids: %d", r.code)
	}
	if len(out.Calendar) != 1 {
		t.Fatalf("calendar %s", r.body)
	}
	r = g.do("POST", "/api/collect/calendar", map[string]any{"done": []map[string]any{{"id": out.Calendar[0].ID, "event_id": "ev-1"}}}, auth...)
	if r.code != 200 || strings.Contains(string(r.body), `"id"`) {
		t.Errorf("calendar done: %d %s", r.code, r.body)
	}
	var sum struct {
		Subject, HTML string
	}
	g.do("GET", "/api/collect/summary", nil, auth...).json(t, &sum)
	if sum.Subject == "" || !strings.Contains(sum.HTML, "http://localhost:8080") {
		t.Errorf("summary %+v", sum)
	}
	if r := g.do("POST", "/api/collect/gone", map[string]any{"ids": []string{"m1"}}, auth...); r.code != 200 {
		t.Errorf("gone: %d %s", r.code, r.body)
	}
	// the app reads what the collector sent: the timeline, the whole mail, suggestions
	key := g.cookie
	g.signIn()
	var act struct {
		Items []struct {
			ID, Headline, Gist, Company string
		} `json:"items"`
	}
	g.do("GET", "/api/activity", nil).json(t, &act)
	if len(act.Items) != 2 || act.Items[0].ID != "m2" || !strings.HasPrefix(act.Items[0].Headline, "Interview for Software Engineer") ||
		act.Items[0].Company != "Orbitly" {
		t.Fatalf("activity %+v", act)
	}
	var mail struct{ Text, Sender, Subject string }
	g.do("GET", "/api/mails/m1", nil).json(t, &mail)
	if !strings.Contains(mail.Text, "thanks for applying") || mail.Sender == "" {
		t.Fatalf("mail %+v", mail)
	}
	if r := g.do("GET", "/api/mails/nope", nil); r.code != 404 {
		t.Errorf("missing mail: %d", r.code)
	}
	if r := g.do("POST", "/api/mails/m1/not-job", nil, "X-Callback", "1"); r.code != 200 {
		t.Fatalf("not job: %d %s", r.code, r.body)
	}
	var left struct {
		Items []struct {
			ID      string
			LeftOut string `json:"left_out"`
		} `json:"items"`
	}
	g.do("GET", "/api/left-out", nil).json(t, &left)
	if len(left.Items) != 1 || left.Items[0].LeftOut != "you" {
		t.Fatalf("left out %+v", left)
	}
	if r := g.do("POST", "/api/mails/m1/rescue", nil, "X-Callback", "1"); r.code != 200 {
		t.Fatalf("rescue: %d %s", r.code, r.body)
	}
	var sug struct{ Roles, Companies []string }
	g.do("GET", "/api/suggestions", nil).json(t, &sug)
	if len(sug.Companies) != 1 || len(sug.Roles) == 0 {
		t.Fatalf("suggestions %+v", sug)
	}
	g.cookie = key
	// the key is not a session
	if r := g.do("GET", "/api/dashboard", nil, auth...); r.code != 401 {
		t.Errorf("key opened the app: %d", r.code)
	}
	too := make([]map[string]any, 101)
	for i := range too {
		too[i] = map[string]any{"id": "x"}
	}
	if r := g.do("POST", "/api/collect", map[string]any{"messages": too}, auth...); r.code != 400 {
		t.Errorf("101 mails: %d", r.code)
	}
}

func TestLogoNames(t *testing.T) {
	g := newRig(t)
	g.signIn()
	for _, p := range []string{"/logos/..%2F..%2Fsecret.png", "/logos/a.png", "/logos/1.exe", "/logos/1.png"} {
		if r := g.do("GET", p, nil); r.code != 404 {
			t.Errorf("%s: %d", p, r.code)
		}
	}
}

func TestClientIP(t *testing.T) {
	r := httptest.NewRequest("GET", "/", nil)
	r.RemoteAddr = "203.0.113.9:1"
	r.Header.Set("X-Forwarded-For", "1.2.3.4")
	if got := clientIP(r); got != "203.0.113.9" {
		t.Errorf("trusted a stranger's header: %s", got)
	}
	r.RemoteAddr = "127.0.0.1:1"
	r.Header.Set("X-Forwarded-For", "9.9.9.9, 1.2.3.4")
	if got := clientIP(r); got != "1.2.3.4" {
		t.Errorf("behind the proxy: %s", got)
	}
}
