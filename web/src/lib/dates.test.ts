import { describe, expect, it } from "vitest";

import { addMonths, daysLeft, formatDate, formatMonth, isoDate } from "./dates";

describe("dates", () => {
  it("moves months across years", () => {
    expect(addMonths("2026-12", 1)).toBe("2027-01");
    expect(addMonths("2026-01", -1)).toBe("2025-12");
    expect(addMonths("2026-03", -5)).toBe("2025-10");
  });

  it("counts the days left in a month, today included", () => {
    expect(daysLeft("2026-02", "2026-02-27")).toBe(2);
    expect(daysLeft("2024-02", "2024-02-01")).toBe(29);
    expect(daysLeft("2026-01", "2026-02-10")).toBe(0);
    expect(daysLeft("2026-03", "2026-02-10")).toBe(31);
  });

  it("reads and writes calendar dates without slipping a day", () => {
    expect(isoDate(new Date(2026, 0, 31, 23, 59))).toBe("2026-01-31");
    expect(formatDate("2026-01-31", "en", { day: "numeric" })).toBe("31");
    expect(formatMonth("2026-12", "fr")).toBe("décembre 2026");
  });
});
