import { fireEvent, render, screen, waitFor } from "@testing-library/react";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { ApiError } from "../api/client";
import { listMarkdownFiles } from "../api/markdown";
import { MdFileList } from "./MdFileList";

vi.mock("../api/markdown", () => ({
  getMarkdown: vi.fn(),
  listMarkdownFiles: vi.fn(),
}));

const listMock = vi.mocked(listMarkdownFiles);

const files = [
  { path: "docs/sample.md", size: 10, mod_time: "2026-01-02T03:04:05Z" },
  { path: "README.md", size: 5, mod_time: "2026-01-01T00:00:00Z" },
  { path: "docs/Other.md", size: 5, mod_time: "2025-12-31T00:00:00Z" },
];

function renderList(overrides: Partial<React.ComponentProps<typeof MdFileList>> = {}) {
  const props = {
    workDir: "/ws",
    onSelect: vi.fn(),
    onClose: vi.fn(),
    onUnauthorized: vi.fn(),
    ...overrides,
  };
  return { props, ...render(<MdFileList {...props} />) };
}

describe("MdFileList", () => {
  beforeEach(() => {
    listMock.mockReset();
  });

  it("lists files in API order with path and local modification time", async () => {
    listMock.mockResolvedValue({ files, truncated: false });
    renderList();
    const items = await screen.findAllByTestId("md-file-item");
    expect(listMock).toHaveBeenCalledWith("/ws");
    expect(items.map((i) => i.querySelector(".md-file-path")?.textContent)).toEqual([
      "docs/sample.md",
      "README.md",
      "docs/Other.md",
    ]);
    expect(items[0].querySelector(".md-file-mtime")?.textContent).toBe(
      new Date("2026-01-02T03:04:05Z").toLocaleString("ja-JP"),
    );
    expect(screen.queryByTestId("md-file-truncated")).not.toBeInTheDocument();
  });

  it("filters by case-insensitive substring and shows an empty message", async () => {
    listMock.mockResolvedValue({ files, truncated: false });
    renderList();
    await screen.findAllByTestId("md-file-item");

    fireEvent.change(screen.getByTestId("md-file-filter"), { target: { value: "OTHER" } });
    expect(screen.getAllByTestId("md-file-item")).toHaveLength(1);
    expect(screen.getByTestId("md-file-item")).toHaveTextContent("docs/Other.md");

    fireEvent.change(screen.getByTestId("md-file-filter"), { target: { value: "zzz" } });
    expect(screen.queryByTestId("md-file-item")).not.toBeInTheDocument();
    expect(screen.getByTestId("md-file-empty")).toBeInTheDocument();
  });

  it("calls onSelect with the clicked path", async () => {
    listMock.mockResolvedValue({ files, truncated: false });
    const { props } = renderList();
    const items = await screen.findAllByTestId("md-file-item");
    fireEvent.click(items[0]);
    expect(props.onSelect).toHaveBeenCalledWith("docs/sample.md");
  });

  it("shows a notice when the list is truncated", async () => {
    listMock.mockResolvedValue({ files, truncated: true });
    renderList();
    expect(await screen.findByTestId("md-file-truncated")).toHaveTextContent("一部のみ表示");
  });

  it("shows an empty message for no files", async () => {
    listMock.mockResolvedValue({ files: [], truncated: false });
    renderList();
    expect(await screen.findByTestId("md-file-empty")).toHaveTextContent("Markdown ファイルがありません");
  });

  it("reports 401 via onUnauthorized and other errors via alert", async () => {
    listMock.mockRejectedValueOnce(new ApiError(401, "unauthorized"));
    const first = renderList();
    await waitFor(() => expect(first.props.onUnauthorized).toHaveBeenCalledTimes(1));
    first.unmount();

    listMock.mockRejectedValueOnce(new ApiError(403, "work_dir is not a registered workspace"));
    renderList();
    expect(await screen.findByRole("alert")).toHaveTextContent("work_dir is not a registered workspace");
  });

  it("closes via the close button", async () => {
    listMock.mockResolvedValue({ files, truncated: false });
    const { props } = renderList();
    await screen.findAllByTestId("md-file-item");
    fireEvent.click(screen.getByTestId("md-list-close"));
    expect(props.onClose).toHaveBeenCalledTimes(1);
  });
});
