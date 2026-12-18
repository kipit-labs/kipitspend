import type { Account, AuthState as AccountsState } from "@kipit-labs/accounts";

export { isAdmin } from "@kipit-labs/accounts";

export class ApiError extends Error {
  readonly status: number;
  /** Names the error for the UI, which shows errors.<code> in its language. */
  readonly code?: string;
  /** Values the message for code is built from, e.g. a length limit. */
  readonly params?: Record<string, string | number>;

  constructor(status: number, message: string, code?: string, params?: Record<string, string | number>) {
    super(message);
    this.status = status;
    this.code = code;
    this.params = params;
  }
}

/** A request to the API, path under /api; a failure throws ApiError. */
export async function request<T>(path: string, init: RequestInit = {}): Promise<T> {
  const headers = new Headers(init.headers);
  if (init.body) headers.set("Content-Type", "application/json");
  const res = await fetch(`/api${path}`, { ...init, headers, credentials: "same-origin" });
  if (!res.ok) {
    let body: { error?: string; code?: string; params?: Record<string, string | number> } = {};
    try {
      body = await res.json();
    } catch {
      // Non-JSON error body.
    }
    throw new ApiError(res.status, body.error ?? res.statusText, body.code, body.params);
  }
  return res.status === 204 ? (undefined as T) : ((await res.json()) as T);
}

/** The accounts package's requests, made by request so they throw ApiError: url is the full path, /api included. */
export const fetcher = <T>(url: string, init: RequestInit) => request<T>(url.replace(/^\/api/, ""), init);

/** The account of the accounts module, with the currency its totals are in. */
export type User = Account & { homeCurrency: string; /** IANA, "" until the app tells it. */ timeZone: string };

/** The accounts module's state; oidc is the provider's issuer, when there is one, account its account page when it is
 * kipitid. */
export type AuthState = AccountsState<User> & { oidc?: string; account?: string };

export type Kind = "expense" | "income";

export type Category = {
  id: string;
  kind: Kind;
  name: string;
  /** A name from lib/icons. */
  icon: string;
  colour: string;
  position: number;
  archived: boolean;
  /** The kind's fallback, never archived. */
  other: boolean;
};

export type CategoryInput = Pick<Category, "kind" | "name" | "icon" | "colour">;
export type CategoryEdit = Partial<Pick<Category, "name" | "icon" | "colour" | "archived">>;

/** An entry as typed: amount in minor units of currency, rate (a decimal string) for another than the home one. */
export type EntryInput = {
  kind: Kind;
  date: string;
  amount: number;
  currency: string;
  rate?: string;
  categoryId: string;
  /** One of the person's payment methods, none when absent. */
  methodId?: string;
  note: string;
};

export type Entry = EntryInput & {
  id: string;
  homeAmount: number;
  /** The template that made it. */
  recurringId?: string;
  createdAt: string;
  updatedAt: string;
};

/** How a person pays: a card, cash, an account. Archived, it leaves the choices but stays on its entries. */
export type PaymentMethod = { id: string; name: string; position: number; archived: boolean };

export type Unit = "day" | "week" | "month";

/** A template: an entry, its date the first (or next) one, made every `every` units. */
export type RecurringInput = EntryInput & { every: number; unit: Unit };

export type Recurring = Omit<RecurringInput, "date"> & { id: string; nextDate: string; paused: boolean };

export type Totals = { income: number; expense: number };

export type EntryFilter = { month?: string; category?: string; kind?: Kind; q?: string };

/** A page of entries, newest first, with the totals of all the filter picks; next asks for the page after. */
export type EntryPage = { entries: Entry[]; totals: Totals; next?: string };

/** A monthly limit in the home currency, on a spending category or, for "", on all spending. */
export type Budget = { categoryId: string; monthLimit: number };

export type Overview = {
  month: string;
  currency: string;
  /** The six months to month, oldest first. */
  months: (Totals & { month: string })[];
  byCategory: { categoryId: string; amount: number }[];
  budgets: Budget[];
  latest: Entry[];
};

