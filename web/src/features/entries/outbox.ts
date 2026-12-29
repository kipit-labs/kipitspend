// The entries typed with no connection, kept on the device until the server has them. Read from localStorage each time,
// never from memory: another tab may have added its own.
import { useQuery, useQueryClient } from "@tanstack/react-query";
import { useMemo, useSyncExternalStore } from "react";
import { useTranslation } from "react-i18next";
import { toast } from "sonner";

import { refreshGroup } from "@/features/groups/queries";
import i18n from "@/i18n";
import { api, ApiError, type EntryInput, type GroupEntryInput, type Space, type User } from "@/lib/api";
import { useMe } from "@/lib/auth";
import { errorMessage } from "@/lib/errors";

import { forgetPhoto, keepPhoto, keptPhoto, shrink } from "./photos";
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
  /** Its receipt's photo is kept too, in photos.ts. */
  photo?: boolean;
  /** What was read on it. */
  text?: string;
  /** Its id at the server, once only its photo waits. */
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
    return JSON.parse(s ?? "[]") as Waiting[];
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
  const photo = parse(raw()).some((x) => x.id === id && x.photo);
  change((list) => list.filter((x) => x.id !== id));
  if (photo) void forgetPhoto(id).catch(() => {}); // nothing shows it any more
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

/** Adds w unless it is there already, then its photo. A photo the server refuses is given up: the entry is there. */
async function send(w: ToSend, home: string, photo?: Blob) {
  w.added ??= await sendEntry(w, home);
  if (!photo) return;
  try {
    const { id } = await api.putReceipt(w.space.id, w.added, photo);
    if (w.text) await api.putReceiptText(w.space.id, w.added, id, w.text);
  } catch (err) {
    if (!final(err)) throw err;
    toast.error(i18n.t("receipt.notAdded"), { description: errorMessage(err) });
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

/** Adds w, with its receipt's photo if any: true once the server has both, false when one waits on this device. Throws
 * when the server refuses the entry. */
export async function add(w: ToSend, home: string, picked?: Blob | null): Promise<boolean> {
  const photo = picked ? await shrink(picked) : undefined;
  try {
    await send(w, home, photo);
  } catch (err) {
    if (refused(w, err)) throw err;
    try {
      if (photo) await keepPhoto(w.id, photo);
      put({ ...w, photo: !!photo });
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
    let photo: Blob | undefined;
    try {
      if (w.photo) photo = await keptPhoto(w.id);
    } catch (err) {
      failed = err; // the device's storage, not the connection: the others may go
      continue;
    }
    try {
      await send(w, me.homeCurrency, photo);
      drop(w.id);
      sent();
    } catch (err) {
      if (refused(w, err)) {
        const { status, message, code, params } = err;
        change((list) => list.map((x) => (x.id === w.id ? { ...x, error: { status, message, code, params } } : x)));
        continue;
      }
      if (w.added) change((list) => list.map((x) => (x.id === w.id ? { ...x, added: w.added } : x)));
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
