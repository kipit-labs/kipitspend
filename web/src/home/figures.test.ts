import { describe, expect, it } from "vitest";

import { dentist, dentistOwed, lines, month, payments, rent, rentParts, steps, tripTotal } from "./figures";

describe("the home page's figures", () => {
  it("settles the trip: balances cancel out after every expense, and the payments bring everyone to zero", () => {
    for (const balances of steps) expect(balances.reduce((a, b) => a + b, 0)).toBe(0);
    expect(tripTotal).toBe(45900);
    expect(steps.at(-1)).toEqual([15900, -3330, -12570]);
    expect(payments).toEqual([
      { from: "Elif", to: "Nora", amount: 12570 },
      { from: "Sam", to: "Nora", amount: 3330 },
    ]);
  });

  it("splits the rent and the dentist", () => {
    expect(rentParts).toEqual([72000, 48000]);
    expect(rentParts[0] + rentParts[1]).toBe(rent.amount);
    expect(dentistOwed).toBe(4750); // half of 25, all of 35
    expect(dentist.amount - dentistOwed).toBe(1250);
  });

  it("has the bank's lines within the month's categories", () => {
    expect(month.categories.find((c) => c.key === "housing")?.spent).toBe(rentParts[0]);
    for (const c of month.categories) {
      const imported = lines.filter((l) => l.category === c.key).reduce((sum, l) => sum + l.amount, 0);
      expect(imported).toBeLessThanOrEqual(c.spent);
    }
  });
});
