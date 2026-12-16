import { render, screen } from "@testing-library/react";
import mermaid from "mermaid";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { MarkdownRenderer } from "./MarkdownRenderer";

vi.mock("mermaid", () => ({
  default: { initialize: vi.fn(), render: vi.fn() },
}));

const renderMock = vi.mocked(mermaid.render);

function renderMd(source: string) {
  return render(<MarkdownRenderer source={source} />);
}

describe("MarkdownRenderer", () => {
  beforeEach(() => {
    renderMock.mockReset();
    renderMock.mockResolvedValue({ svg: "<svg data-testid='svg-ok'></svg>", diagramType: "flowchart" });
  });

  it("renders common markdown structure as HTML elements", () => {
    const { container } = renderMd(
      "# Title\n\npara with `inline`\n\n- a\n- b\n\n1. one\n\n> quote\n\n```go\nfmt.Println()\n```\n\n[l](https://x.y)\n",
    );
    expect(container.querySelector("h1")?.textContent).toBe("Title");
    expect(container.querySelector("p")).not.toBeNull();
    expect(container.querySelectorAll("ul > li")).toHaveLength(2);
    expect(container.querySelectorAll("ol > li")).toHaveLength(1);
    expect(container.querySelector("blockquote")?.textContent).toContain("quote");
    expect(container.querySelector("p code")?.textContent).toBe("inline");
    expect(container.querySelector("pre > code")?.textContent).toContain("fmt.Println()");
    expect(container.querySelector("a[href='https://x.y']")).not.toBeNull();
    expect(container.textContent).not.toContain("# Title");
  });

  it("renders GFM tables, strikethrough and task lists", () => {
    const { container } = renderMd("| a | b |\n|---|---|\n| 1 | 2 |\n\n~~gone~~\n\n- [x] done\n- [ ] todo\n");
    expect(container.querySelector("table thead th")?.textContent).toBe("a");
    expect(container.querySelector("table tbody td")?.textContent).toBe("1");
    expect(container.textContent).not.toContain("|---|");
    expect(container.querySelector("del")?.textContent).toBe("gone");
    const boxes = container.querySelectorAll("input[type='checkbox']");
    expect(boxes).toHaveLength(2);
    expect((boxes[0] as HTMLInputElement).checked).toBe(true);
    expect((boxes[0] as HTMLInputElement).disabled).toBe(true);
  });

  it("renders mermaid fences as diagrams without a pre wrapper", async () => {
    const { container } = renderMd("```mermaid\nflowchart LR; A-->B\n```\n");
    expect(await screen.findByTestId("mermaid-diagram")).toBeInTheDocument();
    expect(container.querySelector("pre")).toBeNull();
    expect(renderMock).toHaveBeenCalledWith(expect.any(String), "flowchart LR; A-->B");
  });

  it("keeps a broken mermaid block from breaking the rest of the document", async () => {
    renderMock.mockRejectedValue(new Error("Parse error"));
    const { container } = renderMd("# Heading\n\n```mermaid\nflowchart LR; A--\n```\n\nafter\n");
    expect(await screen.findByTestId("mermaid-error")).toBeInTheDocument();
    expect(container.querySelector("h1")?.textContent).toBe("Heading");
    expect(container.textContent).toContain("after");
  });

  it("does not render raw HTML and shows it as text", () => {
    const { container } = renderMd(
      "<script>alert(1)</script>\n\n<img src=x onerror=\"alert(1)\">\n\n<b onclick=\"x()\">b</b>\n",
    );
    expect(container.querySelector("script")).toBeNull();
    expect(container.querySelector("img")).toBeNull();
    expect(container.querySelector("[onerror]")).toBeNull();
    expect(container.querySelector("[onclick]")).toBeNull();
    expect(container.textContent).toContain("<script>alert(1)</script>");
  });

  it("only turns http(s) links into anchors", () => {
    const { container } = renderMd(
      "[bad](javascript:alert(1))\n\n[ok](https://example.com)\n\n[rel](docs/a.md)\n\n[hash](#sec)\n\n<https://auto.link>\n",
    );
    const anchors = Array.from(container.querySelectorAll("a"));
    expect(anchors.map((a) => a.getAttribute("href"))).toEqual(["https://example.com", "https://auto.link"]);
    for (const a of anchors) {
      expect(a).toHaveAttribute("target", "_blank");
      expect(a).toHaveAttribute("rel", "noopener noreferrer");
    }
    const disabled = Array.from(container.querySelectorAll("span.md-link-disabled")).map((s) => s.textContent);
    expect(disabled).toEqual(["bad", "rel", "hash"]);
    expect(container.innerHTML).not.toContain("javascript:");
  });

  it("replaces images with a placeholder and never creates img elements", () => {
    const { container } = renderMd("![alt text](https://e.example/i.png)\n\n![](rel.png)\n");
    expect(container.querySelector("img")).toBeNull();
    const placeholders = screen.getAllByTestId("md-image-placeholder").map((p) => p.textContent);
    expect(placeholders).toEqual(["[画像: alt text]", "[画像]"]);
  });

  it("renders an empty source without error", () => {
    const { container } = renderMd("");
    expect(container.querySelector("[data-testid='md-rendered']")).not.toBeNull();
  });
});
