import { afterEach, describe, expect, it, vi } from "vitest";
import { addWorkspace, listWorkspaces, removeWorkspace } from "./workspaces";

describe("api/workspaces", () => {
  afterEach(() => {
    vi.unstubAllGlobals();
  });

  it("lists registered workspaces", async () => {
    const fetchMock = vi.fn().mockResolvedValue(
      new Response(JSON.stringify([{ name: "proj-a", path: "/ws-a" }]), {
        status: 200,
        headers: { "Content-Type": "application/json" },
      }),
    );
    vi.stubGlobal("fetch", fetchMock);

    const list = await listWorkspaces();
    expect(fetchMock).toHaveBeenCalledWith("/api/web/workspaces", undefined);
    expect(list).toEqual([{ name: "proj-a", path: "/ws-a" }]);
  });

  it("adds and removes a workspace", async () => {
    const fetchMock = vi
      .fn()
      .mockResolvedValueOnce(
        new Response(JSON.stringify({ name: "proj-a", path: "/ws-a" }), {
          status: 201,
          headers: { "Content-Type": "application/json" },
        }),
      )
      .mockResolvedValueOnce(new Response(null, { status: 204 }));
    vi.stubGlobal("fetch", fetchMock);

    const added = await addWorkspace("proj-a", "/ws-a");
    expect(added).toEqual({ name: "proj-a", path: "/ws-a" });
    await expect(removeWorkspace("proj-a")).resolves.toBeUndefined();
    expect(fetchMock).toHaveBeenLastCalledWith("/api/web/workspaces/proj-a", { method: "DELETE" });
  });
});
