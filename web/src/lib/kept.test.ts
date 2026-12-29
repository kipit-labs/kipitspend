import { QueryClient } from "@tanstack/react-query";
import { afterEach, beforeEach, expect, it, vi } from "vitest";

import { queryKeyHash, setSpace } from "./api";
import { hasKept, keep, openKept } from "./kept";

const client = () => {
  const qc = new QueryClient({ defaultOptions: { queries: { queryKeyHashFn: queryKeyHash } } });
  keep(qc);
  return qc;
};

beforeEach(() => {
  const kept = new Map<string, string>();
  vi.stubGlobal("localStorage", {
    getItem: (k: string) => kept.get(k) ?? null,
    setItem: (k: string, v: string) => void kept.set(k, v),
    removeItem: (k: string) => void kept.delete(k),
  });
});
afterEach(() => vi.unstubAllGlobals());

const categories = (qc: QueryClient, space: string) => {
  setSpace(space);
  return openKept(qc).getQueryData(["categories"]);
};

it("keeps what the form needs, never entries or totals, across openings", () => {
  let qc = client();
  qc.setQueryData(["auth"], { user: { id: "ana" } });
  setSpace("home");
  qc.setQueryData(["categories"], ["food"]);
  qc.setQueryData(["overview", "2026-12"], "figures");
  qc.setQueryData(["groups", "flat", "entries", "2026-12"], "figures");
  qc = client(); // opened again, in another space
  qc.setQueryData(["auth"], { user: { id: "ana" } });
  setSpace("flat");
  qc.setQueryData(["categories"], ["rent"]);
  expect(categories(qc, "home")).toEqual(["food"]);
  expect(categories(qc, "flat")).toEqual(["rent"]);
  expect(openKept(qc).getQueryData(["overview", "2026-12"])).toBeUndefined();
  expect(openKept(qc).getQueryData(["groups", "flat", "entries", "2026-12"])).toBeUndefined();
});

it("keeps nothing of the account before, nor once signed out", () => {
  let qc = client();
  qc.setQueryData(["auth"], { user: { id: "ana" } });
  setSpace("home");
  qc.setQueryData(["categories"], ["food"]);
  qc = client();
  qc.setQueryData(["auth"], { user: { id: "bo" } });
  expect(categories(qc, "home")).toBeUndefined();
  expect(hasKept()).toBe(true);
  qc.setQueryData(["auth"], { setupRequired: false });
  expect(hasKept()).toBe(false);
});
