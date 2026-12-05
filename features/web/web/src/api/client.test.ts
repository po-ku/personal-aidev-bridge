import { afterEach, describe, expect, it, vi } from "vitest";
import { ApiError, discardSession, listSessions } from "./client";

describe("api/client", () => {
  afterEach(() => {
    vi.unstubAllGlobals();
  });

  it("encodes work_dir in listSessions", async () => {
    const fetchMock = vi.fn().mockResolvedValue(
      new Response(JSON.stringify([{ id: "S1", agent_name: "cursor", status: "active", work_dir: "/ws a" }]), {
        status: 200,
        headers: { "Content-Type": "application/json" },
      }),
    );
    vi.stubGlobal("fetch", fetchMock);

    const sessions = await listSessions("/ws a");
    expect(fetchMock).toHaveBeenCalledWith("/api/v1/sessions?work_dir=%2Fws%20a", undefined);
    expect(sessions).toHaveLength(1);
    expect(sessions[0].id).toBe("S1");
  });

  it("sends DELETE and resolves on 204 for discardSession", async () => {
    const fetchMock = vi.fn().mockResolvedValue(new Response(null, { status: 204 }));
    vi.stubGlobal("fetch", fetchMock);

    await expect(discardSession("S1", "/ws-a")).resolves.toBeUndefined();
    expect(fetchMock).toHaveBeenCalledWith("/api/v1/sessions/S1?work_dir=%2Fws-a", { method: "DELETE" });
  });

  it("throws ApiError on 500 in discardSession", async () => {
    const fetchMock = vi.fn().mockResolvedValue(new Response("disk failure", { status: 500 }));
    vi.stubGlobal("fetch", fetchMock);

    await expect(discardSession("S1", "/ws-a")).rejects.toMatchObject({
      name: "ApiError",
      status: 500,
      message: "disk failure",
    } satisfies Partial<ApiError>);
  });
});
