import type { Account, AuthState as AccountsState } from "@kipit-labs/accounts";

import type { Bracket } from "./money";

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
  /** The group's entry that wrote it, and its group: read-only, it changes in the group. */
  groupEntryId?: string;
  groupId?: string;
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

/** Someone of this instance who can be made a member of a group. */
export type Person = { id: string; name: string };

export type GroupKind = "couple" | "flat" | "trip" | "other";

/** A person of this instance (userId), or a guest; their part is weight among the members'. */
export type Member = { id: string; userId?: string; name: string; weight: number };

/** A common pot its members put money into and spend from, in currency. */
export type Group = {
  id: string;
  name: string;
  kind: GroupKind;
  currency: string;
  starts?: string;
  ends?: string;
  /** 0 for none. */
  budget: number;
  /** Read month by month. */
  monthly: boolean;
  closedAt?: string;
  createdAt: string;
  members: Member[];
};

/** A group in the list: what came in, was spent and is left, and where the person stands (above 0: ahead). */
export type GroupCard = Group & { in: number; spent: number; left: number; balance: number };

export type MemberInput = { userId?: string; name?: string; weight?: number };

/** A new group: the person making it joins with weight; members are the others. */
export type GroupInput = Pick<Group, "name" | "kind" | "currency" | "starts" | "ends" | "budget"> & {
  weight: number;
  members: MemberInput[];
};

export type GroupEdit = Partial<Pick<Group, "name" | "kind" | "starts" | "ends" | "budget" | "monthly">> & { closed?: boolean };

/** One of a group's own spending categories. */
export type GroupCategory = Pick<Category, "id" | "name" | "icon" | "colour" | "position">;

export type GroupEntryKind = "put_in" | "spent" | "transfer";

/** A group's entry as typed: memberId is who put in, paid, or paid a transfer ("" for the pot); for, the members a
 * spent entry is for (all when empty). */
export type GroupEntryInput = {
  kind: GroupEntryKind;
  date: string;
  amount: number;
  categoryId?: string;
  note: string;
  memberId?: string;
  toMemberId?: string;
  for?: string[];
  /** Shares a spent entry by the group's rule instead of the weights; it needs a member who paid. */
  ruleId?: string;
};

export type Share = { memberId: string; amount: number };

export type GroupEntry = Omit<GroupEntryInput, "for"> & {
  id: string;
  /** A spent entry's members' parts. */
  shares?: Share[];
  createdBy?: string;
  createdAt: string;
  updatedAt: string;
};

/** Where a member stands: put in against their part of what was spent; balance above 0 is ahead. */
/** In a month's summary, putIn and part are the month's, carried the balance as it starts. */
export type Balance = { memberId: string; putIn: number; part: number; balance: number; carried?: number };

/** Money to move; from or to "" is the pot. */
export type Payment = { from: string; to: string; amount: number };

export type Summary = { in: number; spent: number; left: number; balances: Balance[]; evenUp: Payment[]; close: Payment[] };

/** What the members an expense is for owe, instead of their weights: brackets of its amount, as tax brackets. */
export type Rule = { id: string; name: string; brackets: Bracket[]; default: boolean };

export type RuleInput = Omit<Rule, "id">;

/** A live link that lets people without an account read a group; its token shows only when it is made. */
export type ShareLink = { id: string; createdBy?: string; createdAt: string; expiresAt: string };

/** What a share link shows: the group (members without account ids) and its money. */
export type SharedGroup = { group: Group; categories: GroupCategory[]; rules: Rule[]; entries: GroupEntry[]; summary: Summary; expiresAt: string };

/** The person's own settings for a group: the category ("" for their Shared one) and rate of the entries it writes. */
export type Mine = { categoryId: string; rate: string };

const json = (method: string, body: unknown): RequestInit => ({ method, body: JSON.stringify(body) });

/** A space: what money belongs to. A personal one is the person's alone, its name "" (the app names it). */
export type Space = { id: string; kind: "personal"; name: string; currency: string; role: "owner" };

/** The space the money requests are about: setSpace sets it before any is made. */
let space = "";
export const setSpace = (id: string) => {
  space = id;
};
/** path (/entries…) in the current space. */
const sp = (path: string) => `/spaces/${space}${path}`;

const query = (params: Record<string, string | undefined>) => {
  const q = new URLSearchParams(Object.entries(params).filter((p): p is [string, string] => !!p[1])).toString();
  return q ? `?${q}` : "";
};

