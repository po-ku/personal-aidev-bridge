import { fireEvent, render, screen, waitFor } from "@testing-library/react";
import mermaid from "mermaid";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { ApiError } from "../api/client";
import { getMarkdown, MarkdownDocument } from "../api/markdown";
import { MarkdownViewer } from "./MarkdownViewer";

vi.mock("mermaid", () => ({
  default: { initialize: vi.fn(), render: vi.fn() },
}));

vi.mock("../api/markdown", () => ({
  getMarkdown: vi.fn(),
  listMarkdownFiles: vi.fn(),
}));

const getMarkdownMock = vi.mocked(getMarkdown);
const mermaidRenderMock = vi.mocked(mermaid.render);

function doc(path: string, content: string): MarkdownDocument {
  return { path, content, size: content.length, mod_time: "2026-01-01T00:00:00Z" };
}

function deferred<T>() {
  let resolve!: (v: T) => void;
  const promise = new Promise<T>((res) => {
    resolve = res;
  });
  return { promise, resolve };
}

function renderViewer(overrides: Partial<React.ComponentProps<typeof MarkdownViewer>> = {}) {
  const props = {
    workDir: "/ws",
    path: "docs/sample.md",
    onClose: vi.fn(),
    onUnauthorized: vi.fn(),
    ...overrides,
  };
  return { props, ...render(<MarkdownViewer {...props} />) };
}

describe("MarkdownViewer", () => {
  beforeEach(() => {
    getMarkdownMock.mockReset();
    mermaidRenderMock.mockReset();
    mermaidRenderMock.mockResolvedValue({ svg: "<svg></svg>", diagramType: "flowchart" });
  });

  it("shows loading, then renders headings and tables instead of raw markdown", async () => {
    const d = deferred<MarkdownDocument>();
    getMarkdownMock.mockReturnValue(d.promise);
    const { container } = renderViewer();
    expect(screen.getByTestId("md-viewer-loading")).toBeInTheDocument();
    expect(screen.getByTestId("md-viewer-title")).toHaveTextContent("docs/sample.md");

    d.resolve(doc("docs/sample.md", "# Title\n\n| a | b |\n|---|---|\n| 1 | 2 |\n"));
    expect(await screen.findByTestId("md-rendered")).toBeInTheDocument();
    expect(getMarkdownMock).toHaveBeenCalledWith("/ws", "docs/sample.md");
    expect(container.querySelector("h1")?.textContent).toBe("Title");
    expect(container.querySelector("table")).not.toBeNull();
    expect(container.textContent).not.toContain("|---|");
    expect(screen.queryByTestId("md-source")).not.toBeInTheDocument();
  });

  it("toggles between rendered view and raw source", async () => {
    getMarkdownMock.mockResolvedValue(doc("docs/sample.md", "# Title\n"));
    renderViewer();
    await screen.findByTestId("md-rendered");

    const toggle = screen.getByTestId("md-source-toggle");
    expect(toggle).toHaveAttribute("aria-pressed", "false");
    fireEvent.click(toggle);
    expect(screen.getByTestId("md-source")).toHaveTextContent("# Title");
    expect(screen.queryByTestId("md-rendered")).not.toBeInTheDocument();
    expect(toggle).toHaveAttribute("aria-pressed", "true");

    fireEvent.click(toggle);
    expect(screen.getByTestId("md-rendered")).toBeInTheDocument();
    expect(screen.queryByTestId("md-source")).not.toBeInTheDocument();
  });

  it.each([
    [404, "not found", "ファイルが見つかりません"],
    [413, "too large", "ファイルが大きすぎて表示できません"],
    [403, "work_dir is not a registered workspace", "work_dir is not a registered workspace"],
    [400, "invalid markdown path", "invalid markdown path"],
    [500, "internal error", "読み込みに失敗しました"],
  ])("maps HTTP %i to a message", async (status, serverText, shown) => {
    getMarkdownMock.mockRejectedValue(new ApiError(status, serverText));
    renderViewer();
    expect(await screen.findByTestId("md-viewer-error")).toHaveTextContent(shown);
    expect(screen.queryByTestId("md-rendered")).not.toBeInTheDocument();
  });

  it("calls onUnauthorized on 401", async () => {
    getMarkdownMock.mockRejectedValue(new ApiError(401, "unauthorized"));
    const { props } = renderViewer();
    await waitFor(() => expect(props.onUnauthorized).toHaveBeenCalledTimes(1));
  });

  it("refetches when path changes and ignores a stale response", async () => {
    const first = deferred<MarkdownDocument>();
    getMarkdownMock
      .mockReturnValueOnce(first.promise)
      .mockResolvedValueOnce(doc("b.md", "# Second\n"));
    const { rerender, props, container } = renderViewer({ path: "a.md" });
    rerender(<MarkdownViewer {...props} path="b.md" />);
    await waitFor(() => expect(container.querySelector("h1")?.textContent).toBe("Second"));

    first.resolve(doc("a.md", "# First\n"));
    await new Promise((r) => setTimeout(r, 20));
    expect(container.querySelector("h1")?.textContent).toBe("Second");
    expect(getMarkdownMock).toHaveBeenCalledWith("/ws", "b.md");
  });

  it("shows the back button only when onBack is given, and close calls onClose", async () => {
    getMarkdownMock.mockResolvedValue(doc("docs/sample.md", "x"));
    const first = renderViewer();
    await screen.findByTestId("md-rendered");
    expect(screen.queryByTestId("md-viewer-back")).not.toBeInTheDocument();
    fireEvent.click(screen.getByTestId("md-viewer-close"));
    expect(first.props.onClose).toHaveBeenCalledTimes(1);
    first.unmount();

    const onBack = vi.fn();
    renderViewer({ onBack });
    await screen.findByTestId("md-rendered");
    fireEvent.click(screen.getByTestId("md-viewer-back"));
    expect(onBack).toHaveBeenCalledTimes(1);
  });

  it("keeps other content when a mermaid block is broken", async () => {
    mermaidRenderMock.mockRejectedValue(new Error("Parse error"));
    getMarkdownMock.mockResolvedValue(doc("x.md", "# Heading\n\n```mermaid\nbad\n```\n"));
    const { container } = renderViewer({ path: "x.md" });
    expect(await screen.findByTestId("mermaid-error")).toBeInTheDocument();
    expect(container.querySelector("h1")?.textContent).toBe("Heading");
  });
});
