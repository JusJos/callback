package api

import (
	"net/http"

	"github.com/JusJos/callback/internal/classify"
	"github.com/JusJos/callback/internal/store"
)

// What the collector needs to know: from when to scan, and what to search Gmail for.
func (s *Server) collectConfig(w http.ResponseWriter, r *http.Request) {
	set, err := s.st.Settings(r.Context())
	if err != nil {
		s.storeErr(w, err)
		return
	}
	// mails read before the server kept their text: the collector sends them once more
	refetch, err := s.st.ToRefetch(r.Context(), 300)
	if err != nil {
		s.storeErr(w, err)
		return
	}
	ok(w, map[string]any{"scan_since": set.ScanSince, "queries": classify.GmailQueries(), "refetch": refetch})
}

// Mails the collector was asked for that are no longer in Gmail.
func (s *Server) gone(w http.ResponseWriter, r *http.Request) {
	var in struct {
		IDs []string `json:"ids"`
	}
	if !read(w, r, &in, 128<<10) {
		return
	}
	if len(in.IDs) > 1000 {
		fail(w, http.StatusBadRequest, "At most 1000 ids at a time.")
		return
	}
	if err := s.st.Gone(r.Context(), in.IDs); err != nil {
		s.storeErr(w, err)
		return
	}
	ok(w, map[string]bool{"done": true})
}

// A batch of mails from Gmail. Each is classified and filed; the answer says what happened to each, and which
// interviews to put on the calendar.
func (s *Server) collect(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Messages []classify.Mail `json:"messages"`
	}
	if !read(w, r, &in, 8<<20) {
		return
	}
	if len(in.Messages) > 100 {
		fail(w, http.StatusBadRequest, "At most 100 mails at a time.")
		return
	}
	results := make([]store.Outcome, 0, len(in.Messages))
	for _, m := range in.Messages {
		if len(m.Body) > 60000 {
			m.Body = m.Body[:60000]
		}
		out, err := s.st.Ingest(r.Context(), m)
		if err != nil {
			s.log.Error("ingest", "err", err)
			out = store.Outcome{ID: m.ID}
		}
		results = append(results, out)
	}
	cal, err := s.st.PendingCalendar(r.Context())
	if err != nil {
		s.storeErr(w, err)
		return
	}
	ok(w, map[string]any{"results": results, "calendar": cal})
}

// Which of these Gmail ids Callback already has, so the collector fetches only new mail (a full mail costs 12 times
// a search in Gmail's per-minute allowance).
func (s *Server) known(w http.ResponseWriter, r *http.Request) {
	var in struct {
		IDs []string `json:"ids"`
	}
	if !read(w, r, &in, 128<<10) {
		return
	}
	if len(in.IDs) > 1000 {
		fail(w, http.StatusBadRequest, "At most 1000 ids at a time.")
		return
	}
	known, err := s.st.Known(r.Context(), in.IDs)
	if err != nil {
		s.storeErr(w, err)
		return
	}
	ok(w, map[string]any{"known": known})
}

func (s *Server) calendarDone(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Done []struct {
			ID      int64  `json:"id"`
			EventID string `json:"event_id"`
		} `json:"done"`
	}
	if !read(w, r, &in, 64<<10) {
		return
	}
	for _, d := range in.Done {
		if err := s.st.CalendarDone(r.Context(), d.ID, d.EventID); err != nil && err != store.ErrNotFound {
			s.storeErr(w, err)
			return
		}
	}
	cal, err := s.st.PendingCalendar(r.Context())
	if err != nil {
		s.storeErr(w, err)
		return
	}
	ok(w, map[string]any{"calendar": cal})
}

func (s *Server) summary(w http.ResponseWriter, r *http.Request) {
	sum, err := s.st.WeeklySummary(r.Context(), s.cfg.Origin)
	if err != nil {
		s.storeErr(w, err)
		return
	}
	ok(w, sum)
}
