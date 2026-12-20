#!/usr/bin/env node
// Live check for a deployed event-seats: admin login + emailed cancel link.
// Config comes only from the environment; secrets, cookies, tokens and
// cancel links are never printed (host and status only).
//
//   BASE_URL          default https://seats.mashallow.cloud
//   ADMIN_PASSWORD    required
//   MAILPIT_URL       required, http base of the Mailpit API
//   MAILPIT_USER      Mailpit basic-auth user
//   MAILPIT_PASS      Mailpit basic-auth password
//   MAIL_DOMAIN       default mail-test.invalid
//   MAIL_WAIT_SECONDS default 60
import { randomBytes } from 'node:crypto';

const BASE_URL = (process.env.BASE_URL || 'https://seats.mashallow.cloud').replace(/\/+$/, '');
const ADMIN_PASSWORD = process.env.ADMIN_PASSWORD || '';
const MAILPIT_URL = (process.env.MAILPIT_URL || '').replace(/\/+$/, '');
const MAILPIT_USER = process.env.MAILPIT_USER || '';
const MAILPIT_PASS = process.env.MAILPIT_PASS || '';
const MAIL_DOMAIN = process.env.MAIL_DOMAIN || 'mail-test.invalid';
const MAIL_WAIT_SECONDS = Number.parseInt(process.env.MAIL_WAIT_SECONDS || '60', 10);

const ACTIVE = new Set(['confirmed', 'waitlisted', 'promoted']);
const secrets = [ADMIN_PASSWORD, MAILPIT_PASS].filter(Boolean);
let failures = 0;
let cookie = '';
let eventId = null;
let regId = null;
let cancelUrl = '';
let cancelToken = '';
const attendee = 'lc-' + randomBytes(6).toString('hex') + '@' + MAIL_DOMAIN;
const attendee2 = 'lc-' + randomBytes(6).toString('hex') + '@' + MAIL_DOMAIN;
const mailIds = new Set();

function redact(text) {
  let out = String(text);
  for (const s of [...secrets, cookie, cancelToken, cancelUrl]) {
    if (s) out = out.split(s).join('[redacted]');
  }
  return out.replace(/token=[A-Za-z0-9_-]+/g, 'token=[redacted]');
}

async function step(name, fn) {
  try {
    await fn();
    console.log('PASS ' + name);
    return true;
  } catch (err) {
    failures += 1;
    console.log('FAIL ' + name + ': ' + redact(err && err.message ? err.message : err));
    return false;
  }
}

function expect(cond, reason) {
  if (!cond) throw new Error(reason);
}

async function req(method, url, opts = {}) {
  const headers = { ...(opts.headers || {}) };
  let body;
  if (opts.body !== undefined) {
    headers['content-type'] = 'application/json';
    body = JSON.stringify(opts.body);
  }
  if (opts.cookie) headers.cookie = opts.cookie;
  const res = await fetch(url, {
    method,
    headers,
    body,
    redirect: 'manual',
    signal: AbortSignal.timeout(15000),
  });
  const text = await res.text();
  let json = null;
  try { json = JSON.parse(text); } catch { /* not JSON */ }
  return { status: res.status, headers: res.headers, text, json };
}

const api = (method, path, opts) => req(method, BASE_URL + path, opts);

function mailpitHeaders() {
  const h = {};
  if (MAILPIT_USER || MAILPIT_PASS) {
    h.authorization = 'Basic ' + Buffer.from(MAILPIT_USER + ':' + MAILPIT_PASS).toString('base64');
  }
  return h;
}

async function mailSearch(address) {
  const q = encodeURIComponent('to:' + address);
  const r = await req('GET', MAILPIT_URL + '/api/v1/search?query=' + q, { headers: mailpitHeaders() });
  expect(r.status === 200, 'mailpit search status ' + r.status);
  const messages = (r.json && r.json.messages) || [];
  for (const m of messages) if (m.ID) mailIds.add(m.ID);
  return messages;
}

async function mailBody(id) {
  const r = await req('GET', MAILPIT_URL + '/api/v1/message/' + encodeURIComponent(id), { headers: mailpitHeaders() });
  expect(r.status === 200, 'mailpit message status ' + r.status);
  const text = (r.json && r.json.Text) || '';
  const html = ((r.json && r.json.HTML) || '').replace(/&amp;/g, '&');
  return text + '\n' + html;
}