export const api = {
  authState: () => request<AuthState>("/auth/state"),
  setHomeCurrency: (homeCurrency: string) => request<User>("/me", json("PATCH", { homeCurrency })),
  setTimeZone: (timeZone: string) => request<User>("/me", json("PATCH", { timeZone })),
  spaces: () => request<Space[]>("/spaces"),
  /** The CSV of every entry of the current space, for a download link. */
  exportUrl: () => `/api${sp("/export.csv")}`,

  overview: (month: string) => request<Overview>(sp(`/overview${query({ month })}`)),
  entries: (f: EntryFilter, before?: string) => request<EntryPage>(sp(`/entries${query({ ...f, before })}`)),
  addEntry: (e: EntryInput) => request<Entry>(sp("/entries"), json("POST", e)),
  /** Replaces the entry of id, or puts a deleted one back. */
  putEntry: (id: string, e: EntryInput) => request<Entry>(sp(`/entries/${id}`), json("PUT", e)),
  deleteEntry: (id: string) => request<void>(sp(`/entries/${id}`), { method: "DELETE" }),
  /** The rate last used from one currency to another, null for none. */
  lastRate: (from: string, to: string) =>
    request<{ rate: string }>(`/rates/last${query({ from, to })}`).then(
      (r) => r.rate,
      (err) => {
        if (err instanceof ApiError && err.status === 404) return null;
        throw err;
      },
    ),

  budgets: () => request<Budget[]>(sp("/budgets")),
  /** Sets the limit of categoryId ("" for all spending); 0 removes it. */
  setBudget: (b: Budget) => request<void>(sp("/budgets"), json("PUT", b)),

  recurring: () => request<Recurring[]>(sp("/recurring")),
  createRecurring: (r: RecurringInput) => request<Recurring>(sp("/recurring"), json("POST", r)),
  /** Replaces the template of id; its next entry is on r.date. */
  putRecurring: (id: string, r: RecurringInput) => request<Recurring>(sp(`/recurring/${id}`), json("PUT", r)),
  pauseRecurring: (id: string, paused: boolean) => request<Recurring>(sp(`/recurring/${id}`), json("PATCH", { paused })),
  deleteRecurring: (id: string) => request<void>(sp(`/recurring/${id}`), { method: "DELETE" }),
  /** Makes the signed-in person's entries due by today. */
  runRecurring: () => request<{ made: number }>(sp("/recurring/run"), { method: "POST" }),

  /** Each row's duplicate flag and guessed category, nothing stored. */
  checkImport: (rows: ImportRow[]) => request<Checked[]>(sp("/imports/check"), json("POST", { rows })),
  /** Stores the rows that aren't duplicates, all or none, and keeps mapping under headerKey. */
  importRows: (rows: ImportRow[], headerKey: string, mapping: unknown) =>
    request<{ imported: number; skipped: number }>(sp("/imports"), json("POST", { rows, headerKey, mapping })),
  /** The mapping kept for a header line, null for none. */
  importMapping: <T>(headerKey: string) =>
    request<T>(`/imports/mappings/${encodeURIComponent(headerKey)}`).catch((err: unknown) => {
      if (err instanceof ApiError && err.status === 404) return null;
      throw err;
    }),

  categories: () => request<Category[]>(sp("/categories")),
  createCategory: (c: CategoryInput) => request<Category>(sp("/categories"), json("POST", c)),
  updateCategory: (id: string, c: CategoryEdit) => request<Category>(sp(`/categories/${id}`), json("PATCH", c)),
  orderCategories: (kind: Kind, ids: string[]) => request<void>(sp("/categories/order"), json("PUT", { kind, ids })),

  people: () => request<Person[]>("/people"),
  groups: () => request<GroupCard[]>("/groups"),
  group: (id: string) => request<Group>(`/groups/${id}`),
  createGroup: (g: GroupInput) => request<Group>("/groups", json("POST", g)),
  updateGroup: (id: string, g: GroupEdit) => request<Group>(`/groups/${id}`, json("PATCH", g)),
  deleteGroup: (id: string) => request<void>(`/groups/${id}`, { method: "DELETE" }),
  leaveGroup: (id: string) => request<void>(`/groups/${id}/leave`, { method: "POST" }),
  groupCategories: (id: string) => request<GroupCategory[]>(`/groups/${id}/categories`),
  addMember: (id: string, m: MemberInput) => request<Member>(`/groups/${id}/members`, json("POST", m)),
  updateMember: (id: string, member: string, m: MemberInput) => request<Member>(`/groups/${id}/members/${member}`, json("PATCH", m)),
  removeMember: (id: string, member: string) => request<void>(`/groups/${id}/members/${member}`, { method: "DELETE" }),
  groupEntries: (id: string, month: string) => request<{ entries: GroupEntry[]; summary: Summary }>(`/groups/${id}/entries?month=${month}`),
  settle: (id: string, month: string) => request<{ entries: GroupEntry[]; summary: Summary }>(`/groups/${id}/settle`, json("POST", { month })),
  addGroupEntry: (id: string, e: GroupEntryInput) => request<GroupEntry>(`/groups/${id}/entries`, json("POST", e)),
  putGroupEntry: (id: string, entry: string, e: GroupEntryInput) => request<GroupEntry>(`/groups/${id}/entries/${entry}`, json("PUT", e)),
  deleteGroupEntry: (id: string, entry: string) => request<void>(`/groups/${id}/entries/${entry}`, { method: "DELETE" }),
  rules: (id: string) => request<Rule[]>(`/groups/${id}/rules`),
  addRule: (id: string, r: RuleInput) => request<Rule>(`/groups/${id}/rules`, json("POST", r)),
  putRule: (id: string, rule: string, r: RuleInput) => request<Rule>(`/groups/${id}/rules/${rule}`, json("PUT", r)),
  deleteRule: (id: string, rule: string) => request<void>(`/groups/${id}/rules/${rule}`, { method: "DELETE" }),
  links: (id: string) => request<ShareLink[]>(`/groups/${id}/links`),
  createLink: (id: string, days: number) => request<ShareLink & { token: string }>(`/groups/${id}/links`, json("POST", { days })),
  deleteLink: (id: string, link: string) => request<void>(`/groups/${id}/links/${link}`, { method: "DELETE" }),
  shared: (token: string, month: string) => request<SharedGroup>(`/shared/${encodeURIComponent(token)}?month=${month}`),
  mine: (id: string) => request<Mine>(`/groups/${id}/mine`),
  setMine: (id: string, m: Mine) => request<Mine>(`/groups/${id}/mine`, json("PUT", m)),

  methods: () => request<PaymentMethod[]>("/payment-methods"),
  createMethod: (name: string) => request<PaymentMethod>("/payment-methods", json("POST", { name })),
  updateMethod: (id: string, m: Partial<Pick<PaymentMethod, "name" | "archived">>) =>
    request<PaymentMethod>(`/payment-methods/${id}`, json("PATCH", m)),
};
