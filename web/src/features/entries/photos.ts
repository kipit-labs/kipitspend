// The photos of the entries waiting on this device (outbox.ts), each under its entry's key: localStorage is too small
// for them. Kept as bytes: not every Safari can store a Blob.
import { api, type Receipt } from "@/lib/api";

const STORE = "photos";

async function run<T>(mode: IDBTransactionMode, f: (s: IDBObjectStore) => IDBRequest<T>): Promise<T> {
  const db = await new Promise<IDBDatabase>((done, fail) => {
    const r = indexedDB.open("kipitspend", 1);
    r.onupgradeneeded = () => r.result.createObjectStore(STORE);
    r.onsuccess = () => done(r.result);
    r.onerror = () => fail(r.error);
  });
  try {
    return await new Promise<T>((done, fail) => {
      const tx = db.transaction(STORE, mode);
      const r = f(tx.objectStore(STORE));
      tx.oncomplete = () => done(r.result);
      tx.onabort = () => fail(tx.error);
    });
  } finally {
    db.close();
  }
}

export async function keepPhoto(id: string, photo: Blob) {
  const bytes = await photo.arrayBuffer();
  await run("readwrite", (s) => s.put(bytes, id));
}

export async function keptPhoto(id: string): Promise<Blob | undefined> {
  const bytes = await run<ArrayBuffer | undefined>("readonly", (s) => s.get(id));
  return bytes && new Blob([bytes]);
}

export const forgetPhoto = (id: string) => run("readwrite", (s) => s.delete(id));

/** What the server takes (internal/domain/receipt.go), told before a photo is sent for nothing. */
export const TYPES = ["image/jpeg", "image/png", "image/webp", "image/gif"];
export const MAX_BYTES = 10 << 20;
/** How long a photo's longer side stays: enough to read a receipt, and far less to send than a phone's. */
const MAX_SIDE = 2560;

/** A photo (JPEG) larger than MAX_SIDE made that size, upright; any other picture, and one that can't be read here, as
 * it is: the server judges it. */
export async function shrink(photo: Blob): Promise<Blob> {
  if (photo.type !== "image/jpeg") return photo;
  const url = URL.createObjectURL(photo);
  try {
    const img = new Image();
    img.src = url;
    await img.decode();
    const scale = MAX_SIDE / Math.max(img.naturalWidth, img.naturalHeight);
    if (scale >= 1) return photo;
    const canvas = document.createElement("canvas");
    canvas.width = Math.round(img.naturalWidth * scale);
    canvas.height = Math.round(img.naturalHeight * scale);
    canvas.getContext("2d")!.drawImage(img, 0, 0, canvas.width, canvas.height);
    return (await new Promise<Blob | null>((done) => canvas.toBlob(done, "image/jpeg", 0.88))) ?? photo;
  } catch {
    return photo;
  } finally {
    URL.revokeObjectURL(url);
  }
}

/** An entry's receipt in its form. file is the photo picked, null once taken away, undefined for the one the entry has,
 * if any; text is what was read on it here. */
export type Photo = { file?: Blob | null; text?: string };

/** Saves what the form did to the receipt the entry has. */
export async function saveReceipt(space: string, entry: string, { file, text }: Photo, had?: Receipt) {
  if (file === null) return api.deleteReceipt(space, entry);
  const receipt = file ? await api.putReceipt(space, entry, await shrink(file)) : had;
  if (receipt && text) await api.putReceiptText(space, entry, receipt.id, text);
}
