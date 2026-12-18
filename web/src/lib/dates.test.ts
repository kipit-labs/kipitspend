import { describe, expect, it } from "vitest";

import { addMonths, formatDate, formatMonth, isoDate } from "./dates";

describe("dates", () => {
  it("moves months across years", () => {
    expect(addMonths("2026-12", 1)).toBe("2027-01");
    expect(addMonths("2026-01", -1)).toBe("2025-12");
    expect(addMonths("2026-03", -5)).toBe("2025-10");
  });

  it("reads and writes calendar dates without slipping a day", () => {
    expect(isoDate(new Date(2026, 0, 31, 23, 59))).toBe("2026-01-31");
    expect(formatDate("2026-01-31", "en", { day: "numeric" })).toBe("31");
    expect(formatMonth("2026-12", "fr")).toBe("décembre 2026");
  });
});
