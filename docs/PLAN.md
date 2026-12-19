# Callback: plan

You apply, get a "thanks for applying" mail, forget, and only remember when the rejection arrives. Callback reads
the job mails in your Gmail and keeps every application in one place, company by company: applied, assessment,
interview, offer, rejected. When a mail doesn't say which company or role it is about, it asks you once and learns.

Everything is free: Google Apps Script in your own account, a small Go server on an Always Free cloud VM, SQLite.

## How it fits together

```
Gmail ──► Apps Script (your Google account, every 15 min)
            searches for job mails only, sends just those
              ──► Callback server (Go, SQLite)
                    classify: job or not, status, company, role, interview time
                    link: which application this mail belongs to
                    can't tell? ──► "Needs you" question, answer once, it learns
              ◄── interviews to put on your calendar, weekly summary to mail you
        Web app (PWA, phone + laptop): dashboard, companies, needs you, stats
```

* **Why Apps Script.** It runs inside your own Google account, so it needs no app review. A Gmail API app in testing
  mode gets refresh tokens that expire every 7 days, and the review that lifts that is paid. Apps Script also makes
  calendar events and sends the weekly mail for free.
* **Only job mails leave Gmail.** The script searches with a job query; the server keeps only the parsed fields and a
  short snippet, never the whole mail. A mail that turns out not to be about a job is remembered by id only.

## What the server works out from a mail

| | How |
|---|---|
| Job or not | Hiring systems (Greenhouse, Lever, Workday, Ashby, Darwinbox, Keka…), job sites (LinkedIn, Naukri…), phrases; job alerts and loan or college "applications" are left out |
| Status | Applied, Assessment, Interview, Offer, Rejected, or an update that moves nothing. A rejection wins over the "thank you for applying" in the same mail |
| Company | Your earlier answers, the hiring-system link (jobs.lever.co/acme), the subject or text ("your application to Acme"), the sender name ("Acme Recruiting"), the sender's own domain |
| Role | "for the Backend Engineer position", subject lines, the line above "Acme · Bengaluru" on LinkedIn |
| Interview time | A date and time in the text, with the time zone (IST by default) |
| Linking | Same Gmail thread; same company and role (or job id); the one open application at that company; otherwise it asks |

## Features

* Dashboard: applied, waiting, interviews, offers, rejections, response rate; the funnel; this week's goal and streak.
* Companies: logo, type, every application and a timeline of its mails.
* Needs you: questions the mails couldn't answer.
* Stats: by role type, company type, source; per week; days to a reply.
* Manual add; notes (salary, location, remote, referral, recruiter, link).
* Follow-up nudges: no reply in 14 days.
* Interviews added to Google Calendar.
* Weekly summary mail.
* Weekly goal and streak.
* Search, filters, CSV export.

## Steps

| # | Step | % |
|---|---|---|
| 1 | Classifier with tests (fictional mails) | 20 |
| 2 | Store: SQLite, linking, learning, questions | 35 |
| 3 | API, passkey sign-in, collector key | 50 |
| 4 | Apps Script collector: backfill, every 15 min, calendar, weekly mail | 60 |
| 5 | Web app in the chosen design | 85 |
| 6 | Company logos and types | 90 |
| 7 | Deploy files, README, demo with made-up data, end-to-end test | 100 |
