import { describe, expect, it } from "vitest";

import { detectSeparator, parseCsv } from "./csv";

describe("csv", () => {
  it("finds the separator outside quotes", () => {
    expect(detectSeparator("date;label;amount\n1,2,3,4")).toBe(";");
    expect(detectSeparator('"a;b;c",x,y\n')).toBe(",");
    expect(detectSeparator("a\tb\tc")).toBe("\t");
    expect(detectSeparator("one column")).toBe(",");
  });

  it("reads quotes, doubled quotes, line breaks and blank lines", () => {
    const text = '﻿date,note\r\n2026-11-02,"Books, ""used"""\r\n\r\n2026-11-03,"two\nlines"\n,\n2026-11-04,';
    expect(parseCsv(text, ",")).toEqual([
      ["date", "note"],
      ["2026-11-02", 'Books, "used"'],
      ["2026-11-03", "two\nlines"],
      ["2026-11-04", ""],
    ]);
    expect(parseCsv("a;b\n1,5;2", ";")).toEqual([["a", "b"], ["1,5", "2"]]);
    expect(parseCsv("", ",")).toEqual([]);
  });
});
