import { describe, expect, it } from "vitest";
import { computeContextUsage, formatContextUsage } from "./contextUsage";

describe("contextUsage", () => {
  it("sums input and cache-read tokens against the window", () => {
    expect(computeContextUsage({ input_tokens: 4, cached_input_tokens: 96 }, 100)).toEqual({
      percent: 100,
      used: 100,
      window: 100,
    });
    expect(computeContextUsage({ input_tokens: 50 }, 200)).toEqual({
      percent: 25,
      used: 50,
      window: 200,
    });
  });

  it("returns null when usage is missing or window is invalid", () => {
    expect(computeContextUsage(null, 200000)).toBeNull();
    expect(computeContextUsage({ input_tokens: 1 }, 0)).toBeNull();
  });

  it("treats empty usage as zero used tokens", () => {
    expect(computeContextUsage({}, 200000)).toEqual({
      percent: 0,
      used: 0,
      window: 200000,
    });
  });

  it("formats with an approximate label", () => {
    expect(formatContextUsage({ percent: 42, used: 84000, window: 200000 })).toMatch(/^概算 context:/);
  });
});
