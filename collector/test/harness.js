// Runs collector/Code.gs against a real Callback server with fake Google services.
// usage: node collector/test/harness.js collector/Code.gs http://127.0.0.1:8080 cb_yourkey
// (start the server first; make a key with `callback key`)
const fs = require('fs');
const vm = require('vm');
const { execFileSync } = require('child_process');

const [codePath, base, key, dbPath] = process.argv.slice(2); // dbPath: the server's database, for the resend check
const day = 86400 * 1000;
const now = Date.now();
const fmt = (d) => d.toLocaleDateString('en-GB', { day: 'numeric', month: 'long', year: 'numeric', timeZone: 'Asia/Kolkata' });
// Gmail over HTTP gives base64url text; Apps Script's Gmail service gives the bytes (signed, as Java has them).
const b64 = (s) => Buffer.from(s, 'utf8').toString('base64url');
const bytes = (s) => Array.from(Buffer.from(s, 'utf8'), (b) => (b > 127 ? b - 256 : b));

function mail(id, thread, at, from, subject, parts) {
  return { id, threadId: thread, internalDate: String(at), snippet: subject,
    payload: { mimeType: 'multipart/alternative', headers: [{ name: 'From', value: from }, { name: 'Subject', value: subject }], parts } };
}
const interviewDay = new Date(now + 9 * day);
const mails = [
  mail('a1', 't1', now - 40 * day, 'Orbitly Careers <no-reply@orbitly.io>', 'Thank you for applying to Orbitly',
    [{ mimeType: 'text/plain', body: { data: bytes('Hi, thanks for applying for the Software Engineer, Platform role at Orbitly. We will review your application – the team in Bengaluru.') } }]),
  mail('a2', 't2', now - 3 * day, 'Orbitly Careers <no-reply@orbitly.io>', 'Interview invitation – Software Engineer, Platform',
    [{ mimeType: 'text/html', body: { data: bytes('<html><head><style>p{}</style></head><body><p>We would like to invite you to an interview for the Software Engineer, Platform role on ' + fmt(interviewDay) + ' at 3:00 PM IST on Google Meet.</p></body></html>') } }]),
  mail('b1', 't3', now - 20 * day, 'Peregrine Pay <no-reply@greenhouse.io>', 'Your application to Peregrine Pay',
    [{ mimeType: 'text/plain', body: { data: bytes('Thank you for your interest in the Backend Engineer position at Peregrine Pay. Unfortunately, we will not be moving forward with your application.') } }]),
  mail('c1', 't4', now - 300 * day, 'Talent <careers@zephyrhealth.com>', 'Application received',
    [{ mimeType: 'text/plain', body: { data: b64('We have received your application for Data Engineer at Zephyr Health.') } },
     { mimeType: 'text/calendar', filename: 'invite.ics', body: { attachmentId: 'x' } }]),
  mail('d1', 't5', now - 2 * day, 'LinkedIn Job Alerts <jobs-noreply@linkedin.com>', '30 new jobs for software engineer',
    [{ mimeType: 'text/plain', body: { data: b64('Jobs you may be interested in. See all jobs.') } }]),
  // a part that can't be read: the mail still goes, with its snippet
  mail('e1', 't6', now - 5 * day, 'Kestrel Analytics <careers@kestrelanalytics.com>', 'Thank you for applying to Kestrel Analytics',
    [{ mimeType: 'text/plain', body: { data: 'not base64, at all!' } }]),
  // found by the search, deleted before it is read
  mail('gone', 't7', now - 6 * day, 'Someone <a@b.example>', 'Thanks for applying', []),
];
// enough other mail that one minute of Gmail's allowance isn't enough (150 x 60 units)
for (let i = 1; i <= 150; i++) {
  mails.push(mail('n' + i, 'tn' + i, now - (i % 50 + 1) * day - i * 1000, 'News <news@example.com>', 'Weekly digest ' + i,
    [{ mimeType: 'text/plain', body: { data: bytes('Nothing about jobs here, issue ' + i + '.') } }]));
}

// Gmail's allowance, as Google enforces it: 6,000 units a minute per person; a search 5, a whole mail 60
let clock = now, slept = 0, units = [], refused = 0, failOnce = { b1: true };
function spend(cost, what) {
  units = units.filter((u) => u.at > clock - 60000);
  if (units.reduce((n, u) => n + u.n, 0) + cost > 6000) {
    refused++;
    throw new Error("GoogleJsonResponseException: API call to gmail.users.messages." + what + " failed with error: Quota exceeded for quota metric 'Total Query Cost' and limit 'Units per minute per user' of service 'gmail.googleapis.com'");
  }
  units.push({ at: clock, n: cost });
}
class FakeDate extends Date {
  constructor(...a) { if (a.length) super(...a); else super(clock); }
  static now() { return clock; }
}
let gets = 0, posts = 0;

