import { describe, expect, it } from "vitest";
import { agentDisplayName } from "./agentDisplayName";

describe("agentDisplayName", () => {
  it("maps claudecode to Claude Code", () => {
    expect(agentDisplayName("claudecode")).toBe("Claude Code");
  });

  it("maps cursor to Cursor", () => {
    expect(agentDisplayName("cursor")).toBe("Cursor");
  });

  it("passes through unknown names", () => {
    expect(agentDisplayName("other")).toBe("other");
  });
});
