// kipitspend's service worker, as kipitfit's: the app opens with no signal, and says so.
// - Pages: the network first, else the last index.html (the app shell, nothing of an account in it), also when the
//   network answers a server error or takes over WAIT_MS. Signed out, / is the home page, never kept: it isn't the app.
// - /assets (hashed names): from the cache, else the network, kept; a new release's index.html drops what it doesn't name.
// - /api is never cached: old figures would look live. Offline, the app shows it is (src/lib/online.ts), and
//   adds entries from what it kept itself (src/lib/kept.ts).
// public/ is copied as is, so sw.js changes only when it is edited: a new release's page and assets come through the
// rules above, not a new worker. An edited sw.js installs on the next load and takes over the open tabs at once.

const SHELL = "shell";
const ASSETS = "assets";
const WAIT_MS = 4000;
// index.html whoever asks, signed in or not.
const APP = "/login";

const assetsOf = (html) => [...html.matchAll(/(?:src|href)="(\/assets\/[^"]+)"/g)].map((m) => m[1]);

self.addEventListener("install", (e) => {
  e.waitUntil(
    fetch(APP, { cache: "no-cache" })
      .then(keep)
      .catch(() => {}) // no shell kept yet: the next page load keeps it
      .then(() => self.skipWaiting()),
  );
});

self.addEventListener("activate", (e) => e.waitUntil(self.clients.claim()));

self.addEventListener("fetch", (e) => {
  const req = e.request;
  const url = new URL(req.url);
  if (url.origin !== self.location.origin || req.method !== "GET" || url.pathname.startsWith("/api/")) return;
  if (req.mode === "navigate") e.respondWith(page(e));
  else if (url.pathname.startsWith("/assets/")) e.respondWith(asset(e));
});

// The network's answer goes to the page as it came; keeping it happens beside, so a failed write (a full disk) never
// fails a page or a script, nor serves the last release's page online. During a deploy the proxy answers 502 or
// nothing for a while: the kept page then, rather than the error or a long wait.
async function page(e) {
  const network = fetch(e.request);
  e.waitUntil(network.then((res) => keep(res.clone())).catch(() => {})); // cloned before the page reads it
  const cached = await caches.match("/", { cacheName: SHELL });
  if (!cached) return network;
  const late = new Promise((resolve) => setTimeout(resolve, WAIT_MS, cached));
  return Promise.race([network.then((res) => (res.status >= 500 ? cached : res), () => cached), late]);
}

async function keep(res) {
  if (!res.ok || res.redirected || !res.headers.get("Content-Type")?.startsWith("text/html")) return;
  const html = await res.clone().text();
  if (!html.includes('<div id="root">')) return; // the home page, or any other that isn't the app
  const list = assetsOf(html);
  const shell = await caches.open(SHELL);
  const old = await shell.match("/");
  if (!old || assetsOf(await old.text()).join() !== list.join()) {
    // A release: its scripts and styles are kept before its page is (a failure leaves the last release whole), and
    // everything else goes, the last one's fonts and images too; this one's are kept again as they are used.
    const cache = await caches.open(ASSETS);
    await cache.addAll(list);
    for (const req of await cache.keys()) if (!list.includes(new URL(req.url).pathname)) await cache.delete(req);
  }
  // The response itself, so the page opened offline keeps its security headers (CSP and all).
  await shell.put("/", res);
}

async function asset(e) {
  const cache = await caches.open(ASSETS);
  const cached = await cache.match(e.request);
  if (cached) return cached;
  // Offline, a font never used yet is only missing: a rejection would be an uncaught error in the page.
  const res = await fetch(e.request).catch(() => new Response(null, { status: 504 }));
  // An HTML answer under an asset's name is a proxy's error page, not the asset.
  if (res.ok && !res.headers.get("Content-Type")?.startsWith("text/html")) {
    e.waitUntil(cache.put(e.request, res.clone()).catch(() => {}));
  }
  return res;
}
