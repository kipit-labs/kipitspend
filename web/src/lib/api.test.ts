import { onlineManager } from "@tanstack/react-query";
import { afterEach, describe, expect, it } from "vitest";

import { keepInSpace, queryKeyHash, setSpace } from "./api";

describe("keepInSpace", () => {
  afterEach(() => onlineManager.setOnline(true));
  const from = (space: string) => {
    setSpace(space);
    return { queryHash: queryKeyHash(["overview", "2026-11"]) };
  };

  it("keeps the last answer in the same space only", () => {
    const flat = from("flat");
    expect(keepInSpace("money", flat)).toBe("money");
    setSpace("fla");
    expect(keepInSpace("money", flat)).toBeUndefined();
    expect(keepInSpace("money", undefined)).toBeUndefined();
  });

  it("keeps nothing offline", () => {
    const flat = from("flat");
    onlineManager.setOnline(false);
    expect(keepInSpace("money", flat)).toBeUndefined();
  });
});
