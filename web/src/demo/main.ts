// The website's demo: the app and its server, both in this tab. Reloading starts it over.
import i18n, { isLanguage, setLanguage } from "@/i18n";

import type { Ask } from "./protocol";
import { seed } from "./seed";

const base = import.meta.env.BASE_URL;

/** Waits for the service worker to take this page's requests. */
async function control() {
  if (!("serviceWorker" in navigator)) throw new Error(i18n.t("demo.unsupported"));
  await navigator.serviceWorker.register(`${base}demo-sw.js`, { scope: base });
  if (navigator.serviceWorker.controller) return;
  const taken = new Promise((resolve) => navigator.serviceWorker.addEventListener("controllerchange", resolve, { once: true }));
  // A page reloaded past its cache is never taken: reloaded once more, it is.
  if ((await navigator.serviceWorker.ready).active?.state === "activated" && !navigator.serviceWorker.controller) {
    await Promise.race([taken, new Promise((resolve) => setTimeout(resolve, 1000))]);
    if (!navigator.serviceWorker.controller) {
      location.reload();
      await new Promise(() => {});
    }
  } else await taken;
}

/** A download link's request goes past the service worker: the page asks for the file, then gives it. */
async function download(e: MouseEvent) {
  const link = (e.target as Element).closest?.<HTMLAnchorElement>('a[download][href^="/api/"]');
  if (!link) return;
  e.preventDefault();
  const res = await fetch(link.href);
  if (!res.ok) return;
  const file = document.createElement("a");
  file.href = URL.createObjectURL(await res.blob());
  file.download = res.headers.get("Content-Disposition")?.match(/filename="?([^";]+)/)?.[1] ?? link.href.split("/").pop()!;
  file.click();
  setTimeout(() => URL.revokeObjectURL(file.href), 60_000);
}

async function start() {
  const server = new Worker(new URL("./server.ts", import.meta.url), { type: "module" });
  const ready = new Promise<void>((resolve, reject) => {
    server.onmessage = (e) => (e.data === "ready" ? resolve() : reject(new Error(String(e.data))));
    server.onerror = (e) => reject(new Error(e.message));
  });
  await Promise.all([ready, control()]);
  navigator.serviceWorker.addEventListener("message", (e: MessageEvent<Ask>) => server.postMessage(e.data, [e.ports[0], e.data.body]));
  navigator.serviceWorker.startMessages();
  // Another visit's: its space and entries are gone.
  for (const key of ["space", "kipitspend.kept", "kipitspend.waiting"]) localStorage.removeItem(key);
  document.addEventListener("click", (e) => void download(e), true);
  localStorage.setItem("kipitidy.install-dismissed", "1"); // the demo isn't to install
  await seed();
}

// The website's page says its language.
const lang = new URLSearchParams(location.search).get("lang");
if (isLanguage(lang)) {
  setLanguage(lang);
  history.replaceState(null, "", location.pathname);
}

const root = document.getElementById("root")!;
root.textContent = i18n.t("demo.starting");
root.setAttribute("role", "status");
root.className = "grid min-h-svh place-items-center p-4 text-center";
try {
  await start();
  root.textContent = "";
  root.removeAttribute("role");
  root.className = "";
  await import("../main");
} catch (err) {
  console.error(err);
  root.textContent = i18n.t("demo.failed", { error: err instanceof Error ? err.message : String(err) });
}
