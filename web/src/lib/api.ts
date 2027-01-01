import type { Account, AuthState as AccountsState } from "@kipit-labs/accounts";
import type { AppTheme } from "@kipit-labs/kipitidy/app-theme";
import { hashKey, onlineManager, type QueryKey } from "@tanstack/react-query";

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
  if (typeof init.body === "string") headers.set("Content-Type", "application/json"); // a photo has its own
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
export type User = Account & { homeCurrency: string; /** IANA, "" until the app tells it. */ timeZone: string; /** The version of their picture at kipitid. */ picture?: string; /** Their id at kipitid, to draw their avatar from. */ avatarId?: string };

/** The accounts module's state; oidc is the provider's issuer, when there is one, account its account page when it is
 * kipitid, theme the look kipitid's admin has kipitspend take, unset for its own. */
export type AuthState = AccountsState<User> & { oidc?: string; account?: string; theme?: AppTheme };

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

/** Sends entries whose note has `note` in it to a category, which says of which kind. Not to mix with Rule, which shares
 * an expense. */
export type CategoryRule = { id: string; note: string; categoryId: string };

/** An entry to move from a category to another. */
export type CategoryMove = { entryId: string; from: string; to: string };

/** A past entry the rules would move. */
export type PastEntry = CategoryMove & Pick<EntryInput, "kind" | "date" | "amount" | "currency" | "note">;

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

/** A photo of an entry's receipt; its size is as it shows. */
export type Receipt = { id: string; /** What it was sent with. */ key?: string; type: string; width: number; height: number };

/** What was read on a photo, "" for nothing, and its articles as a person corrected them: null while they are what text says. */
export type ReceiptText = { text: string; articles: Article[] | null };
/** A line of a receipt: what was bought, or a discount, its amount (minor units) then below zero. quantity and price are in
 * thousandths, as 0,450 kg at 0,655 each need; absent when not printed, or not read. */
export type Article = { name: string; quantity?: number; price?: number; amount: number };

/** Where the photo r of the entry's receipt is. */
export const receiptURL = (space: string, entry: string, r: Receipt) => `/api/spaces/${space}/entries/${entry}/receipts/${r.id}`;

export type Entry = EntryInput & {
  id: string;
  /** In order. */
  receipts?: Receipt[];
  homeAmount: number;
  /** The template that made it. */
  recurringId?: string;
  createdAt: string;
  updatedAt: string;
};

/** How a person pays: a card, cash, an account. Archived, it leaves the choices but stays on its entries. */
export type PaymentMethod = { id: string; name: string; icon: string; position: number; archived: boolean };

export type Unit = "day" | "week" | "month";

/** A template: an entry, its date the first (or next) one, made every `every` units. In a shared space, an expense in
 * its currency with who pays ("" the pot), the members it is for (all when empty) and its rule, as its ledger's. */
export type RecurringInput = EntryInput & { every: number; unit: Unit; memberId?: string; for?: string[]; ruleId?: string };

export type Recurring = Omit<RecurringInput, "date"> & { id: string; nextDate: string; paused: boolean };

export type Totals = { income: number; expense: number };

export type EntryFilter = { month?: string; category?: string; kind?: Kind; q?: string; /** The id of the template that made them. */ recurring?: string };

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

/** A year against the year before, which counts up to comparedTo: the same day while the year runs. */
export type Year = {
  year: string;
  currency: string;
  comparedTo: string;
  total: Totals;
  before: Totals;
  months: (Totals & { month: string; before: Totals })[];
  /** The categories used in either year, the largest first. */
  byCategory: { categoryId: string; kind: Kind; amount: number; before: number }[];
};

/** A row of a file to import; currency for another than the home one, rate when the file has it. */
export type ImportRow = { date: string; kind: Kind; amount: number; currency?: string; rate?: string; note: string; categoryId?: string };
/** rate is the one of a row in another currency, none when none is known. */
export type Checked = { duplicate: boolean; categoryId: string; rate?: string };

