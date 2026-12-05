import { afterEach, describe, expect, it, vi } from "vitest";
import { listSkills } from "./skills";

describe("api/skills", () => {
  afterEach(() => {
    vi.unstubAllGlobals();
  });

  it("fetches skills for an absolute work_dir", async () => {
    const fetchMock = vi.fn().mockResolvedValue(
      new Response(JSON.stringify([{ name: "foo", description: "Foo skill" }]), {
        status: 200,
        headers: { "Content-Type": "application/json" },
      }),
    );
    vi.stubGlobal("fetch", fetchMock);

    await expect(listSkills("/ws-a")).resolves.toEqual([{ name: "foo", description: "Foo skill" }]);
    expect(fetchMock).toHaveBeenCalledWith("/api/web/skills?work_dir=%2Fws-a", undefined);
  });
});