function findCancelUrl(body) {
  const m = body.match(/https?:\/\/[^\s"'<>]+\/cancel\?token=([A-Za-z0-9_-]+)/);
  return m ? { url: m[0], token: m[1] } : null;
}

const tokens = new Map();

async function registrationStatus(id) {
  const r = await api('GET', '/api/registrations/' + id, { headers: { 'x-registration-token': tokens.get(id) || '' } });
  expect(r.status === 200, 'get registration status ' + r.status);
  return r.json && r.json.status;
}

const sleep = (ms) => new Promise((resolve) => setTimeout(resolve, ms));

async function main() {
  console.log('live-check host ' + new URL(BASE_URL).host);

  const missing = [];
  if (!ADMIN_PASSWORD) missing.push('ADMIN_PASSWORD');
  if (!MAILPIT_URL) missing.push('MAILPIT_URL');
  if (!Number.isFinite(MAIL_WAIT_SECONDS) || MAIL_WAIT_SECONDS <= 0) missing.push('MAIL_WAIT_SECONDS');
  if (missing.length) {
    failures += 1;
    console.log('FAIL config: missing or invalid env ' + missing.join(', '));
    process.exit(1);
  }

  await step('health', async () => {
    const r = await api('GET', '/api/health');
    expect(r.status === 200, 'status ' + r.status);
    expect(r.json && r.json.status === 'ok', 'body status not ok');
  });

  await step('anonymous-create-event-401', async () => {
    const r = await api('POST', '/api/events', { body: { title: 'live-check anon', capacity: 1, starts_at: new Date(Date.now() + 864e5).toISOString() } });
    expect(r.status === 401, 'status ' + r.status + ', want 401');
  });

  await step('admin-login-wrong-401', async () => {
    const r = await api('POST', '/api/admin/login', { body: { password: ADMIN_PASSWORD + '-wrong' } });
    expect(r.status === 401, 'status ' + r.status + ', want 401');
  });

  await step('admin-login-cookie', async () => {
    const r = await api('POST', '/api/admin/login', { body: { password: ADMIN_PASSWORD } });
    expect(r.status === 204, 'status ' + r.status + ', want 204');
    const setCookies = typeof r.headers.getSetCookie === 'function'
      ? r.headers.getSetCookie()
      : [r.headers.get('set-cookie')].filter(Boolean);
    expect(setCookies.length > 0, 'no Set-Cookie header');
    const raw = setCookies[0];
    const lower = raw.toLowerCase();
    expect(lower.includes('httponly'), 'cookie missing HttpOnly');
    expect(lower.includes('samesite=strict'), 'cookie missing SameSite=Strict');
    if (BASE_URL.startsWith('https://')) expect(/;\s*secure(\s*;|\s*$)/.test(lower), 'cookie missing Secure');
    cookie = raw.split(';')[0].trim();
    expect(cookie.includes('='), 'cookie pair malformed');
    secrets.push(cookie.split('=').slice(1).join('='));
  });

  await step('create-event', async () => {
    expect(cookie, 'no admin cookie (login failed)');
    const r = await api('POST', '/api/events', {
      cookie,
      body: { title: 'live-check ' + new Date().toISOString(), capacity: 2, starts_at: new Date(Date.now() + 864e5).toISOString() },
    });
    expect(r.status === 201, 'status ' + r.status + ', want 201');
    eventId = r.json && r.json.id;
    expect(eventId, 'response has no event id');
  });

  await step('anonymous-signup', async () => {
    expect(eventId, 'no event (create failed)');
    const r = await api('POST', '/api/events/' + eventId + '/registrations', { body: { name: 'Live Check', email: attendee } });
    expect(r.status === 201, 'status ' + r.status + ', want 201');
    regId = r.json && r.json.id;
    expect(regId, 'response has no registration id');
    expect(r.json.access_token, 'signup response has no access_token');
    tokens.set(regId, r.json.access_token);
    expect(ACTIVE.has(r.json.status), 'status ' + r.json.status + ', want active');
  });

  await step('privacy-anonymous-sees-no-names-or-ids', async () => {
    expect(eventId && regId, 'no event or registration');
    const d = await api('GET', '/api/events/' + eventId);
    expect(d.status === 200, 'event detail status ' + d.status);
    const list = JSON.stringify((d.json && d.json.registrations) || []);
    expect(!/Live Check|@|"id"/.test(list), 'public registrations leak personal data or ids');
    expect((JSON.parse(list)).every((x) => x.name === '' && x.email === ''), 'public name/email must be empty');
    const noToken = await api('GET', '/api/registrations/' + regId);
    expect(noToken.status === 404, 'registration without token: status ' + noToken.status + ', want 404');
    const wrong = await api('GET', '/api/registrations/' + regId, { headers: { 'x-registration-token': 'wrong' } });
    expect(wrong.status === 404, 'registration with wrong token: status ' + wrong.status + ', want 404');
  });

  await step('anonymous-cancel-401-still-active', async () => {
    expect(regId, 'no registration (signup failed)');
    const r = await api('POST', '/api/registrations/' + regId + '/cancel');
    expect(r.status === 401, 'status ' + r.status + ', want 401');
    const status = await registrationStatus(regId);
    expect(ACTIVE.has(status), 'registration status ' + status + ', want active');
  });

  const baselineIds = new Set();
  await step('cancel-link-wrong-email-202-no-mail', async () => {
    expect(regId, 'no registration (signup failed)');
    for (const m of await mailSearch(attendee)) baselineIds.add(m.ID);
    const wrong = 'wrong-' + randomBytes(6).toString('hex') + '@' + MAIL_DOMAIN;
    const r = await api('POST', '/api/registrations/' + regId + '/cancel-link', { body: { email: wrong } });
    expect(r.status === 202, 'status ' + r.status + ', want 202');
    const deadline = Date.now() + 5000;
    for (;;) {
      for (const m of await mailSearch(attendee)) {
        if (baselineIds.has(m.ID)) continue;
        // A signup confirmation may legitimately arrive; only a cancel
        // link in a new message is a failure here.
        if (findCancelUrl(await mailBody(m.ID))) throw new Error('cancel mail arrived for wrong email');
        baselineIds.add(m.ID);
      }
      if (Date.now() >= deadline) break;
      await sleep(1000);
    }
  });

  await step('cancel-link-right-email-202', async () => {
    expect(regId, 'no registration (signup failed)');
    const r = await api('POST', '/api/registrations/' + regId + '/cancel-link', { body: { email: attendee } });
    expect(r.status === 202, 'status ' + r.status + ', want 202');
  });

  await step('cancel-mail-arrives', async () => {
    expect(regId, 'no registration (signup failed)');
    const deadline = Date.now() + MAIL_WAIT_SECONDS * 1000;
    for (;;) {
      for (const m of await mailSearch(attendee)) {
        if (baselineIds.has(m.ID)) continue;
        const found = findCancelUrl(await mailBody(m.ID));
        if (found) {
          cancelUrl = found.url;
          cancelToken = found.token;
          secrets.push(cancelToken, cancelUrl);
          return;
        }
        baselineIds.add(m.ID);
      }
      if (Date.now() >= deadline) throw new Error('no cancel mail within ' + MAIL_WAIT_SECONDS + 's');
      await sleep(2000);
    }
  });

  await step('cancel-page-200-html', async () => {
    expect(cancelUrl, 'no cancel link (mail step failed)');
    const r = await req('GET', cancelUrl);
    expect(r.status === 200, 'status ' + r.status + ', want 200');
    expect((r.headers.get('content-type') || '').includes('text/html'), 'content-type not html');
  });

  await step('cancel-link-get-prefetch-safe', async () => {
    expect(cancelToken, 'no cancel token (mail step failed)');
    const r = await api('GET', '/api/cancel-link/' + encodeURIComponent(cancelToken));
    expect(r.status === 200, 'status ' + r.status + ', want 200');
    const status = await registrationStatus(regId);
    expect(ACTIVE.has(status), 'registration status ' + status + ' after GET, want active');
  });

  await step('cancel-link-confirm-cancels', async () => {
    expect(cancelToken, 'no cancel token (mail step failed)');
    const r = await api('POST', '/api/cancel-link/' + encodeURIComponent(cancelToken) + '/confirm');
    expect(r.status === 200, 'status ' + r.status + ', want 200');
    const status = await registrationStatus(regId);
    expect(status === 'cancelled', 'registration status ' + status + ', want cancelled');
  });

  await step('cancel-link-second-use-410', async () => {
    expect(cancelToken, 'no cancel token (mail step failed)');
    const r = await api('POST', '/api/cancel-link/' + encodeURIComponent(cancelToken) + '/confirm');
    expect(r.status === 410, 'status ' + r.status + ', want 410');
  });

  await step('signed-in-cancel', async () => {
    expect(eventId && cookie, 'no event or admin cookie');
    const signup = await api('POST', '/api/events/' + eventId + '/registrations', { body: { name: 'Live Check Two', email: attendee2 } });
    expect(signup.status === 201, 'signup status ' + signup.status + ', want 201');
    const id2 = signup.json && signup.json.id;
    expect(id2, 'signup response has no registration id');
    tokens.set(id2, signup.json.access_token);
    const r = await api('POST', '/api/registrations/' + id2 + '/cancel', { cookie });
    expect(r.status === 200, 'cancel status ' + r.status + ', want 200');
    const status = await registrationStatus(id2);
    expect(status === 'cancelled', 'registration status ' + status + ', want cancelled');
  });

  await step('cleanup', async () => {
    // Collect any late messages to the two unique addresses this run made,
    // then delete exactly those IDs.
    await mailSearch(attendee).catch(() => []);
    await mailSearch(attendee2).catch(() => []);
    if (mailIds.size) {
      const r = await req('DELETE', MAILPIT_URL + '/api/v1/messages', {
        headers: mailpitHeaders(),
        body: { IDs: [...mailIds] },
      });
      expect(r.status === 200, 'mailpit delete status ' + r.status);
    }
    if (cookie) {
      const r = await api('POST', '/api/admin/logout', { cookie });
      expect(r.status === 204, 'logout status ' + r.status + ', want 204');
    }
  });

  process.exit(failures ? 1 : 0);
}

main().catch((err) => {
  console.log('FAIL live-check: ' + redact(err && err.message ? err.message : err));
  process.exit(1);
});
