import { describe, expect, it } from "vitest";
import { isExternalHttpUrl, isSafeUrl, safeUrlTransform } from "./markdownUrl";

describe("markdownUrl", () => {
  const cases: Array<[string, string, boolean]> = [
    ["https", "https://a.b/c", true],
    ["http", "http://a.b", true],
    ["upper-case scheme", "HTTP://A.B", true],
    ["relative path", "docs/a.md", true],
    ["dot-relative", "./a.md", true],
    ["hash", "#sec", true],
    ["javascript", "javascript:alert(1)", false],
    ["mixed-case javascript", "JaVaScRiPt:alert(1)", false],
    ["data", "data:text/html,x", false],
    ["vbscript", "vbscript:x", false],
    ["mailto", "mailto:a@b", false],
    ["scheme-relative", "//evil.example/x", false],
    ["empty", "", false],
    ["leading-space javascript", "  javascript:x", false],
  ];

  it.each(cases)("isSafeUrl: %s", (_name, url, want) => {
    expect(isSafeUrl(url)).toBe(want);
  });

  it("safeUrlTransform blanks unsafe URLs and keeps safe ones", () => {
    expect(safeUrlTransform("javascript:alert(1)")).toBe("");
    expect(safeUrlTransform("https://a.b/c")).toBe("https://a.b/c");
    expect(safeUrlTransform("docs/a.md")).toBe("docs/a.md");
  });

  it("isExternalHttpUrl is true only for absolute http(s)", () => {
    expect(isExternalHttpUrl("https://a.b")).toBe(true);
    expect(isExternalHttpUrl("HTTP://a.b")).toBe(true);
    expect(isExternalHttpUrl("docs/a.md")).toBe(false);
    expect(isExternalHttpUrl("#x")).toBe(false);
    expect(isExternalHttpUrl("javascript:x")).toBe(false);
  });
});
