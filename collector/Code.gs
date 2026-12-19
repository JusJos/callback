/**
 * Callback collector: runs in your own Google account, finds job mails, and sends them to your Callback server.
 *
 * It can only READ Gmail (gmail.readonly), only add events to your calendar (calendar.events), and only send
 * mail as you to you (the Monday summary). Nothing goes anywhere except your Callback server.
 *
 * Set up: paste your Callback address and key below, run start() once, allow it. See README.md.
 */

const CALLBACK_URL = ''; // e.g. https://jobs.example.com
const CALLBACK_KEY = ''; // from Callback: Settings, Connect Gmail (starts with cb_)

const BATCH = 25;             // mails per request
const BODY_LIMIT = 20000;     // characters of each mail sent; the start says what a mail is
const TIME_BUDGET = 4.5 * 60 * 1000; // Apps Script stops a run at 6 minutes
const OVERLAP = 2 * 3600;     // seconds looked back past the last run, for late arrivals
// Gmail allows each person 6,000 units a minute (since May 2026): a search costs 5, one whole mail 60. Stay under it.
const GMAIL_UNITS = 5000;
const COST_LIST = 5;
const COST_GET = 60;
const VERSION = '3';          // a new version reads the old mail again once, for what an older one may have skipped
const props = PropertiesService.getScriptProperties();
let runStart = Date.now();

// ---- what you run

/** Run once. Saves your address and key, sets the schedule, and starts reading your mail. */
function start() {
  const url = (CALLBACK_URL || props.getProperty('url') || '').replace(/\/+$/, '');
  const key = CALLBACK_KEY || props.getProperty('key') || '';
  if (!/^https?:\/\//.test(url) || !/^cb_/.test(key)) {
    throw new Error('Put your Callback address and key at the top of this file first.');
  }
  props.setProperties({ url: url, key: key });
  upgrade_();
  const cfg = call_('GET', '/api/collect/config'); // checks the key
  stop();
  ScriptApp.newTrigger('sync').timeBased().everyMinutes(15).create();
  ScriptApp.newTrigger('weekly').timeBased().onWeekDay(ScriptApp.WeekDay.MONDAY).atHour(9).create();
  if (!props.getProperty('backfill_before')) {
    const now = Math.floor(Date.now() / 1000);
    props.setProperties({ last_sync: String(now), backfill_before: String(now) });
  }
  console.log('Connected. Reading mail since ' + cfg.scan_since + '. The first pass can take a few runs.');
  if (CALLBACK_KEY) console.log('Saved. You can now clear the key at the top of this file; it is kept in the project settings.');
  sync();
}

/** Stops the schedule. Your data in Callback stays. */
function stop() {
  ScriptApp.getProjectTriggers().forEach(function (t) { ScriptApp.deleteTrigger(t); });
}

/** Shows what has been done so far. */
function status() {
  const p = props.getProperties();
  const since = p.scan_since ? new Date(p.scan_since + 'T00:00:00') : null;
  console.log(JSON.stringify({
    connected_to: p.url || '(not set)',
    last_run: p.last_sync ? new Date(Number(p.last_sync) * 1000).toString() : 'never',
    old_mail_read_back_to: p.backfill_done ? 'done' : (p.backfill_before ? new Date(Number(p.backfill_before) * 1000).toDateString() : 'not started'),
    reading_since: since ? since.toDateString() : '',
    mails_sent: Number(p.sent || 0),
    schedule: ScriptApp.getProjectTriggers().map(function (t) { return t.getHandlerFunction(); }),
  }, null, 2));
}

// ---- every 15 minutes

