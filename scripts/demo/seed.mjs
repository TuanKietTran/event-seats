// Create the two temporary demo events (idempotent by title).
import { api, login, findEvents, CONCERT_TITLE, JAZZ_TITLE } from './common.mjs';

const cookie = await login();
const existing = await findEvents();
const day = 24 * 60 * 60 * 1000;
const wanted = [
  { key: 'concert', body: { title: CONCERT_TITLE, kind: 'general', capacity: 5000, starts_at: new Date(Date.now() + 14 * day).toISOString() } },
  { key: 'jazz', body: { title: JAZZ_TITLE, kind: 'seated', capacity: 60, seats_per_row: 10, row_labels: 'letters', starts_at: new Date(Date.now() + 21 * day).toISOString() } },
];
for (const { key, body } of wanted) {
  if (existing[key]) {
    const e = existing[key];
    console.log('exists: ' + e.title + ' id=' + e.id + ' confirmed=' + e.confirmed_count + '/' + e.capacity + ' waitlisted=' + e.waitlisted_count);
    continue;
  }
  const res = await api('/api/events', { method: 'POST', cookie, body });
  if (res.status !== 201 && res.status !== 200) throw new Error('create ' + body.title + ' failed: HTTP ' + res.status + ' ' + JSON.stringify(res.data));
  const e = res.data.event || res.data;
  console.log('created: ' + body.title + ' id=' + e.id + ' capacity=' + body.capacity + ' kind=' + body.kind);
}
