import { expect, test } from "vitest";

import { extract, type Item } from "./extract";

const TODAY = "2026-12-29";
/** Rows of texts as read, "left | right", 40 px apart; ↓ and ↑ shift a text by most of a line, as on a tilted photo. */
const ticket = (...rows: string[]): Item[][] =>
  rows.map((row, i) =>
    row.split(" | ").map((s, col) => {
      const text = s.replace(/[↓↑]/, "");
      const y = i * 40 + (s.includes("↓") ? 24 : s.includes("↑") ? -24 : 0);
      return { text, box: { x: col * 400, y, width: text.length * 15, height: 30 } };
    }),
  );
const total = (places: number, ...rows: string[]) => extract(ticket(...rows), places, TODAY).total;
const date = (...rows: string[]) => extract(ticket(...rows), 2, TODAY).date;

test("the total, not what is before tax, off or paid with", () => {
  expect(total(2, "PAIN | 2,10", "SOUS-TOTAL | 20,00", "REMISE | -2,00", "TOTAL TTC | 18,00", "TVA 20,00% | 3,00", "TOTAL HT | 15,00")).toBe(1800);
  expect(total(2, "TOTAL: EUR 18,00", "ESPECES | 20,00€", "RENDU | 2,00€")).toBe(1800);
  expect(total(2, "Montant total HT | 71.45 €", "Montant total TTC | 78.60 €", "CB | 78.60 €")).toBe(7860);
  expect(total(2, "QTE DESIGNATION | P.U. | TOTAL", "1 MENU | 9,50 | 9,50", "NET A PAYER | 9,50")).toBe(950);
  expect(total(2, "Total:$1,234.56")).toBe(123456);
});

test("a tax table's total isn't the receipt's", () => {
  expect(total(2, "Total Inc GST | 75.00", "CASH | 100.00", "CHANGE | 25.00", "GST Summary | Amount", "Total | 70.75")).toBe(7500);
});

test("the header of the column of amounts isn't a total, as on a first page without one", () => {
  // Amounts shorter than their header, and under its right end.
  const right = (...rows: string[]) => ticket(...rows).map((row) => row.map((i) => (/^\d+[.,]\d\d$/.test(i.text) ? { ...i, box: { ...i.box, x: i.box.x + 60 } } : i)));
  expect(extract(right("DESIGNATION | QTE | P.U. | TOTAL", "LAIT | 2 | 0,655 | 1,31", "PAIN | 1 | 3,10 | 3,10", "SOUS-TOTAL | 4,41"), 2, TODAY).total).toBeNull();
  expect(extract(right("Item | Qty | Total", "Bread | 1 | 3.10"), 2, TODAY).total).toBeNull();
});

test("amounts shifted by a tilted photo stay with their label", () => {
  expect(total(2, "SOUS-TOTAL | 55,00↑", "TOTAL | 61,50↑", "ESPECES | 70,00↑", "RENDU | 8,50↑")).toBe(6150);
});

test("a word level with a label isn't part of it when it is of something else", () => {
  // A shop's opening hours, level with the header of the column of prices.
  expect(total(2, "Lu - Je | 08.00 - 20.00", "Ve | 08.00 - 21.00", "Sa | 08.00 - 20.00 | Montant", "PAIN | 1 | 2,10")).toBeNull();
});

test("a currency without decimals", () => {
  expect(total(0, "TOTAL | Rp.35.000", "CASH | 50.000")).toBe(35000);
  expect(total(0, "TOTAL | 1,200")).toBe(1200);
});

test("nothing clear is nothing", () => {
  expect(total(2, "PAIN | 2,10", "LAIT | 1,05")).toBeNull();
  expect(total(2, "MENU | 9,50", "OFFERT | -9,50", "TOTAL TTC | 0,00€")).toBeNull();
  expect(extract([], 2, TODAY)).toEqual({ total: null, date: null, text: "" });
});

test("all that was read, as it is laid out", () => {
  expect(extract(ticket("CAFÉ", "TOTAL | 3,00"), 2, TODAY).text).toBe("CAFÉ\nTOTAL  3,00");
  // Tilted by a line from one side to the other: each price is level with the next article.
  const tilted = ["PAIN | 2,10", "LAIT | 1,05", "OEUFS | 3,20", "TOTAL | 6,35"];
  const slid = ticket(...tilted).map((row) => row.map((i) => ({ ...i, box: { ...i.box, y: i.box.y - i.box.x * 0.09 } })));
  expect(extract(slid, 2, TODAY).text).toBe("PAIN  2,10\nLAIT  1,05\nOEUFS  3,20\nTOTAL  6,35");
});

test("rows of a curved page, tilted at the top and level at the bottom", () => {
  const names = ["PAIN", "LAIT", "OEUFS", "RIZ", "POMMES", "SEL", "SUCRE", "BEURRE", "THON", "CAFE"];
  const flat = ticket(...names.map((n, i) => `${n} | 1 | ${i + 1},50`));
  const curved = flat.map((row, n) => row.map((i) => ({ ...i, box: { ...i.box, y: i.box.y - (i.box.x * 0.06 * (9 - n)) / 9 } })));
  expect(extract(curved, 2, TODAY).text.split("\n")).toEqual(names.map((n, i) => `${n}  1  ${i + 1},50`));
});

test("dates as receipts write them", () => {
  expect(date("Le 07/06/2025 à 19:32")).toBe("2025-06-07");
  expect(date("12.03.26 20:31")).toBe("2026-03-12");
  expect(date("2026-03-12 20:31")).toBe("2026-03-12");
  expect(date("25/12/202520:13:39")).toBe("2025-12-25");
  expect(date("vendredi 31 jui1let 2026 16:55")).toBe("2026-07-31");
  expect(date("Dec 13, 2025")).toBe("2025-12-13");
  expect(date("12/25/2025")).toBe("2025-12-25"); // month first, as no month is the 25th
});

test("not a date it wasn't bought on", () => {
  expect(date("Forfait du 01/06/2025 au 30/06/2025", "Edité le 10/06/2025 à 08:37")).toBe("2025-06-10");
  expect(date("Fin de validité : 09/09/2024")).toBeNull();
  expect(date("DATE 04/06/2034")).toBeNull();
  expect(date("31/02/2025")).toBeNull();
  expect(date("September 13, 7:05 PM")).toBeNull();
});
