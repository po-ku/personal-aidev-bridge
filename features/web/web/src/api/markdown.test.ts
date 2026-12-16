import { afterEach, describe, expect, it, vi } from "vitest";
import { ApiError } from "./client";
import { getMarkdown, listMarkdownFiles } from "./markdown";

describe("api/markdown", () => {
  afterEach(() => {
    vi.unstubAllGlobals();
  });

  it("lists markdown files for an encoded work_dir", async () => {
    const body = { files: [{ path: "a.md", size: 3, mod_time: "2026-01-01T00:00:00Z" }], truncated: false };
    const fetchMock = vi.fn().mockResolvedValue(
      new Response(JSON.stringify(body), { status: 200, headers: { "Content-Type": "application/json" } }),
    );
    vi.stubGlobal("fetch", fetchMock);

    await expect(listMarkdownFiles("/ws a")).resolves.toEqual(body);
    expect(fetchMock).toHaveBeenCalledWith("/api/web/markdown/files?work_dir=%2Fws%20a", undefined);
  });

  it("gets a document with encoded work_dir and path", async () => {
    const body = { path: "docs/日本語.md", content: "# x", size: 3, mod_time: "2026-01-01T00:00:00Z" };
    const fetchMock = vi.fn().mockResolvedValue(
      new Response(JSON.stringify(body), { status: 200, headers: { "Content-Type": "application/json" } }),
    );
    vi.stubGlobal("fetch", fetchMock);

    await expect(getMarkdown("/ws", "docs/日本語.md")).resolves.toEqual(body);
    expect(fetchMock).toHaveBeenCalledWith(
      "/api/web/markdown?work_dir=%2Fws&path=docs%2F%E6%97%A5%E6%9C%AC%E8%AA%9E.md",
      undefined,
    );
  });

  it.each([404, 413])("throws ApiError with status %i", async (status) => {
    vi.stubGlobal("fetch", vi.fn().mockResolvedValue(new Response("nope", { status })));
    const err = await getMarkdown("/ws", "a.md").catch((e: unknown) => e);
    expect(err).toBeInstanceOf(ApiError);
    expect((err as ApiError).status).toBe(status);
  });
});