function sync() {
  const lock = LockService.getScriptLock();
  if (!lock.tryLock(1000)) return; // the last run is still going
  try {
    const began = Date.now();
    runStart = began;
    upgrade_();
    const cfg = call_('GET', '/api/collect/config');
    props.setProperty('scan_since', cfg.scan_since);
    const now = Math.floor(began / 1000);

    // new mail since the last run
    const last = Number(props.getProperty('last_sync') || now);
    let cal = collect_(cfg.queries, last - OVERLAP, 0, began);
    if (cal === null) return; // out of time: the next run picks it up
    props.setProperty('last_sync', String(now));

    // mails Callback read before it kept their text: send them once more (it asks for them, newest first)
    const again = resend_(cfg.refetch || [], began);
    if (again === null) return;
    if (again !== undefined) cal = again;

    // then older mail, newest first, a couple of weeks at a time
    const floor = Math.floor(new Date(cfg.scan_since + 'T00:00:00+05:30').getTime() / 1000);
    while (!props.getProperty('backfill_done') && Date.now() - began < TIME_BUDGET) {
      const before = Number(props.getProperty('backfill_before') || now);
      if (before <= floor) { props.setProperty('backfill_done', '1'); break; }
      const days = Number(props.getProperty('backfill_days') || 14);
      const from = Math.max(floor, before - days * 86400);
      const got = collect_(cfg.queries, from, before, began);
      if (got === null) { // too much for one run: smaller pieces next time
        props.setProperty('backfill_days', String(Math.max(1, Math.floor(days / 2))));
        break;
      }
      cal = got;
      props.setProperty('backfill_before', String(from));
    }

    if (cal === undefined) cal = call_('POST', '/api/collect/calendar', { done: [] }).calendar;
    calendar_(cal || []);
  } finally {
    lock.releaseLock();
  }
}

/**
 * Sends the job mails received between from and to (epoch seconds; to = 0 means now). Returns the interviews
 * waiting for the calendar, undefined if there was nothing to send, or null if time ran out.
 */
function collect_(queries, from, to, began) {
  try {
    return collectOnce_(queries, from, to, began);
  } catch (e) {
    if (e === OUT_OF_TIME) return null;
    throw e;
  }
}

function collectOnce_(queries, from, to, began) {
  const window = ' after:' + from + (to ? ' before:' + to : '');
  const ids = {};
  for (let i = 0; i < queries.length; i++) {
    let page;
    do {
      if (Date.now() - began > TIME_BUDGET) return null;
      const opts = { q: queries[i] + window, maxResults: 500 };
      if (page) opts.pageToken = page;
      const res = gmail_(COST_LIST, function () { return Gmail.Users.Messages.list('me', opts); });
      (res.messages || []).forEach(function (m) { ids[m.id] = true; });
      page = res.nextPageToken;
    } while (page);
  }
  const cache = CacheService.getScriptCache();
  let todo = Object.keys(ids);
  if (todo.length === 0) return undefined;
  const sentBefore = {};
  for (let i = 0; i < todo.length; i += 100) Object.assign(sentBefore, cache.getAll(todo.slice(i, i + 100).map(function (id) { return 'm' + id; })));
  todo = todo.filter(function (id) { return !sentBefore['m' + id]; });
  // mails Callback already has cost nothing to skip; reading one again would cost 60 units
  const known = {};
  for (let i = 0; i < todo.length; i += 1000) {
    call_('POST', '/api/collect/known', { ids: todo.slice(i, i + 1000) }).known.forEach(function (id) { known[id] = true; });
  }
  todo = todo.filter(function (id) { return !known[id]; });
  if (todo.length === 0) return undefined;

  let cal;
  for (let i = 0; i < todo.length; i += BATCH) {
    if (Date.now() - began > TIME_BUDGET) return null;
    const mails = todo.slice(i, i + BATCH).map(function (id) { return read_(id); }).filter(Boolean);
    if (mails.length === 0) continue;
    const out = call_('POST', '/api/collect', { messages: mails });
    cal = out.calendar;
    const done = {};
    mails.forEach(function (m) { done['m' + m.id] = '1'; });
    cache.putAll(done, 21600);
    props.setProperty('sent', String(Number(props.getProperty('sent') || 0) + mails.length));
    const asks = out.results.filter(function (r) { return r.question; }).length;
    if (asks) console.log(asks + ' mail(s) need you in Callback (Needs you).');
  }
  return cal;
}

