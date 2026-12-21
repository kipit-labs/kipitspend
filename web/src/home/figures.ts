import { type Bracket, split, tiered } from "@/lib/money";

// The home page's made-up money, in cents of a euro. The sums are worked out as the app does, never typed.

export const people = ["Nora", "Sam", "Elif"] as const;

/** The trip's expenses, in the order they land; payer is an index of people, and each is for all three. */
export const expenses = [
  { key: "flat", icon: "house", colour: "#4f6bff", payer: 0, amount: 31200 },
  { key: "dinner", icon: "utensils", colour: "#ff9f1c", payer: 1, amount: 7860 },
  { key: "train", icon: "bus", colour: "#38bdf8", payer: 2, amount: 2730 },
  { key: "groceries", icon: "shopping-cart", colour: "#3dd6b0", payer: 1, amount: 4110 },
] as const;

export const tripTotal = expenses.reduce((sum, e) => sum + e.amount, 0);

/** Everyone's balance (paid less their part) after each expense: the last one is where they stand. */
export const steps = expenses.map((_, n) => {
  const balances = people.map(() => 0);
  for (const e of expenses.slice(0, n + 1)) {
    balances[e.payer] += e.amount;
    split(e.amount, [1, 1, 1]).forEach((part, i) => (balances[i] -= part));
  }
  return balances;
});

const final = steps[steps.length - 1];
const ahead = final.findIndex((b) => b > 0);

/** What settles the trip, the largest first: one person alone is ahead here, so everyone behind pays them. */
export const payments = final
  .map((b, i) => ({ from: people[i], to: people[ahead], amount: -b }))
  .filter((p) => p.amount > 0)
  .sort((a, b) => b.amount - a.amount);

export const rent = { amount: 120000, weights: [3, 2] };
export const rentParts = split(rent.amount, rent.weights);

export const dentist = { amount: 6000, limit: 2500 };
const brackets: Bracket[] = [
  { upTo: dentist.limit, bp: 5000 },
  { upTo: 0, bp: 10000 },
];
export const dentistOwed = tiered(dentist.amount, brackets);

/** Nora's own month: what she spent by category, and her limits. */
export const month = {
  id: "2026-05",
  income: 265000,
  limit: 160000,
  categories: [
    { key: "housing", icon: "house", colour: "#4f6bff", spent: 72000, limit: 0 },
    { key: "groceries", icon: "shopping-cart", colour: "#3dd6b0", spent: 21435, limit: 25000 },
    { key: "food", icon: "utensils", colour: "#ff9f1c", spent: 9650, limit: 8000 },
    { key: "transport", icon: "bus", colour: "#38bdf8", spent: 6480, limit: 0 },
    { key: "bills", icon: "receipt", colour: "#f5c518", spent: 5890, limit: 0 },
    { key: "leisure", icon: "party-popper", colour: "#ff4fa3", spent: 4299, limit: 6000 },
  ],
} as const;
export const monthSpent = month.categories.reduce((sum, c) => sum + c.spent, 0);

/** Lines of her bank's file for that month; the first was in the last file too. */
export const lines = [
  { key: "bakery", date: "2026-05-11", amount: 480, category: "food", again: true },
  { key: "market", date: "2026-05-12", amount: 3820, category: "groceries", again: false },
  { key: "metro", date: "2026-05-13", amount: 1735, category: "transport", again: false },
  { key: "cinema", date: "2026-05-15", amount: 950, category: "leisure", again: false },
] as const;
