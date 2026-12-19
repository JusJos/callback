package store

import (
	"database/sql"
	"fmt"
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
	if done > 0 {
		return nil
	}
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
		`INSERT INTO settings(key, value) VALUES ('migrated', '1')`,
	} {
		if _, err := db.Exec(q); err != nil {
			return err
		}
	}
	return nil
}
