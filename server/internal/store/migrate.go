package store

import (
	"database/sql"
	"fmt"

	"github.com/JusJos/callback/internal/classify"
)

// Columns added after the first release. SQLite can't "ADD COLUMN IF NOT EXISTS", so look first.
var added = []struct{ table, col, def string }{
	// The mail's text, kept on your server so you can read it in the app and so it can be read again when
	// the rules get better. Every mail the collector sends is one its job searches matched.
	{"messages", "body", "TEXT NOT NULL DEFAULT ''"},
	{"messages", "headline", "TEXT NOT NULL DEFAULT ''"}, // what happened, in a few words
	{"messages", "gist", "TEXT NOT NULL DEFAULT ''"},     // the sentence of the mail that says it
	// Why a mail isn't in your job list: parser (the rules), alert (a job alert or ad), rule (you said mails
	// like it aren't jobs), you (you said this one isn't). Empty for job mails.
	{"messages", "leftout", "TEXT NOT NULL DEFAULT ''"},
	{"messages", "by_you", "INTEGER NOT NULL DEFAULT 0"},  // you placed it: reading it again never moves it
	{"messages", "version", "INTEGER NOT NULL DEFAULT 0"}, // the rules that read it
	// 0: the server never kept its text (read before it did); 1: it has it; 2: gone from Gmail
	{"messages", "fetched", "INTEGER NOT NULL DEFAULT 0"},
	{"applications", "role_by_you", "INTEGER NOT NULL DEFAULT 0"},
	{"companies", "domain_by_you", "INTEGER NOT NULL DEFAULT 0"}, // you typed the website: never replaced
}

func migrate(db *sql.DB) error {
	for _, a := range added {
		var n int
		if err := db.QueryRow(fmt.Sprintf("SELECT COUNT(*) FROM pragma_table_info('%s') WHERE name = ?", a.table), a.col).Scan(&n); err != nil {
			return err
		}
		if n == 0 {
			if _, err := db.Exec(fmt.Sprintf("ALTER TABLE %s ADD COLUMN %s %s", a.table, a.col, a.def)); err != nil {
				return err
			}
		}
	}
	var done int
	db.QueryRow("SELECT COUNT(*) FROM settings WHERE key = 'migrated'").Scan(&done)
	if done == 0 {
		if err := first(db); err != nil {
			return err
		}
	}
	db.QueryRow("SELECT COUNT(*) FROM settings WHERE key = 'enrich_v2'").Scan(&done)
	if done == 0 {
		// The first lookups took any namesake with a website ("Zepto" the code library). Look again with the
		// stricter rules, keeping websites that the company's own mails came from.
		for _, q := range []string{
			`UPDATE companies SET domain = '' WHERE domain_by_you = 0 AND wikidata <> '' AND domain <> '' AND NOT EXISTS (
				SELECT 1 FROM messages m JOIN applications a ON a.id = m.application_id WHERE a.company_id = companies.id
				AND (lower(m.sender) LIKE '%@' || companies.domain || '%' OR lower(m.sender) LIKE '%.' || companies.domain || '%'))`,
			`UPDATE companies SET logo = '' WHERE domain = ''`,
			`UPDATE companies SET wikidata = '', size = '', industry = '', kind = '' WHERE domain_by_you = 0 AND wikidata <> ''`,
			// everyone gets the sharper logos; the old one shows until the new one is in
			`UPDATE companies SET enriched_at = NULL`,
			`INSERT OR IGNORE INTO settings(key, value) VALUES ('enrich_v2', '1')`,
		} {
			if _, err := db.Exec(q); err != nil {
				return err
			}
		}
	}
	db.QueryRow("SELECT COUNT(*) FROM settings WHERE key = 'roles_v3'").Scan(&done)
	if done == 0 {
		if err := tidyRoles(db); err != nil {
			return err
		}
	}
	db.QueryRow("SELECT COUNT(*) FROM settings WHERE key = 'marks_once'").Scan(&done)
	if done == 0 {
		if err := dedupeMarks(db); err != nil {
			return err
		}
	}
	return nil
}

