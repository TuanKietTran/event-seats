// Steady live signups through the real HTTP API. No dependencies.
// Env: DURATION_SECONDS (3600), TARGET (0.86), PEOPLE (24, max in flight).
import { api, login, findEvents, nextPerson, sleep, nowTime } from './common.mjs';

const DURATION = Number(process.env.DURATION_SECONDS || 3600);
const TARGET = Number(process.env.TARGET || 0.86);
const PEOPLE = Math.max(1, Number(process.env.PEOPLE || 24));
const CANCEL_RATE = 0.03;
const cookie = await login();
const { concert, jazz } = await findEvents();
if (!concert || !jazz) throw new Error('demo events missing: run seed.mjs first');

const stats = { concertOk: 0, jazzOk: 0, jazzWait: 0, cancels: 0, failures: 0 };
let seatSupported = true;
let seatCursor = 0;
const pending = new Set();
let inFlight = 0;
const waiters = [];
async function acquire() {
  if (inFlight < PEOPLE) { inFlight += 1; return; }
  await new Promise((r) => waiters.push(r));
  inFlight += 1;
}
function release() {
  inFlight -= 1;
  const next = waiters.shift();
  if (next) next();
}
function track(promise) {
  pending.add(promise);
  promise.finally(() => pending.delete(promise));
  return promise;
}

const start = Date.now();
const elapsed = () => (Date.now() - start) / 1000;

async function signup(event, kind) {
  const person = nextPerson();
  let body = { name: person.name, email: person.email };
  if (kind === 'jazz' && seatSupported) {
    const row = String.fromCharCode(65 + Math.floor(seatCursor / 10));
    body = { ...body, seat: row + String((seatCursor % 10) + 1) };
    seatCursor += 1;
  }
  let res = await api('/api/events/' + event.id + '/registrations', { method: 'POST', body });
  if ((res.status === 400 || res.status === 422) && body.seat) {
    seatSupported = false;
    console.log(nowTime() + ' seat field not accepted (HTTP ' + res.status + '), using default seat assignment');
    res = await api('/api/events/' + event.id + '/registrations', { method: 'POST', body: { name: person.name, email: person.email } });
  }
  if (res.status !== 201) {
    stats.failures += 1;
    if (stats.failures <= 5) console.log(nowTime() + ' signup failed HTTP ' + res.status + ' ' + JSON.stringify(res.data));
    return;
  }
  const reg = res.data.registration || res.data;
  if (kind === 'concert') stats.concertOk += 1;
  else if (reg.status === 'waitlisted') stats.jazzWait += 1;
  else stats.jazzOk += 1;
  if (reg.status === 'confirmed' && Math.random() < CANCEL_RATE) {
    const delay = Math.min(DURATION - elapsed(), 5 + Math.random() * Math.max(5, (DURATION - elapsed()) / 2));
    if (delay > 0) track(sleep(delay * 1000).then(async () => {
      const r = await api('/api/registrations/' + reg.id + '/cancel', { method: 'POST', cookie, body: {} });
      if (r.status === 200) stats.cancels += 1;
    }));
  }
}

function spread(count, windowSeconds, offsetSeconds) {
  // Even pace with jitter; minimum gap caps bursts at 3x the mean rate.
  const times = [];
  if (count <= 0) return times;
  const meanGap = windowSeconds / count;
  let t = offsetSeconds;
  for (let i = 0; i < count; i += 1) {
    times.push(t);
    t += Math.max(meanGap / 3, -Math.log(1 - Math.random()) * meanGap);
  }
  const scale = windowSeconds / Math.max(1, t - offsetSeconds);
  return times.map((x) => offsetSeconds + (x - offsetSeconds) * Math.min(1, scale));
}

const concertTarget = Math.round(concert.capacity * TARGET);
const concertNeeded = Math.max(0, concertTarget - concert.confirmed_count);
const concertAttempts = Math.ceil(concertNeeded / (1 - CANCEL_RATE));
const jazzFillWindow = Math.min(600, Math.max(15, DURATION / 6));
const jazzFill = Math.max(0, jazz.capacity - jazz.confirmed_count);
const jazzWaitlist = Math.max(0, 14 - jazz.waitlisted_count);
const jobs = [];
for (const at of spread(concertAttempts, DURATION, 0)) jobs.push({ at, run: () => signup(concert, 'concert') });
for (const at of spread(jazzFill, jazzFillWindow, 0)) jobs.push({ at, run: () => signup(jazz, 'jazz') });
for (const at of spread(jazzWaitlist, Math.max(10, DURATION - jazzFillWindow), jazzFillWindow)) jobs.push({ at, run: () => signup(jazz, 'jazz') });
jobs.sort((a, b) => a.at - b.at);

async function progress(label) {
  const now = await findEvents();
  const pct = ((now.concert.confirmed_count / now.concert.capacity) * 100).toFixed(1);
  console.log(nowTime() + ' ' + label + ' concert ' + now.concert.confirmed_count + '/' + now.concert.capacity + ' (' + pct + '%) jazz ' + now.jazz.confirmed_count + ' confirmed, ' + now.jazz.waitlisted_count + ' waitlisted');
}

console.log(nowTime() + ' simulate start duration=' + DURATION + 's target=' + TARGET + ' people=' + PEOPLE + ' concertAttempts=' + concertAttempts + ' jazzFill=' + jazzFill + ' jazzWaitlist=' + jazzWaitlist);
await progress('start');
const timer = setInterval(() => { progress('progress').catch(() => {}); }, 60000);
for (const job of jobs) {
  const wait = job.at - elapsed();
  if (wait > 0) await sleep(wait * 1000);
  await acquire();
  track(job.run().catch(() => { stats.failures += 1; }).finally(release));
}
const remain = DURATION - elapsed();
if (remain > 0) await sleep(remain * 1000);
await Promise.allSettled([...pending]);
clearInterval(timer);
await progress('end');
console.log(nowTime() + ' simulate done ' + JSON.stringify(stats));
