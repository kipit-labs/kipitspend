// Finds the articles of a receipt in its text, as extract.ts lays it out: a line a row, two spaces between what is apart.
// Out of the text rather than the photo, so a receipt read before has them too. No lookbehind here: it runs in the page,
// and Safari before 16.4 can't parse one.
import type { Article } from "@/lib/api";
import { multiplies, parseAmount } from "@/lib/money";

/** Whether what a says agrees: an amount alone has nothing to check, a price needs its quantity. */
export const addsUp = (a: Article, places: number) =>
  a.price === undefined || (a.quantity !== undefined && multiplies(a.quantity, a.price, places, Math.abs(a.amount)));

const plain = (s: string) =>
  s.normalize("NFD").replace(/[\u0300-\u036f]/g, "").toLowerCase().replace(/([a-z])0/g, "$1o").replace(/0([a-z]{2})/g, "o$1");

const DISCOUNT = /remise|reduc|\bpromo|avantage|discount|rabais|\bcoupon|\bbon d/;
const SUBTOTAL = /s(ou|o)s?[- ]?tot|su[bd][ -]?tot/;
// What comes once the articles are over.
const END = /\btot|a payer|\bnet\b|amount due|\bcb\b|\bcarte (banc|bleue|visa)|visa|mastercard|sans contact|especes|\bcash|rendu|monnaie|\bchange\b|t\.?v\.?a\b|\btax|\bh\.?t\b|\bgst|\bvat/;
const ENDED = 2;
const AFTER_SUBTOTAL = 1;

const NUMBER = /^(\d{1,3}(?:[ .,']\d{3})+|\d{1,6})(?:[.,](\d{1,3}))?$/;
const UNIT = /\s*(?:€|eur|kg|g|l|pcs?|u)?(?:\s*\/\s*(?:kg|l|pcs?|u))?$/i;

/** Thousandths of "0,450 kg", "2,99 €/kg" or "2": null for anything else. */
function thousandths(s: string, places: number): { n: number; whole: boolean } | null {
  const t = s.trim().replace(UNIT, "");
  const m = /^(\d{1,6})(?:[.,](\d{1,3}))?$/.exec(t);
  // Without decimals in the currency, a mark before three digits is a thousand's.
  if (m && (places > 0 || !(m[2]?.length === 3 && m[1] !== "0"))) return { n: parseAmount(t, 3)!, whole: !m[2] };
  const big = NUMBER.exec(t);
  const n = big && parseAmount(big[1].replace(/\D/g, "") + (big[2] ? `.${big[2]}` : ""), 3);
  return n === null ? null : { n, whole: !big![2] };
}

/** The amount a cell is, in minor units, below zero with a minus: with the currency's decimals, or it is a quantity. */
function amount(s: string, places: number): number | null {
  const t = s.trim().replace(/\s*(?:€|eur)$/i, "");
  const less = /^[-−–]|[-−–]$/.test(t);
  const m = NUMBER.exec(t.replace(/^[-−–]\s*|\s*[-−–]$/g, ""));
  const whole = m?.[1].replace(/\D/g, "");
  if (!m || (m[2]?.length ?? 0) !== places) return null;
  const n = parseAmount(whole + (places ? `.${m[2]}` : ""), places);
  return n && less ? -n : n;
}

/** "2 x 0,655", "0,450 kg x 2,99 €/kg": a quantity and its price. */
function times(s: string, places: number): { quantity: number; price: number } | null {
  const parts = s.split(/\s*[x×*]\s*/i);
  const [q, p] = parts.map((x) => thousandths(x, places));
  return parts.length === 2 && q && p ? { quantity: q.n, price: p.n } : null;
}

/** text is all that was read on a page, places the decimals of its currency. What isn't clear is left out of a row; one
 * that doesn't add up stays as it was read (addsUp tells). */
export function articlesOf(text: string, places: number): Article[] {
  const out: Article[] = [];
  let zone = 0;
  let name = ""; // of a line with no amount: the next one's may be its own
  for (const line of text.split("\n")) {
    const cells = line.split(/ {2,}/).filter((c) => c.trim());
    if (cells.length > 2 && /^[A-Z*\d]$/.test(cells.at(-1)!) && amount(cells.at(-2)!, places) !== null) cells.pop(); // a code of tax
    const paid = cells.length ? amount(cells.at(-1)!, places) : null;
    const alone = times(cells.slice(0, paid === null ? undefined : -1).join(" "), places);
    if (alone) {
      const last = out.at(-1);
      if (paid === null) {
        if (last && last.price === undefined && multiplies(alone.quantity, alone.price, places, last.amount)) Object.assign(last, alone);
      } else if (name && zone === 0) out.push({ name, ...alone, amount: paid });
      name = "";
      continue;
    }
    if (paid === null || cells.length < 2) {
      name = /[a-z]{2}/i.test(line) ? line.trim() : "";
      continue;
    }
    name = "";
    const said = plain(line);
    const less = DISCOUNT.test(said);
    if (!less && SUBTOTAL.test(said)) zone = Math.max(zone, AFTER_SUBTOTAL);
    else if (!less && END.test(said)) zone = ENDED;
    else if (zone === 0 || (zone === AFTER_SUBTOTAL && (less || paid < 0))) {
      const a = article(cells.slice(0, -1), paid, places);
      if (a) out.push(less && a.amount > 0 ? { ...a, amount: -a.amount } : a);
    }
  }
  return out;
}

/** The article of a line: cells are what is before its amount. */
function article(cells: string[], paid: number, places: number): Article | null {
  const words = cells.filter((c) => /[a-z]{2}/i.test(c) && !thousandths(c, places) && !times(c, places));
  let name = words.join(" ").trim();
  if (!name) return null;
  const rest = cells.filter((c) => !words.includes(c));
  const found = rest.map((c) => times(c, places)).find(Boolean);
  if (found) return { name, ...found, amount: paid };
  const numbers = rest.flatMap((c) => thousandths(c, places) ?? []).filter((x) => !x.whole || places === 0 || x.n < 1_000_000).slice(-2); // not its code
  const adds = (quantity: number, price: number) => multiplies(quantity, price, places, Math.abs(paid));
  // "2 MENU": a quantity when the price says so, or a × does; "7 UP" is a name.
  const front = /^(\d{1,2})\s*([x×*])?\s+(?=\D*[a-z]{2})/i.exec(name) ?? /^(\d{1,2})([x×*])\s*(?=[a-z]{2})/i.exec(name);
  const ahead = front && Number(front[1]) * 1000;
  let quantity: number | undefined;
  let price: number | undefined;
  if (numbers.length === 2) {
    [quantity, price] = [numbers[0]!.n, numbers[1]!.n];
    if (!adds(quantity, price) && numbers[1]!.whole && !numbers[0]!.whole) [quantity, price] = [price, quantity];
  } else if (numbers.length === 1) {
    const { n, whole } = numbers[0]!;
    if (whole && (places > 0 || n < 100_000)) quantity = n;
    else price = n;
  }
  if (ahead && quantity === undefined && (front[2] || (price !== undefined && adds(ahead, price)))) {
    quantity = ahead;
    name = name.slice(front[0].length).trim();
  }
  // Missed by the reader: the one whole number that gives the amount.
  if (price && quantity === undefined) {
    const n = Math.round((Math.abs(paid) * 1_000_000) / 10 ** places / price / 1000);
    if (n >= 1 && n * price * 10 ** places === Math.abs(paid) * 1000) quantity = n * 1000;
  }
  return { name, ...(quantity && { quantity }), ...(price && { price }), amount: paid };
}
