// Runs collector/Code.gs against a real Callback server with fake Google services.
// usage: node collector/test/harness.js collector/Code.gs http://127.0.0.1:8080 cb_yourkey
// (start the server first; make a key with `callback key`)
const fs = require('fs');
const vm = require('vm');
const { execFileSync } = require('child_process');

const [codePath, base, key] = process.argv.slice(2);
const day = 86400 * 1000;
const now = Date.now();
const fmt = (d) => d.toLocaleDateString('en-GB', { day: 'numeric', month: 'long', year: 'numeric', timeZone: 'Asia/Kolkata' });
const b64 = (s) => Buffer.from(s, 'utf8').toString('base64url');

function mail(id, thread, at, from, subject, parts) {
  return { id, threadId: thread, internalDate: String(at), snippet: subject,
    payload: { mimeType: 'multipart/alternative', headers: [{ name: 'From', value: from }, { name: 'Subject', value: subject }], parts } };
}
const interviewDay = new Date(now + 9 * day);
const mails = [
  mail('a1', 't1', now - 40 * day, 'Orbitly Careers <no-reply@orbitly.io>', 'Thank you for applying to Orbitly',
    [{ mimeType: 'text/plain', body: { data: b64('Hi, thanks for applying for the Software Engineer, Platform role at Orbitly. We will review your application.') } }]),
  mail('a2', 't2', now - 3 * day, 'Orbitly Careers <no-reply@orbitly.io>', 'Interview invitation – Software Engineer, Platform',
    [{ mimeType: 'text/html', body: { data: b64('<html><head><style>p{}</style></head><body><p>We would like to invite you to an interview for the Software Engineer, Platform role on ' + fmt(interviewDay) + ' at 3:00 PM IST on Google Meet.</p></body></html>') } }]),
  mail('b1', 't3', now - 20 * day, 'Peregrine Pay <no-reply@greenhouse.io>', 'Your application to Peregrine Pay',
    [{ mimeType: 'text/plain', body: { data: b64('Thank you for your interest in the Backend Engineer position at Peregrine Pay. Unfortunately, we will not be moving forward with your application.') } }]),
  mail('c1', 't4', now - 300 * day, 'Talent <careers@zephyrhealth.com>', 'Application received',
    [{ mimeType: 'text/plain', body: { data: b64('We have received your application for Data Engineer at Zephyr Health.') } },
     { mimeType: 'text/calendar', filename: 'invite.ics', body: { attachmentId: 'x' } }]),
  mail('d1', 't5', now - 2 * day, 'LinkedIn Job Alerts <jobs-noreply@linkedin.com>', '30 new jobs for software engineer',
    [{ mimeType: 'text/plain', body: { data: b64('Jobs you may be interested in. See all jobs.') } }]),
];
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
const triggers = [];
const chain = (name) => { const t = { getHandlerFunction: () => name }; const c = { timeBased: () => c, everyMinutes: () => c, onWeekDay: () => c, atHour: () => c, create: () => { triggers.push(t); return t; } }; return c; };

const g = {
  console,
  PropertiesService: { getScriptProperties: () => ({
    getProperty: (k) => (k in store ? store[k] : null), setProperty: (k, v) => { store[k] = String(v); },
    setProperties: (o) => Object.entries(o).forEach(([k, v]) => { store[k] = String(v); }), getProperties: () => ({ ...store }) }) },
  CacheService: { getScriptCache: () => ({ getAll: (ks) => Object.fromEntries(ks.filter((k) => k in cache).map((k) => [k, cache[k]])), putAll: (o) => Object.assign(cache, o) }) },
  LockService: { getScriptLock: () => ({ tryLock: () => true, releaseLock: () => {} }) },
  ScriptApp: { WeekDay: { MONDAY: 'MONDAY' }, getProjectTriggers: () => triggers.slice(), deleteTrigger: (t) => triggers.splice(triggers.indexOf(t), 1), newTrigger: chain },
  Utilities: { sleep: () => {}, base64DecodeWebSafe: (d) => Buffer.from(d, 'base64url'), newBlob: (b) => ({ getDataAsString: () => Buffer.from(b).toString('utf8') }) },
  Gmail: { Users: {
    getProfile: () => ({ emailAddress: 'me@example.com' }),
    Messages: {
      list: (me, o) => { if ('pageToken' in o && o.pageToken === undefined) throw new Error('undefined pageToken'); return { messages: search(o.q).map((m) => ({ id: m.id, threadId: m.threadId })) }; },
      get: (me, id) => { gets++; return mails.find((m) => m.id === id); } } } },
  Calendar: { Events: {
    list: (cal, o) => ({ items: events.filter((e) => 'callback=' + e.extendedProperties.private.callback === o.privateExtendedProperty) }),
    insert: (ev) => { ev.id = 'ev' + (events.length + 1); events.push(ev); return ev; } } },
  MailApp: { sendEmail: (m) => sent.push(m) },
  UrlFetchApp: { fetch: (url, o) => {
    if (o.method === 'post') posts++;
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
check(gets === mails.length, 'every matching mail read once (' + gets + ')');
check(events.length === 1 && /Orbitly/.test(events[0].summary), 'interview on the calendar: ' + (events[0] && events[0].summary + ' ' + events[0].start.dateTime));
const p1 = posts;
g.sync();
check(gets === mails.length, 'second run reads nothing again (' + gets + ')');
check(events.length === 1, 'no duplicate calendar event');
g.weekly();
check(sent.length === 1 && sent[0].to === 'me@example.com' && /<html|<table|<div/i.test(sent[0].htmlBody), 'Monday summary mailed to self: ' + (sent[0] && sent[0].subject));
g.status();
console.log('posts', p1, '->', posts);
