import { describe, expect, it } from "vitest";
import { BodySegment, splitMarkdownPaths } from "./markdownPaths";

const text = (t: string): BodySegment => ({ kind: "text", text: t });
const md = (t: string, path: string): BodySegment => ({ kind: "mdpath", text: t, path });

describe("splitMarkdownPaths", () => {
  const cases: Array<[string, string, BodySegment[]]> = [
    ["plain path", "見て docs/a.md です", [text("見て "), md("docs/a.md", "docs/a.md"), text(" です")]],
    ["backticks", "`docs/a.md`", [text("`"), md("docs/a.md", "docs/a.md"), text("`")]],
    ["bold", "**docs/a.md**", [text("**"), md("docs/a.md", "docs/a.md"), text("**")]],
    ["markdown link", "[x](docs/a.md)", [text("[x]("), md("docs/a.md", "docs/a.md"), text(")")]],
    [
      "absolute inside workspace",
      "/ws/docs/a.md",
      [md("/ws/docs/a.md", "docs/a.md")],
    ],
    ["dot-relative", "./a.md", [md("./a.md", "a.md")]],
    ["trailing period", "docs/a.md.", [md("docs/a.md", "docs/a.md"), text(".")]],
    ["trailing comma", "docs/a.md, ok", [md("docs/a.md", "docs/a.md"), text(", ok")]],
    ["line number suffix", "docs/a.md:12", [md("docs/a.md", "docs/a.md"), text(":12")]],
    [
      "two paths",
      "a.md と b.md",
      [md("a.md", "a.md"), text(" と "), md("b.md", "b.md")],
    ],
  ];

  it.each(cases)("splits: %s", (_name, input, want) => {
    expect(splitMarkdownPaths(input, "/ws")).toEqual(want);
  });

  const notLinks = [
    "/etc/a.md",
    "https://x.y/a.md",
    "../a.md",
    ".git/x.md",
    "node_modules/p/r.md",
    "a.mdx",
    "a.md.bak",
    "readme.md-old",
    "~/notes.md",
  ];

  it.each(notLinks)("does not link %s", (input) => {
    expect(splitMarkdownPaths(input, "/ws")).toEqual([text(input)]);
  });

  it("returns an empty list for empty input and one text segment without md", () => {
    expect(splitMarkdownPaths("", "/ws")).toEqual([]);
    expect(splitMarkdownPaths("no files here", "/ws")).toEqual([text("no files here")]);
  });

  it("round-trips: joined segments equal the input", () => {
    const input = "see `docs/a.md`, /ws/b.md and ../c.md.\nnext line a.md";
    const joined = splitMarkdownPaths(input, "/ws")
      .map((s) => s.text)
      .join("");
    expect(joined).toBe(input);
  });
});
