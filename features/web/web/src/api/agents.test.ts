import { afterEach, describe, expect, it, vi } from "vitest";
import { ApiError } from "./client";
import { listAgents } from "./agents";

describe("api/agents", () => {
  afterEach(() => {
    vi.unstubAllGlobals();
  });

  it("returns registered agent names from GET /api/v1/agents", async () => {
    const fetchMock = vi.fn().mockResolvedValue(
      new Response(
        JSON.stringify([
          { name: "cursor", supports_interrupt_resume: false },
          { name: "claudecode", supports_interrupt_resume: false },
        ]),
        { status: 200, headers: { "Content-Type": "application/json" } },
      ),
    );
    vi.stubGlobal("fetch", fetchMock);

    await expect(listAgents()).resolves.toEqual(["cursor", "claudecode"]);
    expect(fetchMock).toHaveBeenCalledWith("/api/v1/agents", undefined);
  });

  it("returns an empty array when the API returns []", async () => {
    vi.stubGlobal(
      "fetch",
      vi.fn().mockResolvedValue(
        new Response(JSON.stringify([]), {
          status: 200,
          headers: { "Content-Type": "application/json" },
        }),
      ),
    );

    await expect(listAgents()).resolves.toEqual([]);
  });

  it("throws ApiError on HTTP 500", async () => {
    vi.stubGlobal("fetch", vi.fn().mockResolvedValue(new Response("boom", { status: 500 })));

    await expect(listAgents()).rejects.toMatchObject({
      name: "ApiError",
      status: 500,
      message: "boom",
    } satisfies Partial<ApiError>);
  });

  it("drops entries with missing or blank names", async () => {
    vi.stubGlobal(
      "fetch",
      vi.fn().mockResolvedValue(
        new Response(
          JSON.stringify([{ name: "cursor" }, { name: "  " }, { name: "" }, {}]),
          { status: 200, headers: { "Content-Type": "application/json" } },
        ),
      ),
    );

    await expect(listAgents()).resolves.toEqual(["cursor"]);
  });
});
