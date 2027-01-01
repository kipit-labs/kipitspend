// The entries typed with no connection, kept on the device until the server has them. Read from localStorage each time,
// never from memory: another tab may have added its own.
import { useQuery, useQueryClient } from "@tanstack/react-query";
import { useMemo, useSyncExternalStore } from "react";
import { useTranslation } from "react-i18next";
import { toast } from "sonner";

import { refreshGroup } from "@/features/groups/queries";
import i18n from "@/i18n";
import { api, ApiError, type Article, type EntryInput, type GroupEntryInput, type Space, type User } from "@/lib/api";
import { useMe } from "@/lib/auth";
import { errorMessage } from "@/lib/errors";

import { forgetPhoto, keepPhoto, keptPhoto, shrink, type Page } from "./photos";
import { refreshEntries } from "./queries";

const KEY = "kipitspend.waiting";
const RETRY_MS = 30_000;

/** An entry to add, a personal space's or a shared one's (ledger). */
export type ToSend = {
  /** Its key: the server adds it once however often it is sent. */
  id: string;
  /** The account that typed it, the only one that sends it. */
  by: string;
  space: Pick<Space, "id" | "name" | "currency">;
  /** What it is called: its note, else its category. */
  title: string;
  /** The photos of its receipt still to send, in order: each is kept under its key in photos.ts. text is what was read on it, articles those corrected. */
  photos?: { key: string; text?: string; articles?: Article[] }[];
  /** Its id at the server, once only its photos wait. */
  added?: string;
} & ({ to: "entries"; body: EntryInput } | { to: "ledger"; body: GroupEntryInput });

/** One kept; error is why the server refused it: it goes again only when asked to. */
export type Waiting = ToSend & { error?: Pick<ApiError, "status" | "message" | "code" | "params"> };

function raw() {
  try {
    return localStorage.getItem(KEY);
  } catch {
    return null; // storage blocked
  }
}

function parse(s: string | null): Waiting[] {
  try {
    // One kept by a version where an entry had one photo, under its entry's key.
    return (JSON.parse(s ?? "[]") as (Waiting & { photo?: boolean; text?: string })[]).map(({ photo, text, ...w }) => (photo ? { ...w, photos: [{ key: w.id, text }] } : w));
  } catch {
    return [];
  }
}

const listeners = new Set<() => void>();
const subscribe = (f: () => void) => {
  listeners.add(f);
  addEventListener("storage", f);
  return () => {
    listeners.delete(f);
    removeEventListener("storage", f);
  };
};

/** Throws when the device can't keep it. */
function change(f: (list: Waiting[]) => Waiting[]) {
  localStorage.setItem(KEY, JSON.stringify(f(parse(raw()))));
  listeners.forEach((l) => l());
}

export const waitingOf = (user: string) => parse(raw()).filter((w) => w.by === user);

/** The entries user typed that wait on this device, the oldest first. */
export function useWaiting(user: string): Waiting[] {
  const all = useSyncExternalStore(subscribe, raw);
  return useMemo(() => parse(all).filter((w) => w.by === user), [all, user]);
}

/** Keeps w, in the place of the one of its id. */
export const put = (w: Waiting) => change((list) => [...list.filter((x) => x.id !== w.id), w]);

export function drop(id: string) {
  const had = photosOf(id);
  change((list) => list.filter((x) => x.id !== id));
  forget(had);
}

const photosOf = (id: string) => parse(raw()).find((x) => x.id === id)?.photos ?? [];

/** Forgets the photos of had that left doesn't have: nothing shows them any more. */
function forget(had: { key: string }[], left: { key: string }[] = []) {
  for (const { key } of had) if (!left.some((p) => p.key === key)) void forgetPhoto(key).catch(() => {});
}

/** An account deleted takes its own with it. */
export const dropAll = (user: string) => waitingOf(user).forEach((w) => drop(w.id));

/** Sends it again with the others. */
export const retry = (id: string) => change((list) => list.map((x) => (x.id === id ? { ...x, error: undefined } : x)));

const final = (err: unknown): err is ApiError => err instanceof ApiError && err.status < 500 && ![401, 408, 429].includes(err.status);

/** Whether the server refused w for good: anything else (no answer, a server error, another account signed in since)
 * may pass later. A personal space is always there for its own account: not found, it is another one asking. */
