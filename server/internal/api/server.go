// Package api is Callback's HTTP side: the app's JSON API (signed in with a passkey), the collector's endpoints
// (a key), and the built web app.
package api

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"log/slog"
	"net"
	"net/http"
	"path"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/go-webauthn/webauthn/webauthn"

	"github.com/JusJos/callback/internal/store"
)

type Config struct {
	Origin    string // https://jobs.example.com, or http://localhost:5173 in development
	SetupCode string // asked once, to make the first passkey
	LogoDir   string
	Web       fs.FS // the built app; nil serves a note
}

type Server struct {
	cfg   Config
	st    *store.Store
	wa    *webauthn.WebAuthn
	log   *slog.Logger
	mux   *http.ServeMux
	limit *limiter

	mu       sync.Mutex
	ceremony map[string]ceremony // passkey sign-in and set-up in progress, by a cookie
}

func New(cfg Config, st *store.Store, log *slog.Logger) (*Server, error) {
	host := strings.TrimPrefix(strings.TrimPrefix(cfg.Origin, "https://"), "http://")
	if i := strings.IndexAny(host, ":/"); i >= 0 {
		host = host[:i]
	}
	wa, err := webauthn.New(&webauthn.Config{RPDisplayName: "Callback", RPID: host, RPOrigins: []string{cfg.Origin}})
	if err != nil {
		return nil, err
	}
	s := &Server{cfg: cfg, st: st, wa: wa, log: log, mux: http.NewServeMux(), limit: newLimiter(), ceremony: map[string]ceremony{}}
	s.routes()
	return s, nil
}

func (s *Server) routes() {
	m := s.mux
	m.HandleFunc("GET /health", s.health)

	m.HandleFunc("GET /api/auth/status", s.authStatus)
	m.HandleFunc("POST /api/auth/register/begin", s.registerBegin)
	m.HandleFunc("POST /api/auth/register/finish", s.registerFinish)
	m.HandleFunc("POST /api/auth/login/begin", s.loginBegin)
	m.HandleFunc("POST /api/auth/login/finish", s.loginFinish)
	m.HandleFunc("POST /api/auth/logout", s.logout)

	app := func(p string, h http.HandlerFunc) { m.Handle(p, s.signedIn(h)) }
	app("GET /api/dashboard", s.dashboard)
	app("GET /api/applications", s.listApps)
	app("POST /api/applications", s.addApp)
	app("GET /api/applications/{id}", s.getApp)
	app("PATCH /api/applications/{id}", s.updateApp)
	app("DELETE /api/applications/{id}", s.deleteApp)
	app("POST /api/mails/{id}/not-job", s.notJob)
	app("POST /api/mails/{id}/rescue", s.rescue)
	app("GET /api/mails/{id}", s.getMail)
	app("GET /api/activity", s.activity)
	app("GET /api/left-out", s.leftOut)
	app("GET /api/suggestions", s.suggestions)
	app("GET /api/companies", s.listCompanies)
	app("GET /api/companies/{id}", s.getCompany)
	app("PATCH /api/companies/{id}", s.updateCompany)
	app("GET /api/questions", s.listQuestions)
	app("POST /api/questions/{id}/answer", s.answer)
	app("GET /api/nudges", s.nudges)
	app("GET /api/stats", s.stats)
	app("GET /api/export.csv", s.exportCSV)
	app("GET /api/settings", s.getSettings)
	app("PUT /api/settings", s.putSettings)
	app("GET /api/keys", s.listKeys)
	app("POST /api/keys", s.newKey)
	app("DELETE /api/keys/{id}", s.deleteKey)
	app("GET /api/passkeys", s.listPasskeys)
	app("DELETE /api/passkeys/{id}", s.deletePasskey)
	app("GET /logos/{file}", s.logo)

	col := func(p string, h http.HandlerFunc) { m.Handle(p, s.collector(h)) }
	col("GET /api/collect/config", s.collectConfig)
	col("POST /api/collect", s.collect)
	col("POST /api/collect/known", s.known)
	col("POST /api/collect/gone", s.gone)
	col("POST /api/collect/calendar", s.calendarDone)
	col("GET /api/collect/summary", s.summary)

	m.HandleFunc("/", s.web)
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	h := w.Header()
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Referrer-Policy", "same-origin")
	h.Set("X-Frame-Options", "DENY")
	h.Set("Content-Security-Policy", "default-src 'self'; img-src 'self' data:; style-src 'self'; font-src 'self'; "+
		"connect-src 'self'; frame-ancestors 'none'; base-uri 'none'; form-action 'self'")
	h.Set("Permissions-Policy", "camera=(), microphone=(), geolocation=()")
	if strings.HasPrefix(r.URL.Path, "/api/") {
		h.Set("Cache-Control", "no-store")
	}
	s.mux.ServeHTTP(w, r)
}

func (s *Server) health(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
	defer cancel()
	if err := s.st.Ping(ctx); err != nil {
		http.Error(w, "database down", http.StatusServiceUnavailable)
		return
	}
	io.WriteString(w, "ok")
}

