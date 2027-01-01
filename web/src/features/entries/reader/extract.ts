// Finds a receipt's total and date in the texts read on it. What isn't clear is null: an empty field is seen, a wrong one
// may not be. Loaded by the worker alone: Safari before 16.4 can't parse these expressions.
import { parseAmount } from "@/lib/money";

/** A text and where it is on the photo. */
export type Item = { text: string; box: { x: number; y: number; width: number; height: number } };
/** total is in minor units; text is all that was read, a line a row. */
export type Found = { total: number | null; date: string | null; text: string };

/** Without accents nor capitals, and with the digits read inside words made letters again. */
const plain = (s: string) =>
  s.normalize("NFD").replace(/[\u0300-\u036f]/g, "").toLowerCase().replace(/(?<=[a-z])0|0(?=[a-z]{2})/g, "o").replace(/(?<=[a-z])1(?=[a-z])/g, "l");

/** The amounts of a text, in minor units. With decimals they must show: "12" alone is a quantity. */
function amounts(text: string, places: number): number[] {
  const s = text.replace(/(\d)\s*([.,])\s+(?=\d{2}(?!\d))/g, "$1$2");
  const re = places
    ? new RegExp(`(?<!\\d[.,/:-]?)(\\d{1,3}(?:[ .,']\\d{3})+|\\d{1,6})[.,€](\\d{${places}})(?![\\d/:%]|[.,]\\d|\\s?%)`, "g")
    : /(?<!\d[.,/:-]?)(\d{1,3}(?:[ .,']\d{3})+|\d{3,9})()(?:[.,]00)?(?![\d/:%]|[.,]\d)/g;
  return [...s.matchAll(re)].flatMap(([, whole = "", frac]) => {
    const n = parseAmount(whole.replace(/\D/g, "") + (places ? `.${frac}` : ""), places);
    return n === null ? [] : [n];
  });
}

const CASH = /\bcash|especes|tunai|\brecu\b|\bpaid\b/;
const CHANGE = /rendu|ch[ae]?nge|kembal|monnaie/;
// Never the total, whatever else the line says.
const NOT = /s(ou|o)s?[- ]?t[o0]t|su[bd][ -]?t[o0]t|\bh\.?t\b|t\.?v\.?a\b|excl|\(ex\)|tax(?!.*inc)|gst(?!.*inc)|(?<!inc.*)gst$|remise|reduction|disc|arrondi|rounding|q(te|ty|uantit)|designation|\bp\.? ?u\b|cly|articles?\b|items?\b|points?|fidelite|economi|saving|avantage|cagnotte|pourboire|\btip\b/;
const LABELS: [RegExp, number][] = [
  [/a payer|total *t\.?t\.?c|montant *(ttc|du|reel)|grand *total|total.*(due|payable|inc|rounded|after)|round(ed|d)? *total|amount *due|net+ *(total|amount)/, 5],
  [/\bt[o0]t/, 4],
  [/\bcb\b|carte|visa|mastercard|sans contact|\bmontant|\bamount/, 2],
];
// The header of the column of amounts says "TOTAL" too, after those of the other columns.
const HEADER = /designation|libelle|article|\bitem|description|\bq(te|ty|uantit)|\bp\.? ?u\b|\bprix|\bprice/;
// A table of taxes has its own totals, without the tax.
const TAXES = /summ?ary|sus?mary|\btaux\b|tax code|t\.?v\.?a.*h\.?t|h\.?t.*t\.?v\.?a/;

const mid = (i: Item) => i.box.y + i.box.height / 2;

function total(rows: Item[][], places: number): number | null {
  const items = rows.flat().filter((i) => i.box.height < i.box.width * 3);
  const priced = items.map((i) => ({ i, ns: amounts(i.text, places) })).filter((p) => p.ns.length);
  const labels = items.map((i) => {
    // What is written on the same line up to the first amount belongs to the label: "TOTAL" "TTC".
    const next = items.filter((o) => o.box.x > i.box.x && Math.abs(mid(o) - mid(i)) < i.box.height * 0.4 && !/\d/.test(o.text));
    const before = items.filter((o) => o.box.x < i.box.x && Math.abs(mid(o) - mid(i)) < i.box.height * 0.6 && !/\d/.test(o.text));
    return { i, header: before.some((o) => HEADER.test(plain(o.text))), said: plain([i, ...next].map((o) => o.text).join(" ")) };
  }).filter((l) => /[a-z]{2}/.test(l.said));
  /** The amounts beside a label, and how far from level with it: a tilted photo shifts them by up to a line and a half. */
  const beside = (l: Item) => priced
    .filter((p) => p.i === l || p.i.box.x > l.box.x + l.box.width * 0.5)
    .map((p) => ({ n: p.ns.at(-1)!, off: p.i === l ? 0 : Math.abs(mid(p.i) - mid(l)) / l.box.height }))
    .filter((p) => p.off < 1.6).sort((a, b) => a.off - b.off);

  const said = (re: RegExp) => labels.filter((l) => re.test(l.said));
  const change = said(CHANGE).flatMap((l) => beside(l.i).map((p) => p.n));
  const cash = said(CASH).filter((l) => !CHANGE.test(l.said));
  // Given less what came back is what was paid.
  const paid = new Set(cash.flatMap((l) => beside(l.i)).flatMap((c) => change.filter((x) => x < c.n).map((x) => c.n - x)));
  const count = (n: number) => priced.filter((p) => p.ns.includes(n)).length;
  const taxes = Math.min(...said(TAXES).map((l) => mid(l.i)));

  const found = labels.flatMap((l) => {
    const label = LABELS.find(([re, weight]) => re.test(weight > 2 ? l.said : plain(l.i.text))); // a weak one by its own words alone
    if (!label || l.header || NOT.test(l.said) || CASH.test(l.said) || CHANGE.test(l.said)) return [];
    // Zero, everything offered, only when it is plainly the total.
    return beside(l.i).filter((p) => p.n > 0 || (label[1] === 5 && p.off < 0.6)).map((p) => ({
      n: p.n,
      score: label[1] - p.off * 1.5 + Math.min(count(p.n) - 1, 2) * 0.75 + (paid.has(p.n) ? 2 : 0) - (mid(l.i) > taxes ? 3 : 0),
    }));
  });
  for (const n of paid) if (count(n)) found.push({ n, score: 3 });
  found.sort((a, b) => b.score - a.score || b.n - a.n);
  const best = found[0];
  return best && best.score >= 1.5 ? best.n || null : null; // an entry of zero can't be: nothing, rather than another
}

const MONTHS = ["jan", "fe[bv]", "mar", "a[pv]r", "ma[iy]", "jui?n", "jui?l", "a(?:ug|ou)", "sep", "o[ck]t", "nov", "de[cs]"];

function dates(text: string, today: string): string[] {
  const s = plain(text).replace(/(\d)\s*([/.-])\s*(?=\d)/g, "$1$2");
  const out: string[] = [];
  const add = (y: string, m: number, d: number) => {
    if (m > 12 && d <= 12) [m, d] = [d, m];
    const iso = `${y.length === 2 ? `20${y}` : y}-${String(m).padStart(2, "0")}-${String(d).padStart(2, "0")}`;
    const t = new Date(`${iso}T00:00:00Z`);
    if (!Number.isNaN(+t) && t.toISOString().slice(0, 10) === iso && iso <= today && iso >= "2000") out.push(iso);
  };
  // The time is often glued to the year.
  const year = "(20\\d{2}|\\d{2}(?!\\d)|\\d{2}(?=\\d{2}:))";
  for (const m of s.matchAll(/(?<!\d)(20\d{2})([/.-])(\d{1,2})\2(\d{1,2})/g)) add(m[1], +m[3], +m[4]);
  for (const m of s.matchAll(new RegExp(`(?<![\\d/.-]|\\d (?=\\d[/.-]))(\\d{1,2})([/.-])(\\d{1,2})\\2${year}`, "g"))) add(m[4], +m[3], +m[1]);
  MONTHS.forEach((name, i) => {
    for (const m of s.matchAll(new RegExp(`(?<!\\d)(\\d{1,2})[ ./-]*${name}[a-z]*[ ./,'-]*${year}`, "g"))) add(m[2], i + 1, +m[1]);
    for (const m of s.matchAll(new RegExp(`${name}[a-z]*[ .]*(\\d{1,2})[ ,]+${year}`, "g"))) add(m[2], i + 1, +m[1]);
  });
  return out;
}

function date(rows: Item[][], today: string): string | null {
  const found = rows.flatMap((row) => {
    const text = row.map((i) => i.text).join(" ");
    const said = plain(text);
    const all = new Set(dates(text, today));
    // What was bought runs from a day to another, or until one: not when it was bought.
    if (all.size !== 1 || /valid|jusqu|expir|\bdu \d/.test(said)) return [];
    const score = (/\bdate|\ble\b/.test(said) ? 2 : 0) + (/\d{1,2}[:h]\d{2}/.test(text) ? 1 : 0);
    return [...all].map((d) => ({ d, score }));
  });
  return found.sort((a, b) => b.score - a.score)[0]?.d ?? null;
}

/** What was read as it is laid out, a line a row. Rows are put together again: a tilted photo slides the prices a line up or
 * down from what they are the price of, and a curved page more at one end than at the other. */
function layout(all: Item[]): string {
  const line = all.map((i) => i.box.height).sort((a, b) => a - b)[all.length >> 1];
  // A column of figures or letters read as one text belongs to no row.
  const tall = (i: Item) => i.box.height > Math.max(line * 2.5, i.box.width * 1.5);
  const items = all.filter((i) => !tall(i));
  const across = (i: Item) => i.box.x + i.box.width / 2;
  const top = Math.min(...items.map(mid));
  const half = (Math.max(...items.map(mid)) - top) / 2 || 1;
  const centre = items.reduce((sum, i) => sum + across(i), 0) / items.length;
  /** How far down a text is once the page is flat: tilts are those of its top, middle and bottom. */
  const level = (i: Item, tilts: number[]) => {
    const at = (mid(i) - top) / half;
    const k = at < 1 ? 0 : 1;
    return mid(i) - (tilts[k] + (tilts[k + 1] - tilts[k]) * (at - k)) * (across(i) - centre);
  };
  // The tilts that put the most texts level with others; of equal ones, the slightest. Roughly from top to bottom first.
  let best = { tilts: [0, 0, 0], score: 0 };
  const attempt = (tilts: number[]) => {
    const ys = items.map((i) => level(i, tilts)).sort((a, b) => a - b);
    let score = 0;
    ys.forEach((y, i) => {
      for (let j = i + 1; j < ys.length && ys[j] - y < line * 0.4; j++) score += 1 - (ys[j] - y) / (line * 0.4);
    });
    if (score > best.score + 0.01) best = { tilts, score };
  };
  const steps = Array.from({ length: 61 }, (_, n) => (n % 2 ? -1 : 1) * Math.ceil(n / 2) * 0.005);
  const rough = steps.filter((_, n) => n % 4 === 0 || n % 4 === 3); // every other one, either way
  for (const s of rough) for (const e of rough) attempt([s, (s + e) / 2, e]);
  for (let round = 0; round < 3; round++) for (const k of [0, 1, 2]) for (const s of steps) attempt(best.tilts.map((t, n) => (n === k ? s : t)));

  const rows: Item[][] = [];
  let last = -Infinity;
  for (const i of [...items].sort((a, b) => level(a, best.tilts) - level(b, best.tilts))) {
    const y = level(i, best.tilts);
    // Two texts one above the other are two rows, however close.
    const under = rows.at(-1)?.some((o) => Math.min(o.box.x + o.box.width, i.box.x + i.box.width) - Math.max(o.box.x, i.box.x) > Math.min(o.box.width, i.box.width) / 2);
    if (under || y - last > line * 0.5) rows.push([]);
    rows.at(-1)!.push(i);
    last = y;
  }
  const texts = rows.map((row) => row.sort((a, b) => a.box.x - b.box.x).map((i) => i.text).join("  "));
  return [...texts, ...all.filter(tall).map((i) => i.text)].join("\n");
}

/** rows are the texts read, by line; places the decimals of the currency; today the last day it can be of. */
export const extract = (rows: Item[][], places: number, today: string): Found => ({
  total: total(rows, places),
  date: date(rows, today),
  text: layout(rows.flat()),
});
