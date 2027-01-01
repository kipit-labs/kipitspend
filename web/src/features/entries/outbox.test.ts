import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { ApiError } from "@/lib/api";

import { add, drop, flush, put, waitingOf, type ToSend } from "./outbox";

const me = { id: "ana", homeCurrency: "EUR" };
const entry = (id: string, more: Partial<Extract<ToSend, { to: "entries" }>["body"]> = {}): ToSend => ({
  id,
  by: "ana",
  space: { id: "s-ana", name: "", currency: "EUR" },
  title: id,
  to: "entries",
  body: { kind: "expense", date: "2026-12-29", amount: 500, currency: "EUR", categoryId: "food", note: "", ...more },
});

const photos = vi.hoisted(() => new Map<string, Blob>());
vi.mock("./photos", () => ({
  shrink: async (p: Blob) => p,
  keepPhoto: async (id: string, p: Blob) => void photos.set(id, p),
  keptPhoto: async (id: string) => photos.get(id),
  forgetPhoto: async (id: string) => void photos.delete(id),
}));

type Sent = { path: string; body?: Record<string, unknown> };
let sent: Sent[];
/** What the server answers: a status with a code, or null for no connection. */
let answer: (s: Sent) => { status: number; json?: unknown } | null;

beforeEach(() => {
  const kept = new Map<string, string>();
  vi.stubGlobal("localStorage", { getItem: (k: string) => kept.get(k) ?? null, setItem: (k: string, v: string) => void kept.set(k, v) });
  sent = [];
  answer = () => ({ status: 201, json: {} });
  vi.stubGlobal("fetch", async (path: string, init: RequestInit) => {
    const s = { path, body: typeof init.body === "string" ? JSON.parse(init.body) : undefined };
    sent.push(s);
    const a = answer(s);
    if (!a) throw new TypeError("no connection");
    return new Response(JSON.stringify(a.json ?? {}), { status: a.status });
  });
});
afterEach(() => vi.unstubAllGlobals());

const ids = () => waitingOf("ana").map((w) => w.id);
const refusal = { status: 400, json: { code: "category_archived", error: "archived" } };

describe("add", () => {
  it("keeps nothing once the server has it", async () => {
    expect(await add(entry("a"), "EUR")).toBe(true);
    expect(ids()).toEqual([]);
    expect(sent[0]).toMatchObject({ path: "/api/spaces/s-ana/entries", body: { key: "a", by: "ana", amount: 500 } });
  });

  it("keeps it without an answer, after a server error or once signed out", async () => {
    for (const [id, a] of [["a", null], ["b", { status: 502 }], ["c", { status: 401 }]] as const) {
      answer = () => a;
      expect(await add(entry(id), "EUR")).toBe(false);
    }
    expect(ids()).toEqual(["a", "b", "c"]);
  });

  it("gives a refusal back to the form", async () => {
    answer = () => refusal;
    await expect(add(entry("a"), "EUR")).rejects.toMatchObject({ code: "category_archived" });
    expect(ids()).toEqual([]);
  });

  it("says so when the device can't keep it", async () => {
    answer = () => null;
    vi.stubGlobal("localStorage", { getItem: () => null, setItem: () => { throw new DOMException("full", "QuotaExceededError"); } });
    await expect(add(entry("a"), "EUR")).rejects.toMatchObject({ code: "not_kept" });
  });
});

describe("flush", () => {
  it("sends the account's own, with the same key each time", async () => {
    put(entry("a"));
    put({ ...entry("b"), by: "bo" });
    answer = () => null;
    await expect(flush(me, () => {})).rejects.toThrow("no connection");
    answer = () => ({ status: 201 });
    const done = vi.fn();
    await flush(me, done);
    expect(sent.map((s) => s.body?.key)).toEqual(["a", "a"]);
    expect(done).toHaveBeenCalledOnce();
    expect(ids()).toEqual([]);
    expect(waitingOf("bo")).toHaveLength(1);
  });

  it("keeps a refused one with the reason, doesn't send it again by itself, and sends the others", async () => {
    put(entry("a"));
    put(entry("b"));
    answer = (s) => (s.body?.key === "a" ? refusal : { status: 201 });
    await flush(me, () => {});
    await flush(me, () => {});
    expect(waitingOf("ana")).toMatchObject([{ id: "a", error: { code: "category_archived" } }]);
    expect(sent).toHaveLength(2);
  });

  it("goes past a server error, and stops when another account is signed in", async () => {
    put(entry("a"));
    put(entry("b"));
    answer = (s) => ({ status: s.body?.key === "a" ? 500 : 201 });
    await expect(flush(me, () => {})).rejects.toBeInstanceOf(ApiError);
    expect(ids()).toEqual(["a"]);
    put(entry("c"));
    sent = [];
    for (const a of [{ status: 409, json: { code: "other_account" } }, { status: 404, json: { code: "not_found" } }]) {
      answer = () => a;
      await expect(flush(me, () => {})).rejects.toBeInstanceOf(ApiError);
    }
    expect(sent).toHaveLength(2);
    expect(waitingOf("ana").map((w) => w.error)).toEqual([undefined, undefined]);
  });

  it("doesn't bring back one removed meanwhile", async () => {
    put(entry("a"));
    answer = () => {
      drop("a");
      return refusal;
    };
    await flush(me, () => {});
    expect(ids()).toEqual([]);
  });

  it("takes the last rate used for one not known offline, and keeps the entry when there is none", async () => {
    put(entry("a", { currency: "GBP" }));
    put(entry("b", { currency: "GBP", rate: "1.2" }));
    answer = (s) => (s.path.startsWith("/api/rates") ? { status: 200, json: { rate: "1.15" } } : { status: 201 });
    await flush(me, () => {});
    expect(sent.map((s) => s.body?.rate)).toEqual([undefined, "1.15", "1.2"]);
    put(entry("c", { currency: "USD" }));
    answer = (s) => (s.path.startsWith("/api/rates") ? { status: 404 } : { status: 400, json: { code: "invalid_rate" } });
    await flush(me, () => {});
    expect(waitingOf("ana")).toMatchObject([{ id: "c", error: { code: "invalid_rate" } }]);
  });
});

