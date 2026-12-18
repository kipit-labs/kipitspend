import { describe, expect, it } from "vitest";

import type { Member } from "@/lib/api";

import { percent, readBrackets, ruleShares, type BracketRow } from "./rules";

const meals = [
  { upTo: 2500, bp: 5000 },
  { upTo: 0, bp: 10000 },
];

describe("readBrackets", () => {
  it("reads limits in the currency and percentages", () => {
    const rows: BracketRow[] = [
      { upTo: "25", percent: "50" },
      { upTo: "", percent: "100" },
    ];
    expect(readBrackets(rows, 2)).toEqual(meals);
    expect(readBrackets([{ upTo: "", percent: "33,33" }], 2)).toEqual([{ upTo: 0, bp: 3333 }]);
  });

  it("refuses what the server would", () => {
    for (const rows of [
      [{ upTo: "", percent: "" }],
      [{ upTo: "", percent: "100.5" }],
      [{ upTo: "", percent: "33.333" }],
      [
        { upTo: "", percent: "50" },
        { upTo: "", percent: "100" },
      ],
      [
        { upTo: "25", percent: "50" },
        { upTo: "20", percent: "50" },
        { upTo: "", percent: "100" },
      ],
      [
        { upTo: "0", percent: "50" },
        { upTo: "", percent: "100" },
      ],
    ])
      expect(readBrackets(rows, 2), JSON.stringify(rows)).toBeNull();
  });
});

describe("ruleShares", () => {
  const ms: Member[] = [
    { id: "ana", name: "Ana", weight: 3 },
    { id: "bo", name: "Bo", weight: 2 },
    { id: "sam", name: "Sam", weight: 1 },
  ];
  it("gives the others the rule's part by weight and the payer the rest, as the server", () => {
    expect(ruleShares(ms, 4000, ["bo", "sam"], "ana", meals)).toEqual(new Map([["ana", 1250], ["bo", 1834], ["sam", 916]]));
    expect(ruleShares(ms, 4000, ["ana", "sam"], "ana", meals)).toEqual(new Map([["ana", 1250], ["sam", 2750]]));
  });
  it("is for nobody without others", () => {
    expect(ruleShares(ms, 4000, ["ana"], "ana", meals)).toBeNull();
  });
});

it("writes a percentage in the language", () => {
  expect(percent(5000, "en")).toBe("50");
  expect(percent(3333, "fr")).toBe("33,33");
});
