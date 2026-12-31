// The demo's made-up money, entered through the app's own requests: the server checks it as it does anyone's. Nora, Sam
// and Elif are the home page's.
import i18n from "@/i18n";
import { api, request, setSpace, type Group, type GroupEntryInput, type ImportRow } from "@/lib/api";
import { addMonths, thisMonth, today } from "@/lib/dates";
import { ulid } from "@/lib/ulid";

const post = <T>(path: string, body: unknown) => request<T>(path, { method: "POST", body: JSON.stringify(body) });

export async function seed() {
  const fr = i18n.language === "fr";
  const say = (en: string, french: string) => (fr ? french : en);
  const now = today();
  const month = thisMonth();
  /** A day of a month n months from this one. */
  const on = (n: number, day: number) => `${addMonths(month, n)}-${String(day).padStart(2, "0")}`;

  // Made up on each visit, for an account that goes with the tab: no one could use it.
  const password = crypto.randomUUID();
  await post("/auth/setup", { setupToken: "demo", email: "nora@example.com", name: "Nora", password });
  await request("/me", { method: "PATCH", body: JSON.stringify({ language: i18n.language }) });
  await api.setHomeCurrency("EUR");
  await api.setTimeZone(Intl.DateTimeFormat().resolvedOptions().timeZone);
  const me = (await api.authState()).user!;
  const personal = (await api.spaces())[0];
  setSpace(personal.id);

  const cats = await api.categories();
  /** The seeded categories, by their icon: their names are in the person's language. */
  const cat = (icon: string, kind = "expense") => cats.find((c) => c.icon === icon && c.kind === kind)!.id;

  const rows: ImportRow[] = [];
  const add = (date: string, amount: number, icon: string, note: string, kind: ImportRow["kind"] = "expense") => {
    if (date <= now) rows.push({ date, kind, amount, note, categoryId: cat(icon, kind) });
  };
  // Last January on, so that a year has one before it to compare with.
  const first = -12 - (Number(month.slice(5)) - 1);
  for (let n = first; n <= 0; n++) {
    /** The month's own share of a sum: up to a fifth more or less, the same on every visit. */
    const vary = (amount: number, i: number) => Math.round((amount * (80 + ((n - first) * 17 + i * 23) % 41)) / 100);
    add(on(n, 1), n > -8 ? 265000 : 258000, "briefcase", say("Salary", "Salaire"), "income");
    add(on(n, 2), 72000, "house", say("Rent", "Loyer"));
    add(on(n, 5), vary(4890, 1), "receipt", say("Electricity", "Électricité"));
    add(on(n, 6), 1999, "receipt", say("Phone", "Téléphone"));
    [3, 9, 14, 20, 26].forEach((day, i) => add(on(n, day), vary(4950, i), "shopping-cart", say("Market", "Marché")));
    [1, 7, 12, 18, 24].forEach((day, i) => add(on(n, day), vary(2300, i + 3), "utensils", [say("Lunch", "Déjeuner"), say("Pizza with Sam", "Pizza avec Sam"), say("Bakery", "Boulangerie")][i % 3]));
    add(on(n, 4), 6480, "bus", say("Metro pass", "Abonnement métro"));
    [8, 21].forEach((day, i) => add(on(n, day), vary(1850, i + 5), "party-popper", i ? say("Concert", "Concert") : say("Cinema", "Cinéma")));
    if (n % 2 === 0) add(on(n, 15), vary(5900, 2), "shopping-bag", say("Shoes", "Chaussures"));
    if (n % 3 === 0) add(on(n, 11), 3000, "heart-pulse", say("Doctor", "Médecin"));
    if (n % 5 === 0) add(on(n, 17), vary(21000, 4), "plane", say("Train tickets", "Billets de train"));
    if (n % 6 === 0) add(on(n, 13), 4200, "undo-2", say("Refund", "Remboursement"), "income");
  }
  await api.importRows(rows, "", null);

  for (const [icon, monthLimit] of [["", 180000], ["shopping-cart", 25000], ["utensils", 9000], ["party-popper", 6000]] as const)
    await api.setBudget({ categoryId: icon && cat(icon), monthLimit });
  await api.createMethod({ name: say("Bank card", "Carte bancaire"), icon: "credit-card" });
  await api.createMethod({ name: say("Cash", "Espèces"), icon: "banknote" });

  const template = { kind: "expense", currency: "EUR", every: 1, unit: "month" } as const;
  await api.createRecurring({ ...template, date: on(1, 2), amount: 72000, categoryId: cat("house"), note: say("Rent", "Loyer") });
  await api.createRecurring({ ...template, date: on(1, 4), amount: 6480, categoryId: cat("bus"), note: say("Metro pass", "Abonnement métro") });
  await api.createRecurring({ ...template, date: on(1, 6), amount: 1999, categoryId: cat("receipt"), note: say("Phone", "Téléphone") });
  await api.createRecurring({ ...template, date: on(1, 1), amount: 265000, kind: "income", categoryId: cat("briefcase", "income"), note: say("Salary", "Salaire") });

  /** Fills a shared space: payer and the rest are places among its members, 0 is Nora. */
  const fill = async (g: Group, list: { date: string; payer: number; amount: number; icon: string; note: string; ruleId?: string }[]) => {
    const own = await api.groupCategories(g.id);
    for (const e of list) {
      if (e.date > now) continue;
      const entry: GroupEntryInput = { kind: "spent", date: e.date, amount: e.amount, note: e.note, ruleId: e.ruleId, memberId: g.members[e.payer].id, categoryId: own.find((c) => c.icon === e.icon)!.id };
      await api.add(g.id, "ledger", { ...entry, key: ulid(), by: me.id });
    }
  };

  const trip = await api.createGroup({ name: i18n.t("home.trip.name"), kind: "trip", currency: "EUR", starts: on(-1, 10), ends: on(-1, 13), budget: 60000, weight: 1, members: [{ name: "Sam" }, { name: "Elif" }] });
  await fill(trip, [
    { date: on(-1, 10), payer: 0, amount: 31200, icon: "house", note: i18n.t("home.trip.flat") },
    { date: on(-1, 11), payer: 1, amount: 7860, icon: "utensils", note: i18n.t("home.trip.dinner") },
    { date: on(-1, 12), payer: 2, amount: 2730, icon: "bus", note: i18n.t("home.trip.train") },
    { date: on(-1, 13), payer: 1, amount: 4110, icon: "shopping-cart", note: say("Groceries", "Courses") },
  ]);

  const flat = await api.createGroup({ name: say("The flat", "L’appart"), kind: "flat", currency: "EUR", budget: 0, weight: 3, members: [{ name: "Sam", weight: 2 }] });
  const rule = await api.addRule(flat.id, { name: say("Half up to €25, then all", "Moitié jusqu’à 25 €, puis tout"), default: false, brackets: [{ upTo: 2500, bp: 5000 }, { upTo: 0, bp: 10000 }] });
  await fill(flat, [-2, -1, 0].flatMap((n) => [
    { date: on(n, 1), payer: 0, amount: 120000, icon: "house", note: say("Rent", "Loyer") },
    { date: on(n, 5), payer: 1, amount: 3499, icon: "receipt", note: "Internet" },
    { date: on(n, 8), payer: 1, amount: 8640 + n * 310, icon: "shopping-cart", note: say("Groceries", "Courses") },
    { date: on(n, 12), payer: 0, amount: 6000, icon: "heart-pulse", note: say("Dentist for Sam", "Dentiste de Sam"), ruleId: rule.id },
  ]));
  // The months gone are settled, as a flat does.
  for (const n of [-2, -1]) await api.settle(flat.id, addMonths(month, n));
}
