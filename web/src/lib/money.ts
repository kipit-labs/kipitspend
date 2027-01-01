// The browser's half of internal/money: the only place amounts are parsed, formatted, converted or split. An amount is
// an integer of minor units (cents) of an ISO 4217 currency, never a fraction of a unit in a float. Same rules and test
// vectors as the Go package (internal/money/testdata/vectors.json).

/** The largest amount kipitspend takes, in minor units (exact as a JS number). */
export const MAX_AMOUNT = 9_999_999_999_999;
const MAX_RATE = 1_000_000_000n;
const RATE_DECIMALS = 6;

/** The currencies kipitspend takes, as internal/money does (money.test.ts checks they match). */
export const CURRENCIES = [
  "AED", "ARS", "AUD", "BGN", "BHD", "BRL", "CAD", "CHF", "CLP", "CNY", "CZK", "DKK", "EGP", "EUR", "GBP", "GEL",
  "HKD", "ILS", "INR", "ISK", "JOD", "JPY", "KRW", "KWD", "MAD", "MXN", "MYR", "NOK", "NZD", "OMR", "PEN", "PHP",
  "PLN", "RON", "SAR", "SEK", "SGD", "THB", "TND", "TRY", "UAH", "USD", "VND", "XAF", "XOF", "XPF", "ZAR",
];

/** The digits of a currency's minor unit, from the browser's Intl (the Go table matches it: money.test.ts). */
export function digits(currency: string): number {
  return new Intl.NumberFormat("en", { style: "currency", currency }).resolvedOptions().maximumFractionDigits ?? 2;
}

/** s trimmed, as its whole and fraction digits: ASCII digits, one "." or "," mark, nothing else. */
function decimal(s: string): { whole: string; frac: string } | null {
  const m = /^(\d+)(?:[.,](\d+))?$/.exec(s.trim());
  return m ? { whole: m[1], frac: m[2] ?? "" } : null;
}

/** Reads "12.30", "12,3" or "12" as minor units with `places` decimals; null when it isn't an amount kipitspend takes. */
export function parseAmount(s: string, places: number): number | null {
  const d = decimal(s);
  if (!d || d.frac.length > places) return null;
  const n = BigInt(d.whole + d.frac.padEnd(places, "0"));
  return n > BigInt(MAX_AMOUNT) ? null : Number(n);
}

/** Writes minor units with `places` decimals as a plain decimal: "12.30", "1200". */
export function formatPlain(amount: number, places: number): string {
  if (places === 0) return String(amount);
  const s = String(amount).padStart(places + 1, "0");
  return `${s.slice(0, -places)}.${s.slice(-places)}`;
}

/** formatPlain with the language's decimal mark, for an amount field: "12,30" in French. parseAmount reads both. */
export function formatInput(amount: number, places: number, language: string): string {
  const mark = new Intl.NumberFormat(language).formatToParts(0.5).find((p) => p.type === "decimal")?.value ?? ".";
  return formatPlain(amount, places).replace(".", mark);
}

/** The amount in the language's currency format, "12,30 €": Intl gets the decimal as a string, never a float. */
export function formatMoney(amount: number, currency: string, language: string, options: Intl.NumberFormatOptions = {}): string {
  const plain = formatPlain(amount, digits(currency));
  // Intl formats a decimal string exactly (ES2023); typed as a number by the ES2022 lib.
  return new Intl.NumberFormat(language, { style: "currency", currency, ...options }).format(plain as unknown as number);
}

/** A rate as a fraction num/den, or null: above 0, at most 1 000 000 000, at most 6 decimals. */
export function parseRate(s: string): { num: bigint; den: bigint } | null {
  const d = decimal(s);
  if (!d || d.frac.length > RATE_DECIMALS) return null;
  const num = BigInt(d.whole + d.frac);
  const den = 10n ** BigInt(d.frac.length);
  if (num === 0n || num > MAX_RATE * den) return null;
  return { num, den };
}

/** amount (minor units, `from` decimals) at rate into minor units with `to` decimals, rounded half away from zero;
 * null for a bad rate. */