describe("a receipt's photos", () => {
  const file = new Blob(["page 1"]);
  const second = new Blob(["page 2"]);
  const pages = [{ key: "p1", file }, { key: "p2", file: second }];
  const isPhoto = (s: Sent) => s.path.includes("/receipts?");
  const paths = () => sent.map((s) => s.path.replace("/api/spaces/s-ana/", ""));

  it("go in order, each with the text read on it once the server has it", async () => {
    answer = () => null;
    expect(await add(entry("a"), "EUR", [{ ...pages[0]!, text: "TOTAL 5,00", articles: [{ name: "Tea", amount: 500 }] }, pages[1]!])).toBe(false);
    sent = [];
    answer = (s) => ({ status: 200, json: { id: isPhoto(s) ? `r-${s.path.slice(-2)}` : "e1" } });
    await flush(me, () => {});
    expect(paths()).toEqual(["entries", "entries/e1/receipts?key=p1", "entries/e1/receipts/r-p1/text", "entries/e1/receipts/r-p1/articles", "entries/e1/receipts?key=p2"]);
    expect(sent[2]!.body).toEqual({ text: "TOTAL 5,00" });
    expect(sent[3]!.body).toEqual({ articles: [{ name: "Tea", amount: 500 }] });
    expect(ids()).toEqual([]);
    expect(photos.size).toBe(0);
  });

  it("wait with their entry, which is added once, and only those left are sent again", async () => {
    answer = () => null;
    expect(await add(entry("a"), "EUR", pages)).toBe(false);
    expect([...photos]).toEqual([["p1", file], ["p2", second]]);
    answer = (s) => (s.path.endsWith("key=p2") ? null : { status: 201, json: { id: "e1" } });
    await expect(flush(me, () => {})).rejects.toThrow("no connection");
    expect(waitingOf("ana")).toMatchObject([{ id: "a", added: "e1", photos: [{ key: "p2" }] }]);
    expect([...photos.keys()]).toEqual(["p2"]);
    sent = [];
    answer = () => ({ status: 200 });
    await flush(me, () => {});
    expect(paths()).toEqual(["entries/e1/receipts?key=p2"]);
    expect(ids()).toEqual([]);
    expect(photos.size).toBe(0);
  });

  it("keeps only what the server hasn't when the connection goes halfway", async () => {
    answer = (s) => (s.path.endsWith("key=p2") ? null : { status: 201, json: { id: "e1" } });
    expect(await add(entry("a"), "EUR", pages)).toBe(false);
    expect(waitingOf("ana")).toMatchObject([{ added: "e1", photos: [{ key: "p2" }] }]);
    expect([...photos.keys()]).toEqual(["p2"]);
    drop("a");
    expect(photos.size).toBe(0);
  });

  it("gives up one the server refuses, not the others: the entry is there", async () => {
    answer = (s) => (s.path.endsWith("key=p1") ? { status: 400, json: { code: "invalid_picture" } } : { status: 201, json: { id: "e1" } });
    expect(await add(entry("a"), "EUR", pages)).toBe(true);
    expect(paths()).toEqual(["entries", "entries/e1/receipts?key=p1", "entries/e1/receipts?key=p2"]);
    expect(ids()).toEqual([]);
  });

  it("sends the one photo kept by the version before", async () => {
    photos.set("a", file);
    localStorage.setItem("kipitspend.waiting", JSON.stringify([{ ...entry("a"), photo: true, text: "TOTAL" }]));
    answer = () => ({ status: 200, json: { id: "x1" } });
    await flush(me, () => {});
    expect(paths()).toEqual(["entries", "entries/x1/receipts?key=a", "entries/x1/receipts/x1/text"]);
    expect(photos.size).toBe(0);
  });
});
