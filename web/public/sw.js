// event-seats service worker: keep the client usable when the server is
// down or being replaced. Availability over consistency: serve the last
// known shell/assets and events data, marked as cached so the UI can show
// its stale-data notice. Bump CACHE_VERSION to drop old caches.

const CACHE_VERSION = 'v1';
const STATIC_CACHE = 'event-seats-static-' + CACHE_VERSION;
const API_CACHE = 'event-seats-api-' + CACHE_VERSION;
const API_TIMEOUT_MS = 3000;

self.addEventListener('install', (event) => {
  event.waitUntil(self.skipWaiting());
});

self.addEventListener('activate', (event) => {
  event.waitUntil(
    (async () => {
      const names = await caches.keys();
      await Promise.all(
        names
          .filter((name) => name !== STATIC_CACHE && name !== API_CACHE)
          .map((name) => caches.delete(name)),
      );
      await self.clients.claim();
    })(),
  );
});

// Only the public tenant and events reads are cached. Admin, registration and
// cancel-link traffic carries personal data and is never cached; neither
// is any write.
function isCacheableApi(url) {
  return /^\/api\/(t\/[a-z0-9-]+\/)?(tenant|events(\/\d+)?)$/.test(url.pathname);
}

async function withCachedMark(response) {
  const headers = new Headers(response.headers);
  headers.set('x-event-seats-cached', '1');
  const body = await response.arrayBuffer();
  return new Response(body, {
    status: response.status,
    statusText: response.statusText,
    headers,
  });
}

async function networkFirstApi(request) {
  const cache = await caches.open(API_CACHE);
  const controller = new AbortController();
  const timer = setTimeout(() => controller.abort(), API_TIMEOUT_MS);
  try {
    const response = await fetch(request, { signal: controller.signal });
    // The admin view of an event has names and emails; the server marks it
    // no-store and it must not outlive the session.
    const noStore = (response.headers.get('cache-control') || '').includes('no-store');
    if (response.ok && !noStore) {
      const headers = new Headers(response.headers);
      headers.set('x-event-seats-cached-at', String(Date.now()));
      const body = await response.clone().arrayBuffer();
      await cache.put(
        request,
        new Response(body, {
          status: response.status,
          statusText: response.statusText,
          headers,
        }),
      );
    }
    return response;
  } catch (err) {
    const cached = await cache.match(request);
    if (cached) return withCachedMark(cached);
    throw err;
  } finally {
    clearTimeout(timer);
  }
}

// Stale-while-revalidate for the app shell and same-origin static assets
// (hashed build files, favicon). Navigations fall back to the cached
// shell so client-side routes still load offline.
async function staleWhileRevalidate(request) {
  const cache = await caches.open(STATIC_CACHE);
  let cached = await cache.match(request, { ignoreSearch: true });
  if (!cached && request.mode === 'navigate') {
    cached = await cache.match('/', { ignoreSearch: true });
  }
  const network = fetch(request)
    .then(async (response) => {
      if (response.ok) {
        await cache.put(request, response.clone());
        if (request.mode === 'navigate') {
          await cache.put('/', response.clone());
        }
      }
      return response;
    })
    .catch((err) => {
      if (cached) return cached;
      throw err;
    });
  return cached || network;
}

self.addEventListener('fetch', (event) => {
  const { request } = event;
  if (request.method !== 'GET') return;
  const url = new URL(request.url);
  if (url.origin !== self.location.origin) return;
  if (url.pathname === '/sw.js') return;
  if (isCacheableApi(url)) {
    event.respondWith(networkFirstApi(request));
    return;
  }
  if (url.pathname.startsWith('/api/')) return;
  // Recordings are large, and videos are fetched in ranges, which a cache
  // cannot store.
  if (url.pathname.startsWith('/bots/')) return;
  event.respondWith(staleWhileRevalidate(request));
});