/** A rate suggested for a date: the published one, of the day date, or without it the last one the person used. */
export type Rate = { rate: string; date?: string };

/** The answer, or null for a 404. */
const orNull = <T>(answer: Promise<T>): Promise<T | null> =>
  answer.catch((err: unknown) => {
    if (err instanceof ApiError && err.status === 404) return null;
    throw err;
  });

/** Someone of this instance who can be made a member of a group. */
export type Person = { id: string; name: string; picture?: string; avatarId?: string };

/** Where a person's picture is, kipitid's served by the API; undefined without one, for the generated avatar. */
export const pictureOf = (p: { id: string; picture?: string }) =>
  p.picture ? `/api/social/people/${encodeURIComponent(p.id)}/picture?v=${encodeURIComponent(p.picture)}` : undefined;

export type GroupKind = "couple" | "flat" | "trip" | "other";

/** What a person member may do: an owner runs the space, an editor writes its entries, a viewer reads. */
export type Role = "owner" | "editor" | "viewer";

export const ROLES: Role[] = ["owner", "editor", "viewer"];

/** A person of this instance (userId) with their role, or a guest; their part is weight among the members'. */
export type Member = { id: string; userId?: string; name: string; picture?: string; avatarId?: string; role?: Role; weight: number };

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
  /** A space of every kipit app, kipitid's: its name, dates and members change there. */
  linked: boolean;
};

export type MemberInput = { userId?: string; name?: string; role?: Role; weight?: number };

/** A new group: the person making it joins with weight; members are the others. */
export type GroupInput = Pick<Group, "name" | "kind" | "currency" | "starts" | "ends" | "budget"> & {
  weight: number;
  members: MemberInput[];
};

export type GroupEdit = Partial<Pick<Group, "name" | "kind" | "currency" | "starts" | "ends" | "budget" | "monthly">> & { closed?: boolean };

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
  /** In order. */
  receipts?: Receipt[];
  /** A spent entry's members' parts. */
  shares?: Share[];
  /** The template that made it. */
  recurringId?: string;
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
export type SharedGroup = { group: Group; categories: Category[]; rules: Rule[]; entries: GroupEntry[]; summary: Summary; expiresAt: string };

const json = (method: string, body: unknown): RequestInit => ({ method, body: JSON.stringify(body) });

/** A space: what money belongs to. A personal one is the person's alone, its name "" (the app names it); a shared one
 * is a group. role is the person's in it. */
export type Space = { id: string; kind: "personal" | GroupKind; name: string; currency: string; role: Role; /** Made in another kipit app, not used here yet. */ waiting?: boolean };

/** The space the money requests are about: setSpace sets it before any is made. */
let space = "";
export const setSpace = (id: string) => {
  space = id;
};
/** path (/entries…) in the current space. */
const sp = (path: string) => `/spaces/${space}${path}`;

/** The queries of sp's requests: one cache each per space, invalidated together by their key. */
const perSpace = new Set(["overview", "entries", "recurring", "categories", "import-check"]);
export const queryKeyHash = (key: QueryKey) => hashKey(perSpace.has(String(key[0])) ? [space, ...key] : key);
/** placeholderData of such a query: its last answer stays while another month's or filter's loads, so the page doesn't
 * shrink and scroll up. Never another space's; nor offline, where the wrong month's would stay. */
export const keepInSpace = <T>(last: T | undefined, from?: { queryHash: string }) =>
  onlineManager.isOnline() && from?.queryHash.startsWith(`[${JSON.stringify(space)},`) ? last : undefined;

const query = (params: Record<string, string | undefined>) => {
  const q = new URLSearchParams(Object.entries(params).filter((p): p is [string, string] => !!p[1])).toString();
  return q ? `?${q}` : "";
};

