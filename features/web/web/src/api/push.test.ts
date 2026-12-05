import { afterEach, describe, expect, it, vi } from "vitest";
import { getVapidConfig, subscribePush, unsubscribePush } from "./push";

describe("api/push", () => {
  afterEach(() => {
    vi.unstubAllGlobals();
  });

  it("loads vapid config", async () => {
    const fetchMock = vi.fn().mockResolvedValue(
      new Response(JSON.stringify({ enabled: true, public_key: "pk" }), {
        status: 200,
        headers: { "Content-Type": "application/json" },
      }),
    );
    vi.stubGlobal("fetch", fetchMock);
    await expect(getVapidConfig()).resolves.toEqual({ enabled: true, public_key: "pk" });
    expect(fetchMock).toHaveBeenCalledWith("/api/web/push/vapid-public-key", undefined);
  });

  it("registers and unregisters subscriptions", async () => {
    const fetchMock = vi
      .fn()
      .mockResolvedValueOnce(
        new Response(JSON.stringify({ endpoint: "https://e", keys: { p256dh: "p", auth: "a" } }), {
          status: 201,
          headers: { "Content-Type": "application/json" },
        }),
      )
      .mockResolvedValueOnce(new Response(null, { status: 204 }));
    vi.stubGlobal("fetch", fetchMock);

    await subscribePush({ endpoint: "https://e", keys: { p256dh: "p", auth: "a" } });
    await unsubscribePush("https://e");
    expect(fetchMock).toHaveBeenLastCalledWith(
      "/api/web/push/subscriptions",
      expect.objectContaining({ method: "DELETE" }),
    );
  });
});
