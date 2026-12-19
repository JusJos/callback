package api

import (
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"time"

	"github.com/JusJos/callback/internal/store"
)

func (s *Server) dashboard(w http.ResponseWriter, r *http.Request) {
	d, err := s.st.Dashboard(r.Context())
	if err != nil {
		s.storeErr(w, err)
		return
	}
	ok(w, d)
}

func filterFrom(r *http.Request) store.Filter {
	q := r.URL.Query()
	cid, _ := strconv.ParseInt(q.Get("company"), 10, 64)
	return store.Filter{Q: q.Get("q"), Status: q.Get("status"), CompanyID: cid, RoleType: q.Get("role_type"),
		Source: q.Get("source"), Kind: q.Get("kind"), From: q.Get("from"), To: q.Get("to"), Sort: q.Get("sort")}
}

func (s *Server) listApps(w http.ResponseWriter, r *http.Request) {
	apps, err := s.st.Applications(r.Context(), filterFrom(r))
	if err != nil {
		s.storeErr(w, err)
		return
	}
	ok(w, map[string]any{"applications": apps})
}

func (s *Server) addApp(w http.ResponseWriter, r *http.Request) {
	var in store.AppInput
	if !read(w, r, &in, 16<<10) {
		return
	}
	id, err := s.st.AddApplication(r.Context(), in)
	if err != nil {
		s.storeErr(w, err)
		return
	}
	a, err := s.st.Application(r.Context(), id)
	if err != nil {
		s.storeErr(w, err)
		return
	}
	send(w, http.StatusCreated, a)
}

func (s *Server) getApp(w http.ResponseWriter, r *http.Request) {
	id, valid := pathID(r)
	if !valid {
		fail(w, http.StatusNotFound, "Not found.")
		return
	}
	a, err := s.st.Application(r.Context(), id)
	if err != nil {
		s.storeErr(w, err)
		return
	}
	tl, err := s.st.Timeline(r.Context(), id)
	if err != nil {
		s.storeErr(w, err)
		return
	}
	ok(w, map[string]any{"application": a, "timeline": tl})
}

func (s *Server) updateApp(w http.ResponseWriter, r *http.Request) {
	id, valid := pathID(r)
	if !valid {
		fail(w, http.StatusNotFound, "Not found.")
		return
	}
	var in store.AppInput
	if !read(w, r, &in, 16<<10) {
		return
	}
	if err := s.st.UpdateApplication(r.Context(), id, in); err != nil {
		s.storeErr(w, err)
		return
	}
	s.getApp(w, r)
}

func (s *Server) deleteApp(w http.ResponseWriter, r *http.Request) {
	id, valid := pathID(r)
	if !valid {
		fail(w, http.StatusNotFound, "Not found.")
		return
	}
	if err := s.st.DeleteApplication(r.Context(), id); err != nil {
		s.storeErr(w, err)
		return
	}
	ok(w, map[string]bool{"deleted": true})
}

func (s *Server) notJob(w http.ResponseWriter, r *http.Request) {
	if err := s.st.NotJob(r.Context(), r.PathValue("id")); err != nil {
		s.storeErr(w, err)
		return
	}
	ok(w, map[string]bool{"done": true})
}

func (s *Server) listCompanies(w http.ResponseWriter, r *http.Request) {
	cs, err := s.st.Companies(r.Context(), r.URL.Query().Get("q"))
	if err != nil {
		s.storeErr(w, err)
		return
	}
	ok(w, map[string]any{"companies": cs})
}

func (s *Server) getCompany(w http.ResponseWriter, r *http.Request) {
	id, valid := pathID(r)
	if !valid {
		fail(w, http.StatusNotFound, "Not found.")
		return
	}
	c, err := s.st.Company(r.Context(), id)
	if err != nil {
		s.storeErr(w, err)
		return
	}
	apps, err := s.st.Applications(r.Context(), store.Filter{CompanyID: id, Sort: "applied"})
	if err != nil {
		s.storeErr(w, err)
		return
	}
	ok(w, map[string]any{"company": c, "applications": apps})
}

func (s *Server) updateCompany(w http.ResponseWriter, r *http.Request) {
	id, valid := pathID(r)
	if !valid {
		fail(w, http.StatusNotFound, "Not found.")
		return
	}
	var in store.CompanyInput
	if !read(w, r, &in, 8<<10) {
		return
	}
	if err := s.st.UpdateCompany(r.Context(), id, in); err != nil {
		s.storeErr(w, err)
		return
	}
	// a rename can merge it into another company: answer with whichever is left
	if _, err := s.st.Company(r.Context(), id); err != nil {
		ok(w, map[string]bool{"merged": true})
		return
	}
	s.getCompany(w, r)
}

func (s *Server) listQuestions(w http.ResponseWriter, r *http.Request) {
	qs, err := s.st.Questions(r.Context())
	if err != nil {
		s.storeErr(w, err)
		return
	}
	ok(w, map[string]any{"questions": qs})
}