/** A row of a file to import, in the home currency. */
export type ImportRow = { date: string; kind: Kind; amount: number; note: string; categoryId?: string };
export type Checked = { duplicate: boolean; categoryId: string };

const json = (method: string, body: unknown): RequestInit => ({ method, body: JSON.stringify(body) });

const query = (params: Record<string, string | undefined>) => {
  const q = new URLSearchParams(Object.entries(params).filter((p): p is [string, string] => !!p[1])).toString();
  return q ? `?${q}` : "";
};

export const api = {
  authState: () => request<AuthState>("/auth/state"),
  setHomeCurrency: (homeCurrency: string) => request<User>("/me", json("PATCH", { homeCurrency })),
  setTimeZone: (timeZone: string) => request<User>("/me", json("PATCH", { timeZone })),

  overview: (month: string) => request<Overview>(`/overview${query({ month })}`),
  entries: (f: EntryFilter, before?: string) => request<EntryPage>(`/entries${query({ ...f, before })}`),
  addEntry: (e: EntryInput) => request<Entry>("/entries", json("POST", e)),
  /** Replaces the entry of id, or puts a deleted one back. */
  putEntry: (id: string, e: EntryInput) => request<Entry>(`/entries/${id}`, json("PUT", e)),
  deleteEntry: (id: string) => request<void>(`/entries/${id}`, { method: "DELETE" }),
  /** The rate last used from one currency to another, null for none. */
  lastRate: (from: string, to: string) =>
    request<{ rate: string }>(`/rates/last${query({ from, to })}`).then(
      (r) => r.rate,
      (err) => {
        if (err instanceof ApiError && err.status === 404) return null;
        throw err;
      },
    ),

  budgets: () => request<Budget[]>("/budgets"),
  /** Sets the limit of categoryId ("" for all spending); 0 removes it. */
  setBudget: (b: Budget) => request<void>("/budgets", json("PUT", b)),

  recurring: () => request<Recurring[]>("/recurring"),
  createRecurring: (r: RecurringInput) => request<Recurring>("/recurring", json("POST", r)),
  /** Replaces the template of id; its next entry is on r.date. */
  putRecurring: (id: string, r: RecurringInput) => request<Recurring>(`/recurring/${id}`, json("PUT", r)),
  pauseRecurring: (id: string, paused: boolean) => request<Recurring>(`/recurring/${id}`, json("PATCH", { paused })),
  deleteRecurring: (id: string) => request<void>(`/recurring/${id}`, { method: "DELETE" }),
  /** Makes the signed-in person's entries due by today. */
  runRecurring: () => request<{ made: number }>("/recurring/run", { method: "POST" }),

  /** Each row's duplicate flag and guessed category, nothing stored. */
  checkImport: (rows: ImportRow[]) => request<Checked[]>("/imports/check", json("POST", { rows })),
  /** Stores the rows that aren't duplicates, all or none, and keeps mapping under headerKey. */
  importRows: (rows: ImportRow[], headerKey: string, mapping: unknown) =>
    request<{ imported: number; skipped: number }>("/imports", json("POST", { rows, headerKey, mapping })),
  /** The mapping kept for a header line, null for none. */
  importMapping: <T>(headerKey: string) =>
    request<T>(`/imports/mappings/${encodeURIComponent(headerKey)}`).catch((err: unknown) => {
      if (err instanceof ApiError && err.status === 404) return null;
      throw err;
    }),

  categories: () => request<Category[]>("/categories"),
  createCategory: (c: CategoryInput) => request<Category>("/categories", json("POST", c)),
  updateCategory: (id: string, c: CategoryEdit) => request<Category>(`/categories/${id}`, json("PATCH", c)),
  orderCategories: (kind: Kind, ids: string[]) => request<void>("/categories/order", json("PUT", { kind, ids })),

  methods: () => request<PaymentMethod[]>("/payment-methods"),
  createMethod: (name: string) => request<PaymentMethod>("/payment-methods", json("POST", { name })),
  updateMethod: (id: string, m: Partial<Pick<PaymentMethod, "name" | "archived">>) =>
    request<PaymentMethod>(`/payment-methods/${id}`, json("PATCH", m)),
};