function search(q) {
  const after = /after:(\d+)/.exec(q), before = /before:(\d+)/.exec(q);
  return mails.filter((m) => {
    const t = Number(m.internalDate) / 1000;
    return (!after || t > Number(after[1])) && (!before || t < Number(before[1]));
  });
}

const store = {};
const cache = {};
const events = [];
const sent = [];
const posted = {};
const triggers = [];
const chain = (name) => { const t = { getHandlerFunction: () => name }; const c = { timeBased: () => c, everyMinutes: () => c, onWeekDay: () => c, atHour: () => c, create: () => { triggers.push(t); return t; } }; return c; };

const g = {
  console,
  Date: FakeDate,
  PropertiesService: { getScriptProperties: () => ({
    getProperty: (k) => (k in store ? store[k] : null), setProperty: (k, v) => { store[k] = String(v); },
    setProperties: (o) => Object.entries(o).forEach(([k, v]) => { store[k] = String(v); }), getProperties: () => ({ ...store }),
    deleteProperty: (k) => { delete store[k]; } }) },
  CacheService: { getScriptCache: () => ({ getAll: (ks) => Object.fromEntries(ks.filter((k) => k in cache).map((k) => [k, cache[k]])), putAll: (o) => Object.assign(cache, o) }) },
  LockService: { getScriptLock: () => ({ tryLock: () => true, releaseLock: () => {} }) },
  ScriptApp: { WeekDay: { MONDAY: 'MONDAY' }, getProjectTriggers: () => triggers.slice(), deleteTrigger: (t) => triggers.splice(triggers.indexOf(t), 1), newTrigger: chain },
  Utilities: {
    sleep: (ms) => { clock += ms; slept += ms; },
    // strict, like the real one: anything but padded base64url text is "Could not decode string."
    base64DecodeWebSafe: (d) => {
      if (typeof d !== 'string' || !/^[A-Za-z0-9_-]*={0,2}$/.test(d) || d.length % 4 !== 0) throw new Error('Exception: Could not decode string.');
      return Array.from(Buffer.from(d, 'base64url'), (b) => (b > 127 ? b - 256 : b));
    },
    newBlob: (b) => ({ getDataAsString: () => Buffer.from(Array.isArray(b) ? b.map((x) => x & 255) : b).toString('utf8') }),
  },
  Gmail: { Users: {
    getProfile: () => ({ emailAddress: 'me@example.com' }),
    Messages: {
      list: (me, o) => {
        if ('pageToken' in o && o.pageToken === undefined) throw new Error('undefined pageToken');
        spend(5, 'list');
        clock += 200;
        return { messages: search(o.q).map((m) => ({ id: m.id, threadId: m.threadId })) };
      },
      get: (me, id, o) => {
        spend(o && o.format === 'full' ? 60 : 20, 'get');
        clock += 150;
        if (failOnce[id]) { delete failOnce[id]; throw new Error('GoogleJsonResponseException: API call to gmail.users.messages.get failed with error: Backend Error'); }
        if (id === 'gone') throw new Error('GoogleJsonResponseException: API call to gmail.users.messages.get failed with error: Requested entity was not found.');
        gets++;
        return mails.find((m) => m.id === id);
      } } } },
  Calendar: { Events: {
    list: (cal, o) => ({ items: events.filter((e) => 'callback=' + e.extendedProperties.private.callback === o.privateExtendedProperty) }),
    insert: (ev) => { ev.id = 'ev' + (events.length + 1); events.push(ev); return ev; } } },
  MailApp: { sendEmail: (m) => sent.push(m) },
  UrlFetchApp: { fetch: (url, o) => {
    if (o.method === 'post') posts++;
    if (/\/api\/collect$/.test(url)) JSON.parse(o.payload).messages.forEach((m) => { posted[m.id] = m; });
    const args = ['-s', '-X', o.method.toUpperCase(), '-H', 'Authorization: ' + o.headers.Authorization, '-w', '\n%{http_code}', url];
    if (o.payload) args.push('-H', 'Content-Type: ' + o.contentType, '--data-binary', '@-');
    const out = execFileSync('curl', args, { input: o.payload || '' }).toString();
    const i = out.lastIndexOf('\n');
    return { getResponseCode: () => Number(out.slice(i + 1)), getContentText: () => out.slice(0, i) };
  } },
};
let src = fs.readFileSync(codePath, 'utf8')
  .replace("const CALLBACK_URL = '';", "const CALLBACK_URL = '" + base + "';")
  .replace("const CALLBACK_KEY = '';", "const CALLBACK_KEY = '" + key + "';");