func (s *Server) answer(w http.ResponseWriter, r *http.Request) {
	id, valid := pathID(r)
	if !valid {
		fail(w, http.StatusNotFound, "Not found.")
		return
	}
	var in store.Answer
	if !read(w, r, &in, 8<<10) {
		return
	}
	if err := s.st.Answer(r.Context(), id, in); err != nil {
		s.storeErr(w, err)
		return
	}
	s.listQuestions(w, r)
}

func (s *Server) nudges(w http.ResponseWriter, r *http.Request) {
	n, err := s.st.Nudges(r.Context())
	if err != nil {
		s.storeErr(w, err)
		return
	}
	ok(w, map[string]any{"nudges": n})
}

func (s *Server) stats(w http.ResponseWriter, r *http.Request) {
	weeks, _ := strconv.Atoi(r.URL.Query().Get("weeks"))
	st, err := s.st.Stats(r.Context(), weeks)
	if err != nil {
		s.storeErr(w, err)
		return
	}
	ok(w, st)
}

func (s *Server) exportCSV(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="callback-`+time.Now().In(store.Zone).Format("2006-01-02")+`.csv"`)
	w.Write([]byte("\ufeff")) // so Excel reads it as UTF-8
	if err := s.st.ExportCSV(r.Context(), w, filterFrom(r)); err != nil {
		s.log.Error("csv", "err", err)
	}
}

func (s *Server) getSettings(w http.ResponseWriter, r *http.Request) {
	set, err := s.st.Settings(r.Context())
	if err != nil {
		s.storeErr(w, err)
		return
	}
	ok(w, set)
}

func (s *Server) putSettings(w http.ResponseWriter, r *http.Request) {
	var in store.Settings
	if !read(w, r, &in, 4<<10) {
		return
	}
	set, err := s.st.SaveSettings(r.Context(), in)
	if err != nil {
		s.storeErr(w, err)
		return
	}
	ok(w, set)
}

func (s *Server) listKeys(w http.ResponseWriter, r *http.Request) {
	keys, err := s.st.Keys(r.Context())
	if err != nil {
		s.storeErr(w, err)
		return
	}
	ok(w, map[string]any{"keys": keys})
}

// The collector's key, shown once.
func (s *Server) newKey(w http.ResponseWriter, r *http.Request) {
	id, secret, err := s.st.NewKey(r.Context(), "Gmail (Apps Script)")
	if err != nil {
		s.storeErr(w, err)
		return
	}
	send(w, http.StatusCreated, map[string]any{"id": id, "key": secret, "url": s.cfg.Origin})
}

func (s *Server) deleteKey(w http.ResponseWriter, r *http.Request) {
	id, valid := pathID(r)
	if !valid {
		fail(w, http.StatusNotFound, "Not found.")
		return
	}
	if err := s.st.DeleteKey(r.Context(), id); err != nil {
		s.storeErr(w, err)
		return
	}
	ok(w, map[string]bool{"deleted": true})
}

var logoName = regexp.MustCompile(`^[0-9]{1,12}\.(png|ico|jpg|svg|webp|gif)$`)

func (s *Server) logo(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("file")
	if !logoName.MatchString(name) || s.cfg.LogoDir == "" {
		http.NotFound(w, r)
		return
	}
	p := filepath.Join(s.cfg.LogoDir, name)
	if _, err := os.Stat(p); err != nil {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Cache-Control", "private, max-age=86400")
	// a logo is an image whatever it says; an svg could carry script, so it is sandboxed
	w.Header().Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'; sandbox")
	http.ServeFile(w, r, p)
}

// The home timeline: your job mails, newest first, a page at a time.
func (s *Server) activity(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	cid, _ := strconv.ParseInt(q.Get("company"), 10, 64)
	limit, _ := strconv.Atoi(q.Get("limit"))
	items, err := s.st.Activity(r.Context(), store.ActivityFilter{Before: q.Get("before"), CompanyID: cid, Limit: limit})
	if err != nil {
		s.storeErr(w, err)
		return
	}
	ok(w, map[string]any{"items": items})
}

func (s *Server) getMail(w http.ResponseWriter, r *http.Request) {
	m, err := s.st.Mail(r.Context(), r.PathValue("id"))
	if err != nil {
		s.storeErr(w, err)
		return
	}
	ok(w, m)
}

func (s *Server) leftOut(w http.ResponseWriter, r *http.Request) {
	items, err := s.st.LeftOut(r.Context(), 300)
	if err != nil {
		s.storeErr(w, err)
		return
	}
	ok(w, map[string]any{"items": items})
}

func (s *Server) rescue(w http.ResponseWriter, r *http.Request) {
	out, err := s.st.Rescue(r.Context(), r.PathValue("id"))
	if err != nil {
		s.storeErr(w, err)
		return
	}
	ok(w, out)
}

func (s *Server) suggestions(w http.ResponseWriter, r *http.Request) {
	ok(w, s.st.Suggestions(r.Context()))
}