export const refused = (w: ToSend, err: unknown): err is ApiError =>
  final(err) &&
  err.code !== "other_account" &&
  !(w.to === "entries" && err.status === 404);

/** Adds w unless it is there already, then its photos, each leaving w.photos once sent. One the server refuses is given up:
 * the entry is there. */
async function send(w: ToSend, home: string, files: Map<string, Blob>) {
  w.added ??= await sendEntry(w, home);
  for (const { key, text, articles } of w.photos ?? []) {
    const file = files.get(key);
    try {
      if (file) {
        const { id } = await api.addReceipt(w.space.id, w.added, key, file);
        if (text) await api.putReceiptText(w.space.id, w.added, id, text);
        if (articles) await api.putArticles(w.space.id, w.added, id, articles);
      }
    } catch (err) {
      if (!final(err)) throw err;
      toast.error(i18n.t("receipt.notAdded"), { description: errorMessage(err) });
    }
    w.photos = w.photos!.filter((p) => p.key !== key);
  }
}

/** A rate not known offline is its date's by now, or the last one used for the pair; with none, the server refuses the
 * entry. */
async function sendEntry(w: ToSend, home: string) {
  let body = w.body;
  if (w.to === "entries" && w.body.currency !== home && !w.body.rate)
    body = { ...w.body, rate: (await api.rate(w.body.currency, home, w.body.date))?.rate };
  return (await api.add(w.space.id, w.to, { ...body, key: w.id, by: w.by })).id;
}

/** Adds w, with the photos picked for its receipt: true once the server has all of it, false when some waits on this
 * device. Throws when the server refuses the entry. */
export async function add(w: ToSend, home: string, pages: Page[] = []): Promise<boolean> {
  const files = new Map<string, Blob>();
  for (const p of pages) if (p.file) files.set(p.key, await shrink(p.file));
  w.photos = pages.map(({ key, text, articles }) => ({ key, text, articles }));
  try {
    await send(w, home, files);
  } catch (err) {
    if (refused(w, err)) throw err;
    try {
      for (const { key } of w.photos) await keepPhoto(key, files.get(key)!);
      const had = photosOf(w.id);
      put(w);
      forget(had, w.photos);
    } catch {
      throw new ApiError(0, "not kept", "not_kept"); // the form stays open with it
    }
    return false;
  }
  if (waitingOf(w.by).some((x) => x.id === w.id)) drop(w.id);
  return true;
}

/** Sends what waits of me, calling sent for each; throws when some couldn't go. One refused stays, with the reason. */
export async function flush(me: Pick<User, "id" | "homeCurrency">, sent: () => void) {
  let failed: unknown;
  for (const w of waitingOf(me.id).filter((w) => !w.error)) {
    const files = new Map<string, Blob>();
    const had = w.photos ?? [];
    try {
      for (const { key } of had) {
        const file = await keptPhoto(key);
        if (file) files.set(key, file);
      }
    } catch (err) {
      failed = err; // the device's storage, not the connection: the others may go
      continue;
    }
    try {
      await send(w, me.homeCurrency, files);
      drop(w.id);
      sent();
    } catch (err) {
      if (refused(w, err)) {
        const { status, message, code, params } = err;
        change((list) => list.map((x) => (x.id === w.id ? { ...x, error: { status, message, code, params } } : x)));
        continue;
      }
      if (w.added) {
        change((list) => list.map((x) => (x.id === w.id ? { ...x, added: w.added, photos: w.photos } : x)));
        forget(had, w.photos);
      }
      if (!(err instanceof ApiError && err.status >= 500)) throw err;
      failed = err; // it may be this one's alone
    }
  }
  if (failed) throw failed;
}

export const sendingKey = ["waiting"];

/** Sends what waits: as the app opens, comes back to the front or online, and every so often while some do. iPhones
 * have no Background Sync: closed, the app sends nothing. */
export function useSendWaiting() {
  const { t } = useTranslation();
  const qc = useQueryClient();
  const me = useMe();
  const some = useWaiting(me.id).some((w) => !w.error);
  useQuery({
    queryKey: [...sendingKey, me.id],
    queryFn: async () => {
      let count = 0;
      try {
        await flush(me, () => count++);
      } finally {
        if (count) {
          refreshEntries(qc);
          refreshGroup(qc);
          toast.success(t("waiting.sent", { count }));
        }
      }
      return count;
    },
    enabled: some,
    retry: false,
    refetchInterval: RETRY_MS,
  });
}
