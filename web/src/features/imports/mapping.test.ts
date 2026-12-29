import { describe, expect, it } from "vitest";

import { guessMapping, headerKey, mappingProblem, readRows, type Mapping } from "./mapping";

describe("import mapping", () => {
  it("guesses a French bank's columns, decimal comma and day-first dates", () => {
    const header = ["Date opération", "Libellé", "Débit", "Crédit"];
    const rows = [
      ["02/11/2026", "CB BOULANGERIE", "3,50", ""],
      ["25/11/2026", "VIR SALAIRE", "", "1 800,00"],
    ];
    const m = guessMapping(header, rows, ";");
    expect(m).toEqual({ separator: ";", decimal: ",", dateFormat: "dmy", columns: ["date", "note", "out", "in"] });
    expect(readRows(rows, m, 2)).toEqual({
      rows: [
        { date: "2026-11-02", kind: "expense", amount: 350, note: "CB BOULANGERIE" },
        { date: "2026-11-25", kind: "income", amount: 180000, note: "VIR SALAIRE" },
      ],
    });
    expect(headerKey([" Date ", "Libellé"])).toBe("Date,Libellé");
  });

  it("reads its own export: kind, currency and rate columns, amounts unsigned", () => {
    const header = ["date", "kind", "amount", "currency", "home_amount", "rate", "category", "note"];
    const rows = [
      ["2026-11-03", "income", "12.50", "EUR", "12.50", "", "Salary", "Pay"],
      ["2026-11-04", "expense", "1.00", "EUR", "1.00", "", "Food", "'=SUM(1)"],
      ["2026-11-05", "expense", "500", "JPY", "2.72", "0.00543", "Food", "Tea"],
    ];
    const m = guessMapping(header, rows, ",");
    expect(m.columns).toEqual(["date", "kind", "amount", "currency", "ignore", "rate", "ignore", "note"]);
    expect(readRows(rows, m, 2)).toEqual({
      rows: [
        { date: "2026-11-03", kind: "income", amount: 1250, currency: "EUR", note: "Pay" },
        { date: "2026-11-04", kind: "expense", amount: 100, currency: "EUR", note: "=SUM(1)" },
        { date: "2026-11-05", kind: "expense", amount: 500, currency: "JPY", rate: "0.00543", note: "Tea" },
      ],
    });
    const row = (currency: string, rate: string) => ["2026-11-05", "expense", "5", currency, "", rate, "", ""];
    expect(readRows([row("euros", "")], m, 2)).toEqual({ row: 1, field: "currency" });
    expect(readRows([row("USD", ""), row("USD", "n/a")], m, 2)).toEqual({ row: 2, field: "rate" });
    expect(readRows([row("", "2")], m, 2)).toEqual({ rows: [{ date: "2026-11-05", kind: "expense", amount: 500, note: "" }] });
  });

  it("signs a single amount column, and names the first bad row", () => {
    const m: Mapping = { separator: ",", decimal: ".", dateFormat: "ymd", columns: ["date", "amount", "note", "note"] };
    expect(readRows([["2026-11-02", "-4.20", "a", "b"]], m, 2)).toEqual({
      rows: [{ date: "2026-11-02", kind: "expense", amount: 420, note: "a b" }],
    });
    expect(readRows([["2026-11-02", "4"], ["2026-11-31", "1"]], m, 2)).toEqual({ row: 2, field: "date" });
    expect(readRows([["2026-11-02", "four"]], m, 2)).toEqual({ row: 1, field: "amount" });
  });

  it("needs a date and an amount", () => {
    expect(mappingProblem(["note", "amount"])).toBe("noDate");
    expect(mappingProblem(["date", "note"])).toBe("noAmount");
    expect(mappingProblem(["date", "in"])).toBeNull();
  });
});
