// Shared helpers for the temporary live demo kit. No dependencies.
import { readFileSync } from 'node:fs';

export const BASE = process.env.DEMO_BASE_URL || 'http://127.0.0.1:18090';
export const TMP_DIR = process.env.DEMO_TMP_DIR || `${process.env.TMPDIR || '/tmp'}/event-seats-demo`;
export const CONCERT_TITLE = 'Summer Open Air Concert';
export const JAZZ_TITLE = 'Jazz Night';

export function adminPassword() {
  if (process.env.ADMIN_PASSWORD) return process.env.ADMIN_PASSWORD;
  const env = readFileSync(TMP_DIR + '/app.env', 'utf8');
  for (const line of env.split('\n')) {
    if (line.startsWith('ADMIN_PASSWORD=')) return line.slice('ADMIN_PASSWORD='.length).trim();
  }
  throw new Error('ADMIN_PASSWORD not found in ' + TMP_DIR + '/app.env (run up.sh first)');
}

export async function api(path, options = {}) {
  const res = await fetch(BASE + path, {
    method: options.method || 'GET',
    headers: { 'content-type': 'application/json', ...(options.cookie ? { cookie: options.cookie } : {}) },
    body: options.body ? JSON.stringify(options.body) : undefined,
  });
  const text = await res.text();
  let data = null;
  try { data = text ? JSON.parse(text) : null; } catch { data = null; }
  return { status: res.status, data, headers: res.headers };
}

export async function login() {
  const res = await api('/api/admin/login', { method: 'POST', body: { password: adminPassword() } });
  if (res.status !== 200 && res.status !== 204) throw new Error('admin login failed: HTTP ' + res.status);
  const setCookie = res.headers.get('set-cookie') || '';
  const cookie = setCookie.split(';')[0];
  if (!cookie) throw new Error('admin login returned no session cookie');
  return cookie;
}

export async function listEvents() {
  const res = await api('/api/events');
  if (res.status !== 200) throw new Error('list events failed: HTTP ' + res.status);
  return res.data.events || [];
}

export async function findEvents() {
  const events = await listEvents();
  return {
    concert: events.find((e) => e.title === CONCERT_TITLE) || null,
    jazz: events.find((e) => e.title === JAZZ_TITLE) || null,
  };
}

const FIRST = ['Ada','Leo','Sara','Mia','Noah','Ava','Liam','Zoe','Eli','Nora','Omar','Ivy','Hugo','Lena','Felix','Ruby','Jonas','Maya','Tomas','Clara','Ben','Anna','Paul','Ella','Max','Lily','Sam','Rosa','Ivan','Nina','Oscar','Tara','Victor','Wren','Yusuf','Alma','Bruno','Celia','Dante','Freya'];
const LAST = ['Fontaine','Lindqvist','Nguyen','Tran','Garcia','Kim','Muller','Rossi','Novak','Silva','Costa','Weber','Fischer','Moreau','Dubois','Khan','Ali','Park','Choi','Tanaka','Sato','Ivanov','Petrov','Haddad','Nasser','Osei','Mensah','Diallo','Kowalski','Nowak','Horvat','Nagy','Popov','Santos','Almeida','Berg','Lund','Haugen','Vidal','Serra'];
let counter = 0;

export function nextPerson() {
  counter += 1;
  const first = FIRST[Math.floor(Math.random() * FIRST.length)];
  const last = LAST[Math.floor(Math.random() * LAST.length)];
  const slug = (first + '.' + last).toLowerCase();
  return { name: first + ' ' + last, email: slug + counter + '@demo.invalid' };
}

export const sleep = (ms) => new Promise((r) => setTimeout(r, ms));
export const nowTime = () => new Date().toTimeString().slice(0, 8);
