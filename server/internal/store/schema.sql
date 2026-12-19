-- Applied at every start; every statement is safe to run again.

CREATE TABLE IF NOT EXISTS companies (
  id          INTEGER PRIMARY KEY,
  name        TEXT NOT NULL,
  key         TEXT NOT NULL UNIQUE,          -- the name without case, spaces or "Inc." (classify.NameKey)
  domain      TEXT NOT NULL DEFAULT '',
  kind        TEXT NOT NULL DEFAULT '',      -- what you tag it: Product, Service, Startup, MNC, Fintech...
  size        TEXT NOT NULL DEFAULT '',      -- Startup, Mid-size, Large (from Wikidata's employee count)
  industry    TEXT NOT NULL DEFAULT '',
  logo        TEXT NOT NULL DEFAULT '',      -- file name in the logo folder, once fetched
  wikidata    TEXT NOT NULL DEFAULT '',
  enriched_at TEXT,                          -- when logo and facts were last looked up
  created_at  TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS companies_domain ON companies(domain) WHERE domain <> '';

-- What you taught it: mails from this sender, this domain or this hiring-system slug are this company.
CREATE TABLE IF NOT EXISTS rules (
  kind       TEXT NOT NULL,                  -- sender, domain, slug, name
  key        TEXT NOT NULL,
  company_id INTEGER NOT NULL REFERENCES companies(id) ON DELETE CASCADE,
  PRIMARY KEY (kind, key)
);

CREATE TABLE IF NOT EXISTS applications (
  id           INTEGER PRIMARY KEY,
  company_id   INTEGER NOT NULL REFERENCES companies(id),
  role         TEXT NOT NULL DEFAULT '',
  role_key     TEXT NOT NULL DEFAULT '',
  role_type    TEXT NOT NULL DEFAULT '',
  job_id       TEXT NOT NULL DEFAULT '',
  source       TEXT NOT NULL DEFAULT '',
  stage        TEXT NOT NULL DEFAULT 'applied', -- furthest reached: applied, assessment, interview, offer
  status       TEXT NOT NULL DEFAULT 'applied', -- now: the stage, or rejected, withdrawn
  applied_on   TEXT NOT NULL,                   -- YYYY-MM-DD, your time zone
  last_mail_at TEXT,                            -- the latest mail about it (nudges, ghosting)
  heard_back   INTEGER NOT NULL DEFAULT 0,      -- any reply beyond the "thanks for applying"
  first_reply_at TEXT,
  manual       INTEGER NOT NULL DEFAULT 0,
  salary       TEXT NOT NULL DEFAULT '',
  location     TEXT NOT NULL DEFAULT '',
  work_mode    TEXT NOT NULL DEFAULT '',        -- Remote, Hybrid, Onsite
  referral     TEXT NOT NULL DEFAULT '',
  recruiter    TEXT NOT NULL DEFAULT '',
  job_url      TEXT NOT NULL DEFAULT '',
  notes        TEXT NOT NULL DEFAULT '',
  snoozed_until TEXT,                           -- no nudge before this
  created_at   TEXT NOT NULL,
  updated_at   TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS applications_company ON applications(company_id);
CREATE INDEX IF NOT EXISTS applications_applied ON applications(applied_on);

-- Every mail the collector sent. A mail that is not about a job keeps only its id, so it is never read again.
CREATE TABLE IF NOT EXISTS messages (
  id             TEXT PRIMARY KEY,              -- Gmail's message id
  thread_id      TEXT NOT NULL DEFAULT '',
  application_id INTEGER REFERENCES applications(id) ON DELETE SET NULL,
  received_at    TEXT NOT NULL,
  job            INTEGER NOT NULL,
  status         TEXT NOT NULL DEFAULT '',
  subject        TEXT NOT NULL DEFAULT '',
  sender         TEXT NOT NULL DEFAULT '',
  snippet        TEXT NOT NULL DEFAULT '',      -- the first 240 characters
  parsed         TEXT NOT NULL DEFAULT '{}'     -- what classify found, to link it again after you answer
  -- more columns are added in migrate.go
);
CREATE INDEX IF NOT EXISTS messages_thread ON messages(thread_id) WHERE thread_id <> '';
CREATE INDEX IF NOT EXISTS messages_application ON messages(application_id);

-- What the mails couldn't say: which company, which role, which application, what time.
CREATE TABLE IF NOT EXISTS questions (
  id          INTEGER PRIMARY KEY,
  message_id  TEXT REFERENCES messages(id) ON DELETE CASCADE,
  application_id INTEGER REFERENCES applications(id) ON DELETE CASCADE,
  kind        TEXT NOT NULL,                  -- company, role, which, time
  choices     TEXT NOT NULL DEFAULT '[]',
  created_at  TEXT NOT NULL,
  answered_at TEXT
);
CREATE INDEX IF NOT EXISTS questions_open ON questions(answered_at) WHERE answered_at IS NULL;

CREATE TABLE IF NOT EXISTS interviews (
  id             INTEGER PRIMARY KEY,
  application_id INTEGER NOT NULL REFERENCES applications(id) ON DELETE CASCADE,
  message_id     TEXT REFERENCES messages(id) ON DELETE SET NULL,
  starts_at      TEXT NOT NULL,
  ends_at        TEXT NOT NULL,
  calendar_event TEXT NOT NULL DEFAULT '',    -- the Google Calendar event, once the collector made it
  on_calendar    INTEGER NOT NULL DEFAULT 0,  -- already there: the mail had an invite, or it was made
  UNIQUE (application_id, starts_at)
);

-- The timeline's own entries: things you did, not mails (added by hand, marked withdrawn, a note).
CREATE TABLE IF NOT EXISTS events (
  id             INTEGER PRIMARY KEY,
  application_id INTEGER NOT NULL REFERENCES applications(id) ON DELETE CASCADE,
  at             TEXT NOT NULL,
  status         TEXT NOT NULL DEFAULT '',
  note           TEXT NOT NULL DEFAULT ''
);

CREATE TABLE IF NOT EXISTS settings (key TEXT PRIMARY KEY, value TEXT NOT NULL);

-- Mails you said aren't about a job, as a pattern: this sender, or (for a job site that mails for everyone) this
-- sender with this kind of subject. Matching mails are left out, never dropped: "Left out" lists them.
CREATE TABLE IF NOT EXISTS notjob (
  key        TEXT PRIMARY KEY,               -- sender:<address> or shape:<address>|<subject without names or numbers>
  created_at TEXT NOT NULL
);

-- Sign-in: passkeys, sessions, and the collector's key. Secrets are stored only as hashes.
CREATE TABLE IF NOT EXISTS passkeys (
  id         TEXT PRIMARY KEY,                -- the credential id, base64url
  data       TEXT NOT NULL,                   -- webauthn.Credential as JSON (public key, counters)
  name       TEXT NOT NULL DEFAULT '',
  created_at TEXT NOT NULL,
  last_used  TEXT
);
CREATE TABLE IF NOT EXISTS sessions (
  hash       TEXT PRIMARY KEY,
  created_at TEXT NOT NULL,
  expires_at TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS keys (
  id         INTEGER PRIMARY KEY,
  hash       TEXT NOT NULL UNIQUE,
  name       TEXT NOT NULL,
  created_at TEXT NOT NULL,
  last_used  TEXT
);
