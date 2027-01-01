import { expect, test } from "vitest";

import { together } from "./pages";

const page = (total: number | null, date: string | null) => ({ total, date, text: "" });

test("the date of the first page and the total of the last", () => {
  expect(together([page(null, "2026-09-01"), undefined, page(5420, null)])).toEqual({
    totals: [{ value: 5420, page: 3 }],
    dates: [{ value: "2026-09-01", page: 1 }],
  });
});

test("pages that agree say it once, pages that don't each say theirs", () => {
  expect(together([page(0, "2026-09-01"), page(5420, "2026-09-01"), page(5420, null)])).toEqual({
    totals: [{ value: 0, page: 1 }, { value: 5420, page: 2 }],
    dates: [{ value: "2026-09-01", page: 1 }],
  });
  expect(together([])).toEqual({ totals: [], dates: [] });
});