// ---- signed in: a session cookie, and a header no other site can send without asking first

const sessionCookie = "cb_session"

func (s *Server) signedIn(h http.HandlerFunc) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c, err := r.Cookie(sessionCookie)
		if err != nil || !s.st.ValidSession(r.Context(), c.Value) {
			fail(w, http.StatusUnauthorized, "Sign in first.")
			return
		}
		if r.Method != http.MethodGet && r.Header.Get("X-Callback") != "1" {
			fail(w, http.StatusForbidden, "Missing X-Callback header.")
			return
		}
		h(w, r)
	})
}

func (s *Server) collector(h http.HandlerFunc) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		key := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
		if wait := s.limit.hit("collect:"+clientIP(r), 120, time.Minute); wait > 0 {
			tooMany(w, wait)
			return
		}
		if !s.st.ValidKey(r.Context(), key) {
			fail(w, http.StatusUnauthorized, "Unknown key. Make one in Callback: Settings, Connect Gmail.")
			return
		}
		h(w, r)
	})
}

func (s *Server) setSession(w http.ResponseWriter, r *http.Request) error {
	secret, err := s.st.NewSession(r.Context())
	if err != nil {
		return err
	}
	http.SetCookie(w, &http.Cookie{Name: sessionCookie, Value: secret, Path: "/", HttpOnly: true,
		Secure: strings.HasPrefix(s.cfg.Origin, "https://"), SameSite: http.SameSiteStrictMode, MaxAge: store.SessionDays * 86400})
	return nil
}

// ---- JSON

func send(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(v)
}

func ok(w http.ResponseWriter, v any) { send(w, http.StatusOK, v) }

func fail(w http.ResponseWriter, status int, msg string) {
	send(w, status, map[string]string{"error": msg})
}

func tooMany(w http.ResponseWriter, wait time.Duration) {
	w.Header().Set("Retry-After", strconv.Itoa(int(wait.Seconds())+1))
	fail(w, http.StatusTooManyRequests, "Too many tries. Wait a moment.")
}

func read(w http.ResponseWriter, r *http.Request, v any, max int64) bool {
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, max))
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		fail(w, http.StatusBadRequest, "Bad request body: "+err.Error())
		return false
	}
	return true
}

// Store errors become the right status; anything unexpected is logged and hidden.
func (s *Server) storeErr(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, store.ErrNotFound):
		fail(w, http.StatusNotFound, "Not found.")
	case errors.Is(err, store.ErrInvalid):
		fail(w, http.StatusBadRequest, strings.TrimPrefix(err.Error(), "invalid: "))
	default:
		s.log.Error("request failed", "err", err)
		fail(w, http.StatusInternalServerError, "Something went wrong.")
	}
}

func pathID(r *http.Request) (int64, bool) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	return id, err == nil && id > 0
}

func clientIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		host = r.RemoteAddr
	}
	// behind Caddy on the same machine or its private network: trust its header, nobody else's
	if ip := net.ParseIP(host); ip != nil && (ip.IsLoopback() || ip.IsPrivate()) {
		if f := r.Header.Get("X-Forwarded-For"); f != "" {
			parts := strings.Split(f, ",")
			return strings.TrimSpace(parts[len(parts)-1])
		}
	}
	return host
}

// ---- rate limits: a fixed window per key, in memory (one server, one person)

type limiter struct {
	mu sync.Mutex
	w  map[string]*window
}

type window struct {
	start time.Time
	n     int
}

func newLimiter() *limiter { return &limiter{w: map[string]*window{}} }

// hit counts one try; it returns how long to wait when over the limit.
func (l *limiter) hit(key string, max int, per time.Duration) time.Duration {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := time.Now()
	if len(l.w) > 10000 {
		for k, v := range l.w {
			if now.Sub(v.start) > per {
				delete(l.w, k)
			}
		}
	}
	w := l.w[key]
	if w == nil || now.Sub(w.start) > per {
		l.w[key] = &window{now, 1}
		return 0
	}
	w.n++
	if w.n > max {
		return per - now.Sub(w.start)
	}
	return 0
}

// ---- the web app: files from the build, index.html for every other path (the app routes itself)

func (s *Server) web(w http.ResponseWriter, r *http.Request) {
	if s.cfg.Web == nil {
		io.WriteString(w, "Callback server is running. Build the web app (web/) to see it here.")
		return
	}
	p := strings.TrimPrefix(path.Clean(r.URL.Path), "/")
	if p == "" {
		p = "index.html"
	}
	f, err := fs.Stat(s.cfg.Web, p)
	if err != nil || f.IsDir() {
		if strings.HasPrefix(p, "api/") || strings.HasPrefix(p, "assets/") {
			http.NotFound(w, r)
			return
		}
		p = "index.html"
	}
	if strings.HasPrefix(p, "assets/") {
		w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
	} else {
		w.Header().Set("Cache-Control", "no-cache")
	}
	http.ServeFileFS(w, r, s.cfg.Web, p)
}
