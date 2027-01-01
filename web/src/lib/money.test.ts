import { describe, expect, it, test } from "vitest";

import vectors from "../../../internal/money/testdata/vectors.json";
import { CURRENCIES, convert, detectDecimal, formatInput, parseLooseAmount, perMonth, digits, formatMoney, formatPlain, parseAmount, parseRate, split, tiered, currencySymbol, multiplies, formatThousandths } from "./money";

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

  it("takes a tiered part", () => {
    for (const c of vectors.tiered) expect(tiered(c.amount, c.brackets)).toBe(c.out);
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

describe("perMonth", () => {
  it("averages a period over a month, rounded half up", () => {
    expect(perMonth(95000, 1, "month")).toBe(95000);
    expect(perMonth(95000, 3, "month")).toBe(31667);
    expect(perMonth(1000, 1, "week")).toBe(4333);
    expect(perMonth(100, 2, "day")).toBe(1521);
  });
});

describe("bank amounts", () => {
  it("reads signs, marks, thousands and currency signs", () => {
    expect(parseLooseAmount("-1 234,56 €", ",", 2)).toBe(-123456);
    expect(parseLooseAmount("1.234,5", ",", 2)).toBe(123450);
    expect(parseLooseAmount("$1,234.56", ".", 2)).toBe(123456);
    expect(parseLooseAmount("12.00-", ".", 2)).toBe(-1200);
    expect(parseLooseAmount("(7.5)", ".", 2)).toBe(-750);
    expect(parseLooseAmount("−3", ".", 0)).toBe(-3);
    expect(parseLooseAmount("1 000", ",", 2)).toBe(100000);
    expect(parseLooseAmount("", ".", 2)).toBeNull();
    expect(parseLooseAmount("1.2.3", ".", 2)).toBeNull();
    expect(parseLooseAmount("1.234", ".", 2)).toBeNull();
  });

  it("finds the decimal mark", () => {
    expect(detectDecimal(["-12,30", "4"])).toBe(",");
    expect(detectDecimal(["1,234.56", "12.5 €"])).toBe(".");
    expect(detectDecimal(["3,5 €"])).toBe(",");
    expect(detectDecimal(["1,234"])).toBe(".");
  });
});

describe("amount fields", () => {
  it("write the language's decimal mark, and read back", () => {
    expect(formatInput(2490, 2, "fr")).toBe("24,90");
    expect(formatInput(2490, 2, "en")).toBe("24.90");
    expect(formatInput(500, 0, "fr")).toBe("500");
    expect(parseAmount(formatInput(123456, 2, "fr"), 2)).toBe(123456);
  });
});

test("currencySymbol: the short symbol, or null for a code or a long one", () => {
  expect(currencySymbol("EUR", "fr")).toBe("€");
  expect(currencySymbol("USD", "en")).toBe("$");
  expect(currencySymbol("CHF", "en")).toBeNull();
  expect(currencySymbol("XOF", "fr")).toBeNull();
});

it("multiplies thousandths, less than a minor unit lost", () => {
  expect([multiplies(450, 2990, 2, 135), multiplies(450, 2990, 2, 134), multiplies(450, 2990, 2, 133)]).toEqual([true, true, false]);
  expect([multiplies(2000, 655, 2, 131), multiplies(2000, 655, 2, 130), multiplies(2000, 25_000_000, 0, 50_000)]).toEqual([true, false, true]);
});

it("writes thousandths without useless zeros", () => {
  expect([450, 2000, 655, 5].map((n) => formatThousandths(n, 0, "fr"))).toEqual(["0,45", "2", "0,655", "0,005"]);
  expect([1500, 655, 20000].map((n) => formatThousandths(n, 2, "en"))).toEqual(["1.50", "0.655", "20.00"]);
  expect(formatThousandths(120_000, 0, "en")).toBe("120");
});
