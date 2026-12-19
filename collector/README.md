# Connect Gmail to Callback

A small script that runs in your own Google account. Every 15 minutes it looks for job mail (application
received, assessment, interview, offer, rejection) and sends just those mails to your Callback server.
Nothing else in your inbox is sent anywhere.

What it can do, and nothing more:

| Permission | Why |
|---|---|
| Read Gmail (read-only) | Find job mail. It cannot send, delete or change mail. |
| Add calendar events | Put interview times on your calendar. |
| Connect to an outside service | Talk to your Callback server. |
| Run on a schedule | Every 15 minutes, and Monday 9 am. |
| Send mail as you | The Monday summary, to you only. |

It's free: it runs on Google's Apps Script, which comes with every Google account.

## Set up (about 5 minutes)

1. In Callback, open **Settings → Connect Gmail** and copy the address and the key (it starts with `cb_`).
2. Open [script.google.com](https://script.google.com) and click **New project**. Name it *Callback*.
3. Click the gear (**Project Settings**) and tick **Show "appsscript.json" manifest file in editor**.
4. Back in the editor (**< >**):
   - open `appsscript.json` and replace everything in it with the [appsscript.json](appsscript.json) here;
   - open `Code.gs` and replace everything in it with the [Code.gs](Code.gs) here.
5. At the top of `Code.gs`, paste your address and key between the quotes:
   ```js
   const CALLBACK_URL = 'https://jobs.example.com';
   const CALLBACK_KEY = 'cb_...';
   ```
6. Click **Save**. Choose **start** in the function list next to **Run**, then click **Run**.
7. Google asks you to allow it. Because it's your own script, Google shows *"Google hasn't verified this
   app"*: click **Advanced**, then **Go to Callback (unsafe)**, then **Allow**.
8. The log at the bottom says **Connected**. You can now clear the key from the top of the file (it's kept in
   the project's settings).

The first run reads your older mail in pieces, newest first, back to the date in Callback's settings (1 Jan
2025 to start with). A year of mail usually takes a few runs, about an hour. Run **status** any time to see
how far it has got.

## Change or stop

- **Stop:** run **stop**. Your applications stay in Callback.
- **New key:** make one in Callback, paste it at the top, run **start** again.
- **Scan from an earlier date:** change it in Callback's settings, then in Apps Script open **Project
  Settings → Script properties**, delete `backfill_before` and `backfill_done`, and run **start**.

## Limits

Google lets a free account's scripts run for 90 minutes a day and read 20,000 mails a day. This uses a few
minutes a day after the first pass.

## Test it without Google

`test/harness.js` runs `Code.gs` against a real Callback server with stand-ins for Gmail and Calendar:

```sh
cd server && go build -o callback ./cmd/callback
CALLBACK_DATA=/tmp/cb ./callback key          # prints a key
CALLBACK_DATA=/tmp/cb ./callback &            # starts the server on :8080
node ../collector/test/harness.js ../collector/Code.gs http://127.0.0.1:8080 cb_...
```