export const api = {
  /** A connection may hold a request for minutes: tried again before. */
  authState: () => request<AuthState>("/auth/state", { signal: AbortSignal.timeout(10_000) }),
  setHomeCurrency: (homeCurrency: string) => request<User>("/me", json("PATCH", { homeCurrency })),
  setTimeZone: (timeZone: string) => request<User>("/me", json("PATCH", { timeZone })),
  spaces: () => request<Space[]>("/spaces"),
  /** The CSV of every entry of the current space, for a download link. */
  exportUrl: () => `/api${sp("/export.csv")}`,

  overview: (month: string) => request<Overview>(sp(`/overview${query({ month })}`)),
  year: (year: number) => request<Year>(sp(`/year?year=${year}`)),
  entries: (f: EntryFilter, before?: string) => request<EntryPage>(sp(`/entries${query({ ...f, before })}`)),
  /** Adds an entry to a personal space (entries) or a shared one (ledger): once for its key, and only as the account by.
   * No answer in time is one lost: a bad connection may hold a request for minutes. */
  add: (space: string, to: "entries" | "ledger", e: (EntryInput | GroupEntryInput) & { key: string; by: string }) =>
    request<{ id: string }>(`/spaces/${space}/${to}`, { ...json("POST", e), signal: AbortSignal.timeout(10_000) }),
  /** Gives an entry of either kind of space a photo, after those it has: once for its key (a ULID), however often it is sent. */
  addReceipt: (space: string, entry: string, key: string, photo: Blob) =>
    request<Receipt>(`/spaces/${space}/entries/${entry}/receipts?key=${key}`, { method: "POST", body: photo, signal: AbortSignal.timeout(60_000) }),
  receiptText: (space: string, entry: string, id: string) => request<ReceiptText>(`/spaces/${space}/entries/${entry}/receipts/${id}/text`),
  /** Keeps what was read on the photo of id, to search in; at most 20000 characters (domain.MaxReceiptText). */
  putReceiptText: (space: string, entry: string, id: string, text: string) =>
    request<void>(`/spaces/${space}/entries/${entry}/receipts/${id}/text`, json("PUT", { text: [...text].slice(0, 20_000).join("") })),
  /** Keeps the articles of the photo of id as corrected, once its text is kept. */
  putArticles: (space: string, entry: string, id: string, articles: Article[]) => request<void>(`/spaces/${space}/entries/${entry}/receipts/${id}/articles`, json("PUT", { articles })),
  deleteReceipt: (space: string, entry: string, id: string) => request<void>(`/spaces/${space}/entries/${entry}/receipts/${id}`, { method: "DELETE" }),
  /** Replaces the entry of id, or puts a deleted one back. */
  putEntry: (id: string, e: EntryInput) => request<Entry>(sp(`/entries/${id}`), json("PUT", e)),
  deleteEntry: (id: string) => request<void>(sp(`/entries/${id}`), { method: "DELETE" }),
  /** The rate to suggest on date, null for none. */
  rate: (from: string, to: string, date: string) => orNull(request<Rate>(`/rates${query({ from, to, date })}`)),
  /** The rate last used from one currency to another, null for none. */
  lastRate: (from: string, to: string) => orNull(request<{ rate: string }>(`/rates/last${query({ from, to })}`)).then((r) => r && r.rate),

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
  importMapping: <T>(headerKey: string) => orNull(request<T>(`/imports/mappings/${encodeURIComponent(headerKey)}`)),

  categories: () => request<Category[]>(sp("/categories")),
  createCategory: (c: CategoryInput) => request<Category>(sp("/categories"), json("POST", c)),
  updateCategory: (id: string, c: CategoryEdit) => request<Category>(sp(`/categories/${id}`), json("PATCH", c)),
  orderCategories: (kind: Kind, ids: string[]) => request<void>(sp("/categories/order"), json("PUT", { kind, ids })),

  /** A space's category rules, in the order they are tried. */
  categoryRules: (id: string) => request<CategoryRule[]>(`/spaces/${id}/category-rules`),
  addCategoryRule: (id: string, r: Omit<CategoryRule, "id">) => request<CategoryRule>(`/spaces/${id}/category-rules`, json("POST", r)),
  orderCategoryRules: (id: string, ids: string[]) => request<void>(`/spaces/${id}/category-rules/order`, json("PUT", { ids })),
  deleteCategoryRule: (id: string, rule: string) => request<void>(`/spaces/${id}/category-rules/${rule}`, { method: "DELETE" }),
  /** The entries the rules would move, nothing changed: those in Other first. */
  pastByRules: (id: string) => request<PastEntry[]>(`/spaces/${id}/category-rules/past`),
  /** Moves those of moves the rules still say. */
  moveByRules: (id: string, moves: CategoryMove[]) => request<{ moved: number }>(`/spaces/${id}/category-rules/past`, json("POST", { moves })),

  people: () => request<Person[]>("/people"),
  group: (id: string) => request<Group>(`/spaces/${id}`),
  createGroup: (g: GroupInput) => request<Group>("/spaces", json("POST", g)),
  updateGroup: (id: string, g: GroupEdit) => request<Group>(`/spaces/${id}`, json("PATCH", g)),
  /** Lists a space made in another app in the switcher: it is used here too. */
  startGroup: (id: string) => request<void>(`/spaces/${id}/start`, { method: "POST" }),
  /** Makes a space of the app's own one of every kipit app. */
  connectGroup: (id: string) => request<Group>(`/spaces/${id}/connect`, { method: "POST" }),
  deleteGroup: (id: string) => request<void>(`/spaces/${id}`, { method: "DELETE" }),
  leaveGroup: (id: string) => request<void>(`/spaces/${id}/leave`, { method: "POST" }),
  /** A shared space's spending categories. */
  groupCategories: (id: string) =>
    request<Category[]>(`/spaces/${id}/categories`).then((cs) => cs.filter((c) => c.kind === "expense")),
  addMember: (id: string, m: MemberInput) => request<Member>(`/spaces/${id}/members`, json("POST", m)),
  updateMember: (id: string, member: string, m: MemberInput) => request<Member>(`/spaces/${id}/members/${member}`, json("PATCH", m)),
  removeMember: (id: string, member: string) => request<void>(`/spaces/${id}/members/${member}`, { method: "DELETE" }),
  groupEntries: (id: string, month: string) => request<{ entries: GroupEntry[]; summary: Summary }>(`/spaces/${id}/ledger?month=${month}`),
  settle: (id: string, month: string) => request<{ entries: GroupEntry[]; summary: Summary }>(`/spaces/${id}/settle`, json("POST", { month })),
  putGroupEntry: (id: string, entry: string, e: GroupEntryInput) => request<GroupEntry>(`/spaces/${id}/ledger/${entry}`, json("PUT", e)),
  deleteGroupEntry: (id: string, entry: string) => request<void>(`/spaces/${id}/ledger/${entry}`, { method: "DELETE" }),
  rules: (id: string) => request<Rule[]>(`/spaces/${id}/rules`),
  addRule: (id: string, r: RuleInput) => request<Rule>(`/spaces/${id}/rules`, json("POST", r)),
  putRule: (id: string, rule: string, r: RuleInput) => request<Rule>(`/spaces/${id}/rules/${rule}`, json("PUT", r)),
  deleteRule: (id: string, rule: string) => request<void>(`/spaces/${id}/rules/${rule}`, { method: "DELETE" }),
  links: (id: string) => request<ShareLink[]>(`/spaces/${id}/links`),
  createLink: (id: string, days: number) => request<ShareLink & { token: string }>(`/spaces/${id}/links`, json("POST", { days })),
  deleteLink: (id: string, link: string) => request<void>(`/spaces/${id}/links/${link}`, { method: "DELETE" }),
  shared: (token: string, month: string) => request<SharedGroup>(`/shared/${encodeURIComponent(token)}?month=${month}`),

  methods: () => request<PaymentMethod[]>("/payment-methods"),
  createMethod: (m: Pick<PaymentMethod, "name" | "icon">) => request<PaymentMethod>("/payment-methods", json("POST", m)),
  updateMethod: (id: string, m: Partial<Pick<PaymentMethod, "name" | "icon" | "archived">>) =>
    request<PaymentMethod>(`/payment-methods/${id}`, json("PATCH", m)),
};
