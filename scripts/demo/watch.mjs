// Visible browser demo: window A watches the concert fill up, window B
// signs up through the real UI like a person. Needs puppeteer-core in
// demo-tmp/node_modules (installed there on first run, never in the repo).
// Env: WATCH_SECONDS (0 = until Ctrl-C), WATCH_INTERVAL_SECONDS (30-45).
import { createRequire } from 'node:module';
import { execSync } from 'node:child_process';
import { BASE, TMP_DIR, CONCERT_TITLE, JAZZ_TITLE, nextPerson, sleep, nowTime } from './common.mjs';

// Selectors isolated here: seat picking / privacy work may change the DOM.
const SEL = {
  switcher: '.dock-switcher',
  pickerRow: '.picker-row',
  pickerTitle: '.picker-row-title',
  dockCta: '.dock-cta',
  freeSeat: '.seat-tile-free, [data-seat-free], button[data-seat]',
  nameInput: '.sheet-form input[type="text"]',
  emailInput: '.sheet-form input[type="email"]',
  submit: '.sheet-form button[type="submit"]',
  toast: '.toast-text',
  formError: '.form-error',
};

// Real click first; if another element covers the click point (dock
// overlays, toast layer), fall back to a DOM click so the demo keeps moving.
async function clickSel(page, sel) {
  try {
    await page.click(sel);
  } catch {
    await page.$eval(sel, (el) => { el.scrollIntoView({ block: 'center' }); el.click(); });
  }
}

let puppeteer;
try {
  puppeteer = createRequire(TMP_DIR + '/package.json')('puppeteer-core');
} catch {
  console.log(nowTime() + ' installing puppeteer-core into ' + TMP_DIR);
  execSync('npm install --prefix ' + TMP_DIR + ' puppeteer-core', { stdio: 'inherit' });
  puppeteer = createRequire(TMP_DIR + '/package.json')('puppeteer-core');
}

const browser = await puppeteer.launch({
  executablePath: process.env.CHROMIUM_PATH || '/usr/lib/chromium/chromium',
  headless: false,
  userDataDir: TMP_DIR + '/chrome-profile',
  defaultViewport: null,
  args: ['--ozone-platform=wayland', '--no-first-run', '--disable-dev-shm-usage', '--window-size=1280,900'],
});

async function selectEvent(page, title) {
  const current = await page.$eval(SEL.switcher, (el) => el.textContent || '').catch(() => '');
  if (current.includes(title)) return;
  await clickSel(page, SEL.switcher);
  await page.waitForSelector(SEL.pickerRow, { timeout: 10000 });
  const clicked = await page.evaluate((sel, wanted) => {
    for (const row of document.querySelectorAll(sel.pickerRow)) {
      const t = row.querySelector(sel.pickerTitle);
      if (t && t.textContent.trim() === wanted) { row.click(); return true; }
    }
    return false;
  }, SEL, title);
  if (!clicked) throw new Error('event not in picker: ' + title);
  await page.waitForFunction((sel, wanted) => {
    const el = document.querySelector(sel.switcher);
    return el && el.textContent.includes(wanted);
  }, { timeout: 10000 }, SEL, title);
}

async function signupViaUi(page, title) {
  await selectEvent(page, title);
  if (title === JAZZ_TITLE) {
    const picked = await page.evaluate((sel) => {
      const free = document.querySelector(sel.freeSeat);
      if (free) { free.click(); return (free.textContent || '').trim().slice(0, 20); }
      return null;
    }, SEL);
    console.log(nowTime() + ' jazz free seat ' + (picked ? 'clicked: ' + picked : 'none (full, waitlist form)'));
    await sleep(800);
  }
  await clickSel(page, SEL.dockCta);
  await page.waitForSelector(SEL.nameInput, { visible: true, timeout: 10000 });
  const person = nextPerson();
  await page.type(SEL.nameInput, person.name, { delay: 45 });
  await page.type(SEL.emailInput, person.email, { delay: 30 });
  await sleep(600);
  await clickSel(page, SEL.submit);
  const outcome = await page.waitForFunction((sel) => {
    const toast = document.querySelector(sel.toast);
    if (toast && toast.textContent.trim()) return toast.textContent.trim();
    const err = document.querySelector(sel.formError);
    if (err && err.textContent.trim()) return 'error: ' + err.textContent.trim();
    return null;
  }, { timeout: 15000 }, SEL).then((h) => h.jsonValue()).catch(() => 'no confirmation seen');
  console.log(nowTime() + ' UI signup ' + title + ': ' + outcome);
  await page.screenshot({ path: TMP_DIR + '/watch-last.png' });
  await sleep(3000);
}

const pageA = (await browser.pages())[0] || await browser.newPage();
await pageA.setViewport({ width: 1280, height: 900 });
await pageA.goto(BASE, { waitUntil: 'networkidle2', timeout: 30000 });
await selectEvent(pageA, CONCERT_TITLE);
let pageB;
try {
  const session = await browser.target().createCDPSession();
  const { targetId } = await session.send('Target.createTarget', { url: BASE, newWindow: true });
  const target = await browser.waitForTarget((t) => t._targetId === targetId, { timeout: 10000 });
  pageB = await target.page();
} catch {
  pageB = await browser.newPage();
  await pageB.goto(BASE, { waitUntil: 'networkidle2', timeout: 30000 });
}
await pageB.setViewport({ width: 1280, height: 900 });
await pageB.bringToFront();
console.log(nowTime() + ' watch windows open at ' + BASE + ' (A concert, B signups)');

const watchSeconds = Number(process.env.WATCH_SECONDS || 0);
const deadline = watchSeconds > 0 ? Date.now() + watchSeconds * 1000 : Infinity;
let stopping = false;
process.on('SIGINT', () => { stopping = true; });
(async () => {
  while (!stopping && Date.now() < deadline) {
    await sleep(10000);
    try {
      await pageA.reload({ waitUntil: 'networkidle2', timeout: 20000 });
      await selectEvent(pageA, CONCERT_TITLE);
    } catch { /* keep watching */ }
  }
})();
let turn = 0;
while (!stopping && Date.now() < deadline) {
  try {
    await signupViaUi(pageB, turn % 2 === 0 ? CONCERT_TITLE : JAZZ_TITLE);
  } catch (err) {
    console.log(nowTime() + ' UI signup failed: ' + err.message);
    await pageB.goto(BASE, { waitUntil: 'networkidle2', timeout: 30000 }).catch(() => {});
  }
  turn += 1;
  const interval = Number(process.env.WATCH_INTERVAL_SECONDS || (30 + Math.random() * 15));
  const waitMs = Math.min(interval * 1000, Math.max(0, deadline - Date.now()));
  if (waitMs > 0 && !stopping) await sleep(waitMs);
}
await pageA.screenshot({ path: TMP_DIR + '/watch-concert.png' }).catch(() => {});
await pageB.screenshot({ path: TMP_DIR + '/watch-signups.png' }).catch(() => {});
console.log(nowTime() + ' watch done, screenshots in ' + TMP_DIR);
await browser.close();
