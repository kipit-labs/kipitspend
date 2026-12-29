import type { Found } from "./extract";
import type { Ask } from "./worker";

/** Reads a receipt's photo, a file or its URL. The reader is started for it and stopped after: its memory is too much to
 * hold on a phone. Throws when it can't be read, or offline before the first time. */
export async function readReceipt(photo: Blob | string, places: number, today: string): Promise<Found> {
  const file = typeof photo === "string" ? await (await fetch(photo)).blob() : photo;
  const worker = new Worker(new URL("./worker.ts", import.meta.url), { type: "module" });
  try {
    return await new Promise<Found>((done, fail) => {
      worker.onmessage = ({ data }: MessageEvent<Found | string>) => (typeof data === "string" ? fail(new Error(data)) : done(data));
      worker.onerror = (e) => {
        e.preventDefault(); // said in the form
        fail(new Error(e.message));
      };
      worker.postMessage({ photo: file, places, today } satisfies Ask);
    });
  } finally {
    worker.terminate();
  }
}
