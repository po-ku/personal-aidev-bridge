import { describe, expect, it } from "vitest";
import { computeContextUsage, formatContextUsage, normalizeUsageFields } from "./contextUsage";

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

  it("accepts Cursor camelCase usage keys", () => {
    expect(normalizeUsageFields({ inputTokens: 10, cacheReadTokens: 90, outputTokens: 2 })).toEqual({
      input_tokens: 10,
      cached_input_tokens: 90,
      output_tokens: 2,
    });
    expect(computeContextUsage({ inputTokens: 10000, cacheReadTokens: 30000 }, 200000)).toEqual({
      percent: 20,
      used: 40000,
      window: 200000,
    });
  });

  it("returns null when usage is missing or window is invalid", () => {
    expect(computeContextUsage(null, 200000)).toBeNull();
    expect(computeContextUsage({ input_tokens: 1 }, 0)).toBeNull();
  });

  it("ignores session-derived billing sums for percent display", () => {
    expect(
      computeContextUsage({
        input_tokens: 509425,
        cached_input_tokens: 9632640,
        source: "derived_session_sum",
      }),
    ).toBeNull();
  });

  it("hides percent when turn billing tokens exceed the window (multi-call aggregate)", () => {
    // Real turn that previously rendered as 616%.
    expect(
      computeContextUsage({
        input_tokens: 107821,
        cached_input_tokens: 1123456,
        source: "cursor_result",
      }),
    ).toBeNull();
    expect(
      computeContextUsage({
        input_tokens: 188825,
        cached_input_tokens: 3843456,
        source: "cursor_result",
      }),
    ).toBeNull();
  });

  it("treats empty usage as zero used tokens", () => {
    expect(computeContextUsage({}, 200000)).toEqual({
      percent: 0,
      used: 0,
      window: 200000,
    });
  });

  it("formats with an approximate label and <1% for tiny usage", () => {
    expect(formatContextUsage({ percent: 42, used: 84000, window: 200000 })).toMatch(/^概算 context:/);
    expect(formatContextUsage({ percent: 0, used: 100, window: 200000 })).toContain("<1%");
  });
});
