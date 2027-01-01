// The photos of the entries waiting on this device (outbox.ts), each under its own key: localStorage is too small
// for them. Kept as bytes: not every Safari can store a Blob.
import { api, type Article, type Receipt } from "@/lib/api";

import type { Found } from "./reader/extract";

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

/** How many photos an entry has, at most (domain.MaxReceipts). */
export const MAX_PHOTOS = 5;

/** A photo of an entry's receipt in its form: one the entry has (saved), or one picked (file), sent under its key. What is
 * here was read on it, or corrected (articles), in this form: text and articles are to be kept. */
export type Page = { key: string; text?: string; found?: Found; articles?: Article[] } & ({ saved: Receipt; file?: undefined } | { file: Blob; saved?: undefined });

export const pagesOf = (receipts: Receipt[] = []): Page[] => receipts.map((saved) => ({ key: saved.id, saved }));

/** Makes the entry's photos those of its form. had are those it has, kept up to date: saved again after a failure, one sent
 * then taken out of the form goes. */
export async function saveReceipts(space: string, entry: string, pages: Page[], had: Receipt[]) {
  for (const r of had) if (!pages.some((p) => p.key === r.id || p.key === r.key)) await api.deleteReceipt(space, entry, r.id);
  for (const p of pages) {
    let id = p.saved?.id;
    if (p.file) {
      const r = await api.addReceipt(space, entry, p.key, await shrink(p.file));
      if (!had.some((h) => h.id === r.id)) had.push(r);
      id = r.id;
    }
    if (p.text) await api.putReceiptText(space, entry, id!, p.text);
    if (p.articles) await api.putArticles(space, entry, id!, p.articles);
  }
}
