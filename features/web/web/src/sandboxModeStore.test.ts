import { beforeEach, describe, expect, it } from "vitest";
import {
  forgetSandboxMode,
  lookupSandboxMode,
  rememberSandboxMode,
  resolveSandboxMode,
} from "./sandboxModeStore";

describe("sandboxModeStore", () => {
  beforeEach(() => {
    localStorage.clear();
  });

  it("remembers and looks up modes", () => {
    rememberSandboxMode("S1", "read-only");
    expect(lookupSandboxMode("S1")).toBe("read-only");
  });

  it("forgets modes", () => {
    rememberSandboxMode("S1", "workspace-write");
    forgetSandboxMode("S1");
    expect(lookupSandboxMode("S1")).toBeUndefined();
  });

  it("persists across readMap via localStorage", () => {
    rememberSandboxMode("S1", "danger-full-access");
    expect(JSON.parse(localStorage.getItem("pab.web.sandboxModes")!)).toEqual({
      S1: "danger-full-access",
    });
    expect(lookupSandboxMode("S1")).toBe("danger-full-access");
  });

  it("tolerates invalid JSON in localStorage", () => {
    localStorage.setItem("pab.web.sandboxModes", "{not-json");
    expect(lookupSandboxMode("S1")).toBeUndefined();
    rememberSandboxMode("S1", "workspace-write");
    expect(lookupSandboxMode("S1")).toBe("workspace-write");
  });

  it("resolveSandboxMode prefers API then store then unknown", () => {
    expect(resolveSandboxMode({ id: "S1", sandbox_mode: "read-only" })).toBe("read-only");
    rememberSandboxMode("S2", "workspace-write");
    expect(resolveSandboxMode({ id: "S2" })).toBe("workspace-write");
    expect(resolveSandboxMode({ id: "S3" })).toBe("unknown");
  });
});
