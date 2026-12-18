import { describe, expect, it } from "vitest";

import vectors from "../../../internal/money/testdata/vectors.json";
import { CURRENCIES, convert, digits, formatMoney, formatPlain, parseAmount, parseRate, split } from "./money";

// The Go package's cases: the browser and the server read and round money the same way.
describe("money, on the shared vectors", () => {
  it("knows each currency's digits as the server does", () => {
    for (const [code, places] of Object.entries(vectors.currencies)) expect([code, digits(code)]).toEqual([code, places]);
  });

  it("lists the server's currencies", () => {
    expect(CURRENCIES).toEqual(Object.keys(vectors.currencies).sort());
  });

  it("parses", () => {
    for (const c of vectors.parse) expect([c.in, parseAmount(c.in, c.digits)]).toEqual([c.in, "error" in c ? null : c.out]);
  });

  it("formats", () => {
    for (const c of vectors.format) expect(formatPlain(c.amount, c.digits)).toBe(c.out);
  });

  it("reads rates", () => {
    for (const c of vectors.rates) expect([c.in, parseRate(c.in) !== null]).toEqual([c.in, c.ok]);
  });

  it("converts", () => {
    for (const c of vectors.convert) expect([c, convert(c.amount, c.from, c.to, c.rate)]).toEqual([c, c.out]);
  });

  it("splits", () => {
    for (const c of vectors.split) expect(split(c.amount, c.weights)).toEqual(c.out);
  });
});

describe("formatMoney", () => {
  it("formats in the language, from a string", () => {
    expect(formatMoney(1230, "EUR", "en")).toBe("€12.30");
    expect(formatMoney(1230, "EUR", "fr")).toBe("12,30 €");
    expect(formatMoney(1200, "JPY", "en")).toBe("¥1,200");
    // Past 2^53 / 100 a float would lose the cents; the largest amount keeps them.
    expect(formatMoney(9_999_999_999_999, "USD", "en")).toBe("$99,999,999,999.99");
  });
});
