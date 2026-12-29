import { expect, test } from "vitest";

import type { Category, CategoryRule } from "@/lib/api";

import { ruleFor } from "./ruleFor";

const category = (id: string, archived = false) => ({ id, archived }) as Category;
const rules: CategoryRule[] = [
  { id: "1", note: "Old shop", categoryId: "old" },
  { id: "2", note: "Night  Market", categoryId: "fun" },
  { id: "3", note: "market", categoryId: "food" },
  { id: "4", note: "refund", categoryId: "pay" },
];
const spending = [category("food"), category("fun"), category("old", true)];

test("the first rule that fits, whatever the case and the spaces", () => {
  expect(ruleFor(rules, spending, "CB 12 NIGHT MARKET")?.id).toBe("2");
  expect(ruleFor(rules, spending, "Super Market")?.id).toBe("3");
  expect(ruleFor(rules, spending, "")).toBeUndefined();
});

test("a category archived, or of the other kind, takes nothing", () => {
  expect(ruleFor(rules, spending, "old shop")).toBeUndefined();
  expect(ruleFor(rules, spending, "refund")).toBeUndefined();
});
