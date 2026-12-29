import type { ImportRow, Kind } from "@/lib/api";
import { DATE_FORMATS, dateFormatsOf, parseDate, type DateFormat } from "@/lib/dates";
import { parseCsv, type Separator } from "@/lib/csv";
import { CURRENCIES, detectDecimal, digits, parseLooseAmount, parseRate } from "@/lib/money";

/** What a column holds. `kind` is a column of "expense" / "income", as kipitspend's own export has. */
export type Role = "date" | "note" | "amount" | "out" | "in" | "kind" | "currency" | "rate" | "ignore";
export const ROLES: Role[] = ["date", "note", "amount", "out", "in", "kind", "currency", "rate", "ignore"];

/** How to read a file, kept per header line. */
export type Mapping = { separator: Separator; decimal: "." | ","; dateFormat: DateFormat; columns: Role[] };

/** A file read: its text, its header line and its data rows as the mapping's separator cuts them. */
export type CsvFile = { text: string; header: string[]; data: string[][] };

export const cut = (text: string, separator: Separator): CsvFile => {
  const [header = [], ...data] = parseCsv(text, separator);
  return { text, header, data };
};

/** The header line's key: the mapping of a file with the same columns is used again. */
export const headerKey = (header: string[]) => header.map((h) => h.trim()).join(",");

const plain = (s: string) => s.normalize("NFD").replace(/\p{M}/gu, "").toLowerCase();

const guesses: [Role, RegExp][] = [
  ["date", /date|datum|fecha|jour/],
  ["kind", /^(kind|type|sens)$/],
  ["currency", /^(currency|devise|wahrung|moneda|valuta)$/],
  ["rate", /^(rate|exchange rate|taux|taux de change)$/],
  ["out", /debit|withdraw|sortie|depense|\bout\b/],
  ["in", /credit|deposit|entree|recette|\bin\b/],
  ["amount", /montant|amount|betrag|importe|valeur|value|sum/],
  ["note", /libelle|label|description|note|memo|detail|payee|wording|beneficiaire|name/],
];

/** A first mapping from the header's names: one column per role, the first that fits; the rest ignored. */
export function guessMapping(header: string[], rows: string[][], separator: Separator): Mapping {
  const columns: Role[] = header.map(() => "ignore");
  for (const [role, re] of guesses) {
    const i = header.findIndex((h, i) => columns[i] === "ignore" && re.test(plain(h)));
    if (i >= 0) columns[i] = role;
  }
  return fitMapping({ separator, decimal: ".", dateFormat: "ymd", columns }, rows);
}

/** The cells of the column with role. */
const cellsOf = (rows: string[][], columns: Role[], role: Role) => {
  const i = columns.indexOf(role);
  return i < 0 ? [] : rows.map((r) => r[i] ?? "");
};

/** The decimal mark and the date format the data reads in, for m's columns. */
export function fitMapping(m: Mapping, rows: string[][]): Mapping {
  const amounts = (["amount", "out", "in"] as Role[]).flatMap((r) => cellsOf(rows, m.columns, r));
  const formats = dateFormatsOf(cellsOf(rows, m.columns, "date"));
  return { ...m, decimal: detectDecimal(amounts), dateFormat: formats[0] ?? DATE_FORMATS[0] };
}

/** What stops a mapping: no date column, or no amount (neither one signed column nor an out or an in one). */
export function mappingProblem(columns: Role[]): "noDate" | "noAmount" | null {
  if (!columns.includes("date")) return "noDate";
  if (!columns.some((r) => r === "amount" || r === "out" || r === "in")) return "noAmount";
  return null;
}

/** The rows as entries, or the first row (from 1) that can't be read and why. places are the home currency's decimals: a
 * row's own currency has its own. */
export function readRows(
  rows: string[][],
  m: Mapping,
  places: number,
): { rows: ImportRow[] } | { row: number; field: "date" | "amount" | "currency" | "rate" } {
  const at = (r: string[], role: Role) => {
    const i = m.columns.indexOf(role);
    return i < 0 ? "" : (r[i] ?? "").trim();
  };
  const out: ImportRow[] = [];
  for (const [n, r] of rows.entries()) {
    const date = parseDate(at(r, "date"), m.dateFormat);
    if (!date) return { row: n + 1, field: "date" };
    const currency = at(r, "currency").toUpperCase() || undefined;
    if (currency && !CURRENCIES.includes(currency)) return { row: n + 1, field: "currency" };
    const rate = (currency && at(r, "rate")) || undefined;
    if (rate && !parseRate(rate)) return { row: n + 1, field: "rate" };
    const decimals = currency ? digits(currency) : places;
    let amount: number | null = null;
    let kind: Kind = "expense";
    const signed = at(r, "amount");
    if (signed) {
      amount = parseLooseAmount(signed, m.decimal, decimals);
      if (amount !== null && amount > 0) kind = "income";
      const written = plain(at(r, "kind"));
      if (written) kind = /^(income|revenu|credit)/.test(written) ? "income" : "expense";
    } else if (at(r, "out")) {
      amount = parseLooseAmount(at(r, "out"), m.decimal, decimals);
    } else if (at(r, "in")) {
      amount = parseLooseAmount(at(r, "in"), m.decimal, decimals);
      kind = "income";
    }
    if (amount === null) return { row: n + 1, field: "amount" };
    const note = m.columns.flatMap((role, i) => (role === "note" ? [(r[i] ?? "").trim()] : [])).join(" ");
    // kipitspend's export quotes a note a spreadsheet would run as a formula ('=…): read it back as written.
    out.push({ date, kind, amount: Math.abs(amount), ...(currency && { currency }), ...(rate && { rate }), note: note.trim().replace(/^'(?=[=+\-@])/, "") });
  }
  return { rows: out };
}
