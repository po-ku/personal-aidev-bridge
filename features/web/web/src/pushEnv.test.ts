import { afterEach, describe, expect, it, vi } from "vitest";
import { hasPushSubscription, isStandalone } from "./pushEnv";

describe("pushEnv", () => {
  afterEach(() => {
    vi.unstubAllGlobals();
  });

  it("detects display-mode standalone", () => {
    vi.stubGlobal(
      "matchMedia",
      vi.fn((query: string) => ({
        matches: query === "(display-mode: standalone)",
        media: query,
        addEventListener: vi.fn(),
        removeEventListener: vi.fn(),
      })),
    );
    expect(isStandalone()).toBe(true);
  });

  it("detects iOS navigator.standalone", () => {
    vi.stubGlobal(
      "matchMedia",
      vi.fn(() => ({
        matches: false,
        media: "",
        addEventListener: vi.fn(),
        removeEventListener: vi.fn(),
      })),
    );
    Object.defineProperty(window.navigator, "standalone", {
      configurable: true,
      value: true,
    });
    expect(isStandalone()).toBe(true);
    Object.defineProperty(window.navigator, "standalone", {
      configurable: true,
      value: undefined,
    });
  });

  it("returns false when neither standalone signal is set", () => {
    vi.stubGlobal(
      "matchMedia",
      vi.fn(() => ({
        matches: false,
        media: "",
        addEventListener: vi.fn(),
        removeEventListener: vi.fn(),
      })),
    );
    expect(isStandalone()).toBe(false);
  });

  it("hasPushSubscription is true when getSubscription returns an object", async () => {
    const getSubscription = vi.fn().mockResolvedValue({ endpoint: "https://push.example/1" });
    const getRegistration = vi.fn().mockResolvedValue({
      pushManager: { getSubscription },
    });
    Object.defineProperty(window.navigator, "serviceWorker", {
      configurable: true,
      value: { getRegistration },
    });
    await expect(hasPushSubscription()).resolves.toBe(true);
  });

  it("hasPushSubscription is false when there is no registration", async () => {
    Object.defineProperty(window.navigator, "serviceWorker", {
      configurable: true,
      value: { getRegistration: vi.fn().mockResolvedValue(undefined) },
    });
    await expect(hasPushSubscription()).resolves.toBe(false);
  });
});
