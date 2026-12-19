# Callback

You apply, get a "thanks for applying" mail, and forget. Weeks later a rejection arrives and only then do you
remember the company. Callback reads the job mails in your Gmail and keeps every application in one place,
company by company: applied, assessment, interview, offer, rejected. When a mail doesn't say which company or role
it's about, it asks you once and learns.

![Home: what's waiting, this week's goal, interviews coming up](docs/screens/home.png)

| | |
|---|---|
| ![Companies](docs/screens/companies.png) | ![Stats](docs/screens/stats.png) |

<p>
<img src="docs/screens/phone-home.png" width="260" alt="Home on a phone">
<img src="docs/screens/phone-needs-you.png" width="260" alt="A question: when is the interview?">
</p>

*All the data in these pictures is made up (`callback demo`).*

## What it does

* **Reads job mail only.** A small Apps Script in your own Google account searches Gmail every 15 minutes with a
  job query and sends just those mails. It has read-only Gmail access.
* **Works out each mail.** Job or not; the stage (applied, assessment, interview, offer, rejected); the company
  (from your earlier answers, the hiring-system link, the text, the sender); the role; the interview time. Then it
  links the mail to the right application and sums it up in a line.
* **Asks when it can't tell.** "Which company is this?" or "Which role?", answered once in *Needs you*, mostly by
  tapping a suggestion taken from the mail. The next mail from that sender is filed on its own.
* **Learns what isn't a job.** Say a mail isn't about a job and mails like it stay out. They're kept under
  *Left out*, never thrown away, and one tap brings a mail back.
* **Shows the whole picture.** A timeline of your mails (today, yesterday, and back), each with a short summary
  and the full mail a tap away; companies with logos, filterable on the home screen; stats by role type, company
  type, source and size; days to a reply; the funnel.
* **Keeps you going.** A weekly goal and streak, follow-up nudges after 14 days of silence, interviews added to
  Google Calendar, and a Monday summary mail.
* **Manual add, notes, search, filters, CSV export.** Notes hold salary, location, remote, referral, recruiter.

It's free to run: Apps Script comes with every Google account, the server is one small Go binary with SQLite, and
company facts come from Wikidata.

## How it fits together

```
Gmail ──► Apps Script (your account, every 15 min; read-only)
            sends only the mails its job search finds
              ──► Callback server (Go, SQLite)
                    classify ► link to an application ► or ask you
              ◄── interviews to put on your calendar, the Monday summary
        Web app (PWA, phone and laptop), signed in with a passkey
```

* **Apps Script, not a Gmail API app.** It runs inside your own account, so there's no app review, and no refresh
  token that expires every 7 days.
* **Your mail stays on your server.** The server keeps the text of the mails the job search finds, so you can read
  them in the app and so better rules can read them again. It runs on your own machine; nothing is shared.
* **No passwords.** Sign-in is a passkey; the collector uses its own key, stored hashed.

More in [docs/PLAN.md](docs/PLAN.md); the collector's set-up is in [collector/README.md](collector/README.md) and in
the app under *Settings*.

## Code

| Folder | What's there |
|---|---|
| `server/internal/classify` | Mail ► job or not, status, company, role, interview time. Rules, no AI; tested on made-up mails |
| `server/internal/store` | SQLite: applications, mails, linking, learning from answers, stats, CSV, weekly summary |
| `server/internal/api` | HTTP API, passkey sessions, collector endpoints, rate limits, security headers |
| `server/internal/enrich` | Company size, industry and logo from Wikidata and favicon services |
| `server/internal/demo` | 32 made-up companies and six months of mail, for the demo and the tests |
| `collector/` | The Apps Script: backfill, every 15 minutes, calendar, Monday mail; a Node harness tests it |
| `web/` | React app (Vite), built into the Go binary |
| `deploy/` | Running it next to Fold on one small server |

## Run it on your computer

Needs Go 1.27 and Node 24.

```sh
cd web && npm ci && npm run build          # builds into server/internal/web/dist
cd ../server
go run ./cmd/callback demo                 # optional: fill an empty data folder with made-up applications
CALLBACK_ENRICH=0 go run ./cmd/callback    # prints a set-up code; open http://localhost:8080
```

`npm run dev` in `web/` serves the app with hot reload and sends `/api` to the Go server on 8080.

Or with Docker: `docker build -t callback . && docker run -p 8080:8080 -v callback:/data callback`.

Settings (environment): `CALLBACK_ORIGIN` (the address you open it at; passkeys are tied to it), `CALLBACK_ADDR`,
`CALLBACK_DATA`, `CALLBACK_SETUP_CODE`, `CALLBACK_ENRICH=0` to skip look-ups, `CALLBACK_BACKUPS` (daily copies kept,
default 14).

## Tests

```sh
cd server && go test ./...                 # classifier, store, API, enrichment, demo data
node collector/test/harness.js collector/Code.gs <url> <key>   # the Apps Script, fake Google, real server
cd web && node e2e/look.mjs http://localhost:8080 <set-up code> shots   # every screen, phone and desktop
```

The end-to-end walk uses headless Chrome with a virtual passkey device and fails on any console or CSP error.

## Put it on a server

`deploy/update.sh` builds on your computer and ships one binary to a server that runs
[Fold](https://github.com/JusJos/hisaab)'s deploy; Fold's Caddy serves both over HTTPS.

```sh
CALLBACK_HOST=jobs.example.com SSH_KEY=~/.ssh/key bash deploy/update.sh ubuntu@server
```

It prints the set-up code the first time. Point a DNS record for the host at the server first.
