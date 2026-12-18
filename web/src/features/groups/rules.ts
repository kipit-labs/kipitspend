import type { Member } from "@/lib/api";
import { formatPlain, parseAmount, split, tiered, type Bracket } from "@/lib/money";

/** A bracket as typed: its limit in the group's currency ("" for the last, open one) and its percentage. */
export type BracketRow = { upTo: string; percent: string };

/** The brackets the rows say, as the server takes them, or null: limits going up, only the last open, 0 to 100 % with
 * two decimals at most. */
export function readBrackets(rows: BracketRow[], places: number): Bracket[] | null {
  const out: Bracket[] = [];
  let prev = 0;
  for (const [i, r] of rows.entries()) {
    const last = i === rows.length - 1;
    const bp = parseAmount(r.percent, 2); // hundredths of a percent: basis points
    const upTo = last ? 0 : parseAmount(r.upTo, places);
    if (bp === null || bp > 10000 || upTo === null || (!last && upTo <= prev) || (last && r.upTo.trim())) return null;
    out.push({ upTo, bp });
    prev = upTo;
  }
  return out.length ? out : null;
}

/** Each member's part of amount by a rule, as the server shares it: the members of ids but payer owe the brackets'
 * part, split by their weights; the payer's part is the rest. null when it is for nobody but the payer. */
export function ruleShares(members: Member[], amount: number, ids: string[], payer: string, brackets: Bracket[]): Map<string, number> | null {
  const others = members.filter((m) => m.id !== payer && ids.includes(m.id));
  if (!others.length) return null;
  const owed = tiered(amount, brackets);
  const theirs = split(owed, others.map((m) => m.weight));
  const parts = new Map(others.map((m, i) => [m.id, theirs[i]]));
  return new Map(members.filter((m) => m.id === payer || parts.has(m.id)).map((m) => [m.id, parts.get(m.id) ?? amount - owed]));
}

/** A percentage of basis points in the language: "50", "33,33". */
export function percent(bp: number, language: string) {
  // Intl formats a decimal string exactly (ES2023); typed as a number by the ES2022 lib.
  return new Intl.NumberFormat(language, { maximumFractionDigits: 2 }).format(formatPlain(bp, 2) as unknown as number);
}
