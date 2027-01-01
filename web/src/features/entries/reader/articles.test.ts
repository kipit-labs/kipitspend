import { expect, test } from "vitest";

import type { Article } from "@/lib/api";

import { articlesOf, addsUp } from "./articles";

const read = (...rows: string[]) => articlesOf(rows.join("\n"), 2);
/** name, quantity, price, amount: as printed, "" for none. */
const row = (a: Article) => [a.name, a.quantity ?? "", a.price ?? "", a.amount];

test("the columns of a receipt, without its head, totals and payments", () => {
  expect(read(
    "EPICERIE DU MARCHE", "12 rue de la Republique", "DATE 01-09-2026 18h42", "DESIGNATION  QTE  P.U.  TOTAL",
    "TOMATES GRAPPE  0,450  2,99  1,35", "LAIT ENTIER  2  0,655  1,31", "PAIN COMPLET  3,10",
    "S0US-TOTAL  5,76", "REMISE FIDELITE  -2,00", "TOTAL TTC  3,76", "CARTE BANCAIRE  3,76", "TVA 5,5%  HT 3,56  0,20",
  ).map(row)).toEqual([
    ["TOMATES GRAPPE", 450, 2990, 135],
    ["LAIT ENTIER", 2000, 655, 131],
    ["PAIN COMPLET", "", "", 310],
    ["REMISE FIDELITE", "", "", -200],
  ]);
});

test("quantity and price on a line of their own, under the article or over it", () => {
  expect(read("TOMATES  1,35 €", "0,450 kg x 2,99 €/kg", "LAIT", "2 x 0,655  1,31", "TOTAL  2,66").map(row)).toEqual([
    ["TOMATES", 450, 2990, 135],
    ["LAIT", 2000, 655, 131],
  ]);
});

test("a quantity in front, when it is one", () => {
  expect(read("2 MENU MIDI  9,50  19,00", "2x CAFE  3,00", "7 UP  2,50").map(row)).toEqual([
    ["MENU MIDI", 2000, 9500, 1900],
    ["CAFE", 2000, "", 300],
    ["7 UP", "", "", 250],
  ]);
});

test("a quantity missed is worked out when it can only be one", () => {
  expect(read("VIN ROUGE  7,50  15,00", "VIN BLANC  7,50  16,00").map(row)).toEqual([
    ["VIN ROUGE", 2000, 7500, 1500],
    ["VIN BLANC", "", 7500, 1600],
  ]);
});

test("a code of tax after the amount, a thousand, a minus behind", () => {
  expect(read("PAIN  1,05  A", "TELE  1 299,00 €", "BON DE REDUCTION  5,00-", "AVANTAGE CARTE  0,40").map(row)).toEqual([
    ["PAIN", "", "", 105],
    ["TELE", "", "", 129900],
    ["BON DE REDUCTION", "", "", -500],
    ["AVANTAGE CARTE", "", "", -40],
  ]);
});

test("only a total is no articles", () => {
  expect(read("TAXI PARISIEN", "TOTAL  23,40", "CB  23,40")).toEqual([]);
  expect(read("")).toEqual([]);
});

test("a currency without decimals", () => {
  expect(articlesOf("Nasi goreng  2  25.000  50.000\nTOTAL  50.000", 0).map(row)).toEqual([["Nasi goreng", 2000, 25_000_000, 50_000]]);
});

test("what doesn't add up is told, whatever the rounding", () => {
  const a = (quantity: number | undefined, price: number | undefined, amount: number) => addsUp({ name: "x", quantity, price, amount }, 2);
  expect([a(450, 2990, 135), a(450, 2990, 134), a(2000, 655, 131), a(undefined, undefined, 5), a(2000, undefined, 5), a(1000, 500, -50)]).toEqual([true, true, true, true, true, true]);
  expect([a(2000, 655, 132), a(3000, 1100, 220), a(undefined, 7500, 1600)]).toEqual([false, false, false]);
});
