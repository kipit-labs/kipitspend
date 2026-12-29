// What the form for an entry needs, kept on the device to add one when the app is opened with no connection: who is
// signed in, their spaces, categories and their rules, payment methods and rates, and the shared spaces opened here. No entry nor
// total: old figures would look live. Gone once signed out.
import { dehydrate, hydrate, QueryClient, type DehydratedState, type QueryKey } from "@tanstack/react-query";

import { queryKeyHash, type AuthState } from "./api";

const KEY = "kipitspend.kept";

type Kept = { user: string; queries: DehydratedState["queries"] };

const isKept = ([area, , part]: QueryKey) =>
  ["auth", "spaces", "categories", "payment-methods", "rate"].includes(String(area)) ||
  (area === "category-rules" && part === undefined) ||
  (area === "groups" && (part === undefined || part === "categories" || part === "rules"));

function read(): Kept | null {
  try {
    return JSON.parse(localStorage.getItem(KEY) ?? "null") as Kept | null;
  } catch {
    return null; // storage blocked, or not ours
  }
}

export const hasKept = () => read() !== null;

export function forgetKept() {
  try {
    localStorage.removeItem(KEY);
  } catch {
    // Storage blocked: nothing was kept.
  }
}

/** Keeps what qc loads from now on; signed out, forgets it. */
export function keep(qc: QueryClient) {
  qc.getQueryCache().subscribe((e) => {
    if (e.type !== "updated" || e.action.type !== "success" || !isKept(e.query.queryKey)) return;
    const auth = qc.getQueryData<AuthState>(["auth"]);
    if (!auth) return;
    if (!auth.user) return forgetKept();
    const user = auth.user.id;
    const { queries } = dehydrate(qc, { shouldDehydrateQuery: (q) => q.state.status === "success" && isKept(q.queryKey) });
    const fresh = new Set(queries.map((q) => q.queryHash));
    const last = read();
    const older = last?.user === user ? last.queries.filter((q) => !fresh.has(q.queryHash)) : [];
    try {
      localStorage.setItem(KEY, JSON.stringify({ user, queries: [...older, ...queries] } satisfies Kept));
    } catch {
      // Storage full or blocked: opened offline, the app only says so.
    }
  });
}

/** A client that answers with what was kept, its failed mutations handled as qc's. */
export function openKept(qc: QueryClient) {
  const kept = new QueryClient({
    mutationCache: qc.getMutationCache(),
    defaultOptions: {
      queries: { staleTime: Infinity, gcTime: Infinity, retry: false, queryKeyHashFn: queryKeyHash },
    },
  });
  hydrate(kept, { mutations: [], queries: read()?.queries ?? [] });
  return kept;
}