/** Sends these mails again. Returns the calendar list, undefined if there were none, or null if time ran out. */
function resend_(ids, began) {
  if (ids.length === 0) return undefined;
  let cal;
  try {
    for (let i = 0; i < ids.length; i += BATCH) {
      if (Date.now() - began > TIME_BUDGET) return null;
      const part = ids.slice(i, i + BATCH);
      const mails = [], gone = [];
      part.forEach(function (id) {
        const m = read_(id);
        if (m) mails.push(m); else gone.push(id);
      });
      if (gone.length) call_('POST', '/api/collect/gone', { ids: gone });
      if (mails.length) cal = call_('POST', '/api/collect', { messages: mails }).calendar;
    }
  } catch (e) {
    if (e === OUT_OF_TIME) return null;
    throw e;
  }
  if (ids.length) console.log('Sent ' + ids.length + ' older mail(s) again so Callback can keep their text.');
  return cal;
}

/** One mail, as Callback wants it. */
function read_(id) {
  let m;
  try {
    m = gmail_(COST_GET, function () { return Gmail.Users.Messages.get('me', id, { format: 'full' }); });
  } catch (e) {
    if (e !== OUT_OF_TIME && /not found|404/i.test(String(e))) return null; // deleted since the search
    throw e; // anything else: this run stops here and the next one tries again, so no mail is skipped
  }
  const head = {};
  (m.payload.headers || []).forEach(function (h) { head[h.name.toLowerCase()] = h.value; });
  const found = { plain: '', html: '', invite: false };
  try {
    walk_(m.payload, found);
  } catch (e) {
    console.log('Mail ' + id + ' has an odd layout (' + e + '); using its preview instead.');
  }
  let body = found.plain || strip_(found.html) || m.snippet || '';
  if (body.length > BODY_LIMIT) body = body.slice(0, BODY_LIMIT);
  return {
    id: m.id,
    thread_id: m.threadId,
    from: head['from'] || '',
    subject: head['subject'] || '',
    body: body,
    date: new Date(Number(m.internalDate)).toISOString(),
    has_invite: found.invite,
  };
}

// ---- Gmail's per-minute allowance

const OUT_OF_TIME = { outOfTime: true };
let spent = []; // [when, units] for the Gmail calls of the last minute

/**
 * Calls Gmail without going over its per-minute allowance: if the last 60 seconds have used it up, waits until enough
 * of that falls out; if Gmail still says slow down, waits longer and tries again. Throws OUT_OF_TIME when the run
 * can't wait any more; the next run carries on from the same place.
 */
function gmail_(cost, call) {
  for (;;) {
    const now = Date.now();
    spent = spent.filter(function (x) { return x[0] > now - 60000; });
    let over = spent.reduce(function (n, x) { return n + x[1]; }, 0) + cost - GMAIL_UNITS;
    if (over <= 0) break;
    let wait = 0;
    for (let i = 0; i < spent.length && over > 0; i++) {
      over -= spent[i][1];
      wait = spent[i][0] + 60000 - now + 50;
    }
    if (now + wait - runStart > TIME_BUDGET) throw OUT_OF_TIME;
    Utilities.sleep(wait);
  }
  spent.push([Date.now(), cost]);
  for (let n = 0; ; n++) {
    try {
      return call();
    } catch (e) {
      if (!/quota|rate ?limit|too many|429|backend error|internal error|5\d\d/i.test(String(e))) throw e;
      const wait = Math.min(64000, 15000 * Math.pow(2, n)) + Math.floor(Math.random() * 1000);
      if (n >= 3 || Date.now() + wait - runStart > TIME_BUDGET) {
        console.log('Gmail asked to slow down; the next run carries on.');
        throw OUT_OF_TIME;
      }
      console.log('Gmail asked to slow down; waiting ' + Math.round(wait / 1000) + ' seconds.');
      Utilities.sleep(wait);
    }
  }
}

/** Once per new version: read the old mail again, for anything an older version skipped. Kept mail isn't sent twice. */
function upgrade_() {
  if (props.getProperty('version') === VERSION) return;
  ['backfill_before', 'backfill_done', 'backfill_days'].forEach(function (k) { props.deleteProperty(k); });
  props.setProperty('version', VERSION);
}

function walk_(part, found) {
  if (!part) return;
  const type = (part.mimeType || '').toLowerCase();
  if (type === 'text/calendar' || /\.ics$/i.test(part.filename || '')) found.invite = true;
  if (part.body && part.body.data && !part.filename) {
    if (type === 'text/plain' && !found.plain) found.plain = decode_(part.body.data);
    else if (type === 'text/html' && !found.html) found.html = decode_(part.body.data);
  }
  (part.parts || []).forEach(function (p) { walk_(p, found); });
}