export function convert(amount: number, from: number, to: number, rate: string): number | null {
  const r = parseRate(rate);
  if (!r) return null;
  const num = BigInt(amount) * r.num * 10n ** BigInt(to);
  const den = r.den * 10n ** BigInt(from);
  // floor((floor(2v) + 1) / 2): v ≥ 0, halves up.
  return Number(((2n * num) / den + 1n) / 2n);
}

/** amount divided by weights: floors first, then the units left one each to the parts with a weight, in order. */
export function split(amount: number, weights: number[]): number[] {
  const total = BigInt(weights.reduce((a, w) => a + w, 0));
  const parts = weights.map((w) => Number((BigInt(amount) * BigInt(w)) / total));
  let left = amount - parts.reduce((a, p) => a + p, 0);
  for (let i = 0; left > 0; i = (i + 1) % parts.length) {
    if (weights[i] > 0) {
      parts[i]++;
      left--;
    }
  }
  return parts;
}

/** A slice of an amount up to `upTo` minor units (0: no limit, the last one) from the previous one's, at `bp` basis
 * points (10000 is 100 %). */
export interface Bracket {
  upTo: number;
  bp: number;
}

/** The part of amount its brackets give, as tax brackets do: each slice at its rate, the sum rounded half up. */
export function tiered(amount: number, brackets: Bracket[]): number {
  let sum = 0n;
  let from = 0;
  for (const b of brackets) {
    const to = b.upTo > 0 ? Math.min(amount, b.upTo) : amount;
    if (to > from) {
      sum += BigInt(to - from) * BigInt(b.bp);
      from = to;
    }
  }
  return Number((sum + 5000n) / 10000n);
}

/** An amount repeated every `every` days, weeks or months, as much a month: an average year's 365 days, 52 weeks. */
export function perMonth(amount: number, every: number, unit: "day" | "week" | "month"): number {
  const [num, den] = { day: [365n, 12n], week: [52n, 12n], month: [1n, 1n] }[unit];
  const n = BigInt(amount) * num;
  const d = den * BigInt(every);
  return Number((2n * n + d) / (2n * d));
}

/** Reads an amount as banks write it, signed: "-1 234,56 €" with decimal mark ",", "1,234.56" with ".". Thousands
 * separators, spaces and currency signs are ignored; null when no amount is left. */
export function parseLooseAmount(s: string, decimal: "." | ",", places: number): number | null {
  const t = s.trim();
  const negative = /^[-−]|[-−]$/.test(t) || /^\(.*\)$/.test(t);
  const kept = t.replace(decimal === "," ? /[^\d,]/g : /[^\d.]/g, "");
  if (!/\d/.test(kept) || kept.split(decimal).length > 2) return null;
  const n = parseAmount(kept, places);
  return n === null ? null : negative ? -n : n;
}

/** "," when some amount ends with a comma and one or two digits, else ".". */
export const detectDecimal = (cells: string[]): "." | "," => (cells.some((c) => /,\d{1,2}\D*$/.test(c.trim())) ? "," : ".");

/** The currency's short symbol in the language ("€", "$", "Kč"), or null when Intl has only its code or a long one. */
export function currencySymbol(currency: string, language: string): string | null {
  const s = new Intl.NumberFormat(language, { style: "currency", currency, currencyDisplay: "narrowSymbol" })
    .formatToParts(0)
    .find((p) => p.type === "currency")?.value;
  return s && s !== currency && s.length <= 2 ? s : null;
}

/** Whether amount (minor units, `places` decimals) is quantity × price, both in thousandths (a receipt's 0,450 kg, at
 * 0,655 each), however the shop rounded what is less than a minor unit. */
export function multiplies(quantity: number, price: number, places: number, amount: number): boolean {
  const off = BigInt(quantity) * BigInt(price) * 10n ** BigInt(places) - BigInt(amount) * 1_000_000n;
  return off > -1_000_000n && off < 1_000_000n;
}

/** Thousandths as a decimal in the language, with at least `places` decimals: "0,45", "2", "1,50". */
export function formatThousandths(n: number, places: number, language: string): string {
  const s = formatInput(n, 3, language);
  const keep = Math.min(places, 3);
  const cut = s.length - Math.min(/0*$/.exec(s)![0].length, 3 - keep);
  return s.slice(0, cut).replace(/\D$/, "");
}