vm.createContext(g);
vm.runInContext(src + '\nthis.start = start; this.sync = sync; this.weekly = weekly; this.status = status;', g);

const check = (ok, what) => { console.log((ok ? 'PASS ' : 'FAIL ') + what); if (!ok) process.exitCode = 1; };

g.start();
check(triggers.map((t) => t.getHandlerFunction()).sort().join() === 'sync,weekly', 'schedule set: ' + triggers.map((t) => t.getHandlerFunction()));
check(store.backfill_done === '1', 'old mail read back to scan_since');
check(gets === mails.length - 1, 'every matching mail read once, the deleted one skipped (' + gets + ' of ' + mails.length + ')');
check(Object.keys(posted).length === mails.length - 1, 'all of them sent: ' + Object.keys(posted).length);
check(refused === 0 && slept >= 30000, 'kept under Gmail\'s per-minute allowance: waited ' + Math.round(slept / 1000) + ' s, refused ' + refused + ' time(s)');
check(posted.b1 && /Peregrine Pay/.test(posted.b1.body), 'a mail Gmail failed once was read on the retry, not skipped');
check(posted.a1 && posted.a1.body.includes('role at Orbitly. We will review your application – the team in Bengaluru.'), 'whole text from Gmail\'s bytes, accents and all: ' + (posted.a1 && posted.a1.body.slice(-40)));
check(posted.a2 && /Google Meet/.test(posted.a2.body) && !/<p>|style/.test(posted.a2.body), 'HTML mail read as text');
check(posted.c1 && /Zephyr Health/.test(posted.c1.body) && posted.c1.has_invite, 'base64 text read too, invite noticed');
check(posted.e1 && posted.e1.body === 'Thank you for applying to Kestrel Analytics', 'a part that can\'t be read falls back to the preview');
check(events.length === 1 && /Orbitly/.test(events[0].summary), 'interview on the calendar: ' + (events[0] && events[0].summary + ' ' + events[0].start.dateTime));
const p1 = posts;
g.sync();
check(gets === mails.length - 1, 'second run reads nothing again (' + gets + ')');
check(events.length === 1, 'no duplicate calendar event');
g.weekly();
check(sent.length === 1 && sent[0].to === 'me@example.com' && /<html|<table|<div/i.test(sent[0].htmlBody), 'Monday summary mailed to self: ' + (sent[0] && sent[0].subject));
// a new version reads the old mail again; Callback already has it, so nothing is fetched twice
for (const k of Object.keys(cache)) delete cache[k];
store.version = '1';
clock += 15 * 60000;
const before = gets;
g.sync();
check(store.version !== '1' && store.backfill_done === '1', 'new version read the old mail again');
check(gets === before, 'mails Callback has are skipped without reading them (' + (gets - before) + ' read)');
// mails the server read before it kept their text: it asks for them once, and one has since gone from Gmail
if (dbPath) {
  execFileSync('python', ['-c', `import sqlite3,sys
c=sqlite3.connect(sys.argv[1])
c.execute("UPDATE messages SET fetched=0, body='' WHERE id IN ('a1','b1')")
c.execute("INSERT INTO messages(id, received_at, job, fetched) VALUES ('gone', '2026-01-01T00:00:00Z', 0, 0)")
c.commit()`, dbPath]);
  clock += 15 * 60000;
  const was = gets;
  g.sync();
  check(gets === was + 2, 'mails kept without text are sent again (' + (gets - was) + ' read)');
  const left = execFileSync('python', ['-c', `import sqlite3,sys
c=sqlite3.connect(sys.argv[1])
print(c.execute("SELECT group_concat(id || '=' || fetched) FROM messages WHERE id IN ('a1','b1','gone') ORDER BY id").fetchone()[0])`, dbPath]).toString().trim();
  check(/a1=1/.test(left) && /b1=1/.test(left) && /gone=2/.test(left), 'server has their text now, and knows the deleted one is gone: ' + left);
  clock += 15 * 60000;
  const again = gets;
  g.sync();
  check(gets === again, 'and never asks again (' + (gets - again) + ' read)');
}
g.status();
console.log('posts', p1, '->', posts);