/**
 * A body part's text. Apps Script's Gmail service gives the bytes themselves (already decoded from base64); the API
 * over HTTP gives base64url text. Take either, and never let one odd part stop the run: '' falls back to the snippet.
 */
function decode_(data) {
  try {
    if (typeof data !== 'string') return Utilities.newBlob(data).getDataAsString('UTF-8');
    let s = data.replace(/\s+/g, '').replace(/\+/g, '-').replace(/\//g, '_').replace(/=+$/, '');
    s += '===='.slice(0, (4 - (s.length % 4)) % 4);
    return Utilities.newBlob(Utilities.base64DecodeWebSafe(s)).getDataAsString('UTF-8');
  } catch (e) {
    console.log('A part of mail could not be read (' + e + '); using its preview instead.');
    return '';
  }
}

function strip_(html) {
  if (!html) return '';
  return html
    .replace(/<(style|script|head)[\s\S]*?<\/\1>/gi, ' ')
    .replace(/<br\s*\/?>|<\/(p|div|tr|li|h\d)>/gi, '\n')
    .replace(/<[^>]+>/g, ' ')
    .replace(/&nbsp;/g, ' ').replace(/&amp;/g, '&').replace(/&lt;/g, '<').replace(/&gt;/g, '>')
    .replace(/&quot;/g, '"').replace(/&#39;|&rsquo;|&lsquo;/g, "'")
    .replace(/&#(\d+);/g, function (_, n) { return String.fromCharCode(Number(n)); })
    .replace(/[ \t]+/g, ' ').replace(/\n\s*\n+/g, '\n\n').trim();
}

// ---- calendar

/** Puts interviews on your calendar once each, and tells Callback which event it is. */
function calendar_(items) {
  if (!items.length) return;
  const done = [];
  items.forEach(function (it) {
    const tag = 'callback=' + it.id;
    const have = Calendar.Events.list('primary', { privateExtendedProperty: tag, maxResults: 1 }).items || [];
    let ev = have[0];
    if (!ev) {
      const start = new Date(it.start);
      const end = it.end ? new Date(it.end) : new Date(start.getTime() + 3600 * 1000);
      ev = Calendar.Events.insert({
        summary: it.title,
        description: it.description,
        start: { dateTime: start.toISOString() },
        end: { dateTime: end.toISOString() },
        reminders: { useDefault: true },
        extendedProperties: { private: { callback: String(it.id) } },
      }, 'primary');
      console.log('Added to your calendar: ' + it.title);
    }
    done.push({ id: it.id, event_id: ev.id });
  });
  call_('POST', '/api/collect/calendar', { done: done });
}

// ---- Monday morning

function weekly() {
  const s = call_('GET', '/api/collect/summary');
  const me = Gmail.Users.getProfile('me').emailAddress;
  MailApp.sendEmail({ to: me, subject: s.subject, htmlBody: s.html, body: s.text, name: 'Callback' });
}

// ---- talking to Callback

function call_(method, path, body) {
  const url = props.getProperty('url');
  const key = props.getProperty('key');
  if (!url || !key) throw new Error('Not connected. Run start() first.');
  const opts = {
    method: method.toLowerCase(),
    headers: { Authorization: 'Bearer ' + key },
    muteHttpExceptions: true,
    followRedirects: false,
  };
  if (body !== undefined) {
    opts.contentType = 'application/json';
    opts.payload = JSON.stringify(body);
  }
  let res;
  for (let attempt = 0; attempt < 3; attempt++) {
    res = UrlFetchApp.fetch(url + path, opts);
    const code = res.getResponseCode();
    if (code === 429 || code >= 500) { Utilities.sleep(2000 * (attempt + 1)); continue; }
    break;
  }
  const code = res.getResponseCode();
  if (code === 401) {
    stop();
    throw new Error('Callback did not accept the key, so the schedule is stopped. Make a new key in Callback and run start() again.');
  }
  if (code < 200 || code >= 300) throw new Error('Callback answered ' + code + ': ' + res.getContentText().slice(0, 300));
  return JSON.parse(res.getContentText());
}