// Before marks were kept to one per change, every tap of the same status added a line. Keep the first of a run.
func dedupeMarks(db *sql.DB) error {
	rows, err := db.Query(`SELECT id, application_id, status FROM events WHERE note IN ('Marked applied', 'Marked assessment',
		'Marked interview', 'Marked offer', 'Marked rejected', 'Withdrew') ORDER BY application_id, at, id`)
	if err != nil {
		return err
	}
	var drop []int64
	prevApp, prevStatus := int64(-1), ""
	for rows.Next() {
		var id, app int64
		var st string
		if err := rows.Scan(&id, &app, &st); err != nil {
			rows.Close()
			return err
		}
		if app == prevApp && st == prevStatus {
			drop = append(drop, id)
		}
		prevApp, prevStatus = app, st
	}
	rows.Close()
	for _, id := range drop {
		if _, err := db.Exec("DELETE FROM events WHERE id = ?", id); err != nil {
			return err
		}
	}
	_, err = db.Exec("INSERT OR IGNORE INTO settings(key, value) VALUES ('marks_once', '1')")
	return err
}

// Roles counted as yours were sometimes the old rules' guess sent back by the answer form. Tidy them; one that
// isn't a job title at all is given back to the mails to say.
// (roles_v3: again, now that a title broken over lines is cut to the line that names the job.)
func tidyRoles(db *sql.DB) error {
	rows, err := db.Query("SELECT id, role FROM applications WHERE role_by_you = 1")
	if err != nil {
		return err
	}
	type fix struct {
		id   int64
		role string
	}
	var fixes []fix
	for rows.Next() {
		var f fix
		if err := rows.Scan(&f.id, &f.role); err != nil {
			rows.Close()
			return err
		}
		fixes = append(fixes, f)
	}
	rows.Close()
	for _, f := range fixes {
		clean := classify.CleanRole(f.role)
		var err error
		switch {
		case !classify.LooksLikeRole(clean):
			_, err = db.Exec("UPDATE applications SET role_by_you = 0 WHERE id = ?", f.id)
		case clean != f.role:
			_, err = db.Exec("UPDATE applications SET role = ?, role_key = ?, role_type = ? WHERE id = ?", clean, RoleKey(clean), classify.RoleType(clean), f.id)
		}
		if err != nil {
			return err
		}
	}
	_, err = db.Exec("INSERT OR IGNORE INTO settings(key, value) VALUES ('roles_v3', '1')")
	return err
}

func first(db *sql.DB) error {
	// What you decided before these columns existed.
	for _, q := range []string{
		// you said which company or which application
		`UPDATE messages SET by_you = 1 WHERE application_id IS NOT NULL AND id IN
			(SELECT message_id FROM questions WHERE kind IN ('company', 'which') AND answered_at IS NOT NULL AND message_id IS NOT NULL)`,
		// you typed the role
		`UPDATE applications SET role_by_you = 1 WHERE role <> '' AND id IN
			(SELECT application_id FROM questions WHERE kind = 'role' AND answered_at IS NOT NULL AND application_id IS NOT NULL)`,
		// you said "not a job mail" (it had a question, now answered, and isn't a job)
		`UPDATE messages SET leftout = 'you' WHERE job = 0 AND id IN
			(SELECT message_id FROM questions WHERE answered_at IS NOT NULL AND message_id IS NOT NULL)`,
		`CREATE INDEX IF NOT EXISTS messages_fetch ON messages(fetched, received_at)`,
		`CREATE INDEX IF NOT EXISTS messages_received ON messages(received_at)`,
		`INSERT OR IGNORE INTO settings(key, value) VALUES ('migrated', '1')`,
	} {
		if _, err := db.Exec(q); err != nil {
			return err
		}
	}
	return nil
}
