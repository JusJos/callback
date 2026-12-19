package demo

import (
	"context"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/JusJos/callback/internal/classify"
	"github.com/JusJos/callback/internal/store"
)

var now = time.Date(2026, 12, 19, 18, 0, 0, 0, store.Zone)

// Every made-up mail must read the way a real one would: a job, the full company name, a clean role.
func TestMailsClassify(t *testing.T) {
	names := map[string]bool{}
	for _, c := range companies {
		names[classify.NameKey(c.name)] = true
	}
	for _, m := range Mails(now) {
		r := classify.Classify(m)
		if !r.Job {
			t.Errorf("%s not a job: %q / %q", m.ID, m.From, m.Subject)
			continue
		}
		if strings.Contains(m.From, "gmail.com") {
			continue // the one that asks which company
		}
		if !names[classify.NameKey(r.Company)] {
			t.Errorf("%s company %q (from %s): %q / %q", m.ID, r.Company, r.CompanyFrom, m.From, m.Subject)
		}
		if r.Role != "" && (strings.Contains(r.Role, " and ") || len(r.Role) > 40) {
			t.Errorf("%s role %q", m.ID, r.Role)
		}
	}
}

func TestSeed(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "d.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	st.Now = func() time.Time { return now }
	ctx := context.Background()
	if err := Seed(ctx, st, filepath.Join(t.TempDir(), "logos"), now); err != nil {
		t.Fatal(err)
	}
	if err := Seed(ctx, st, t.TempDir(), now); err == nil {
		t.Error("seeded twice")
	}
	cos, _ := st.Companies(ctx, "")
	for _, a := range cos {
		if a.Logo == "" || a.Kind == "" {
			t.Errorf("%s has no logo or type", a.Name)
		}
		for _, b := range cos {
			if a.ID != b.ID && strings.HasPrefix(classify.NameKey(b.Name), classify.NameKey(a.Name)) {
				t.Errorf("one company twice: %q and %q", a.Name, b.Name)
			}
		}
	}
	d, err := st.Dashboard(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if d.Offers != 1 || len(d.Upcoming) != 3 || d.Questions != 2 || d.Total < 150 {
		t.Errorf("offers %d, upcoming %d, questions %d, total %d", d.Offers, len(d.Upcoming), d.Questions, d.Total)
	}
	if d.Week.Done == 0 || d.Week.Done >= d.Week.Goal {
		t.Errorf("this week %d of %d", d.Week.Done, d.Week.Goal)
	}
}
