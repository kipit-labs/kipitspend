// The demo's server: kipitspend's own, built for WebAssembly (make demo), in a worker so the page stays smooth.
import { memoryFiles } from "./files";
import wasm from "./gen/server.bin?url";
import runtime from "./gen/wasm_exec.js?url";
import type { Answer, Ask } from "./protocol";

type Handle = (method: string, url: string, headers: [string, string][], body: Uint8Array) => Promise<Answer>;
type Go = { env: Record<string, string>; importObject: WebAssembly.Imports; run(i: WebAssembly.Instance): Promise<void> };

const scope = self as unknown as { fs: unknown; Go: new () => Go; kipitReady: (h: Handle) => void };

async function start(): Promise<Handle> {
  scope.fs = memoryFiles(); // before the runtime, which has one that only fails
  await import(/* @vite-ignore */ new URL(runtime, location.origin).href);
  const go = new scope.Go();
  go.env = {
    KIPITSPEND_APP_URL: location.origin,
    KIPITSPEND_DATA_DIR: "/data",
    KIPITSPEND_SETUP_TOKEN: "demo",
    KIPITSPEND_RATES_URL: "off",
    KIPITSPEND_ADMIN_MFA: "false", // the admin pages without a second factor to set up
  };
  // Gzipped by the build: GitHub Pages wouldn't.
  const res = await fetch(wasm);
  if (!res.ok || !res.body) throw new Error(`server.bin: ${res.status}`);
  const size = Number(res.headers.get("Content-Length"));
  let read = 0;
  const counted = new TransformStream<Uint8Array<ArrayBuffer>, Uint8Array<ArrayBuffer>>({
    transform(part, to) {
      read += part.length;
      if (size) self.postMessage(Math.min(read / size, 1));
      to.enqueue(part);
    },
  });
  const code = new Response(res.body.pipeThrough(counted).pipeThrough(new DecompressionStream("gzip")), { headers: { "Content-Type": "application/wasm" } });
  const { instance } = await WebAssembly.instantiateStreaming(code, go.importObject);
  return new Promise((resolve, reject) => {
    scope.kipitReady = resolve;
    go.run(instance).then(() => reject(new Error("the server stopped")), reject);
  });
}

const started = start();
started.then(
  () => self.postMessage("ready"),
  (err: unknown) => self.postMessage(String(err)),
);

self.onmessage = async ({ data, ports: [port] }: MessageEvent<Ask>) => {
  try {
    const handle = await started;
    const answer = await handle(data.method, data.url, data.headers, new Uint8Array(data.body));
    port.postMessage(answer, [answer.body.buffer]);
  } catch (err) {
    console.error(err);
    port.postMessage(null);
  }
};
