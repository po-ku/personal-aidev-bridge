import { describe, expect, it } from "vitest";
import { SessionInfo } from "./api/client";
import { formatSessionListLabel, shortSessionId, sortSessionsForList } from "./sessionListLabel";

describe("sessionListLabel", () => {
  it("shortens id to first 4 characters", () => {
    expect(shortSessionId("a1b2cdef-xxxx")).toBe("a1b2");
    expect(shortSessionId("ab")).toBe("ab");
  });

  it("formats ordinal, short id, agent, mode, and status", () => {
    expect(
      formatSessionListLabel(
        {
          id: "a1b2cdef-xxxx",
          agent_name: "claudecode",
          sandbox_mode: "workspace-write",
          status: "active",
        },
        1,
      ),
    ).toBe("1. a1b2 (claudecode / workspace-write / active)");
  });

  it("uses unknown when agent_name is missing", () => {
    expect(
      formatSessionListLabel(
        { id: "a1b2cdef-xxxx", sandbox_mode: "workspace-write", status: "active" },
        1,
      ),
    ).toBe("1. a1b2 (unknown / workspace-write / active)");
  });

  it("uses unknown when sandbox_mode is missing", () => {
    expect(
      formatSessionListLabel({ id: "a1b2cdef-xxxx", agent_name: "cursor", status: "active" }, 2),
    ).toBe("2. a1b2 (cursor / unknown / active)");
  });

  it("sorts by created_at ascending and keeps stable order for ties", () => {
    const sessions: SessionInfo[] = [
      { id: "new", agent_name: "cursor", status: "active", work_dir: "/ws", created_at: "2026-12-08T12:00:00Z" },
      { id: "old", agent_name: "cursor", status: "active", work_dir: "/ws", created_at: "2026-12-07T12:00:00Z" },
      { id: "mid", agent_name: "cursor", status: "active", work_dir: "/ws", created_at: "2026-12-07T18:00:00Z" },
    ];
    expect(sortSessionsForList(sessions).map((s) => s.id)).toEqual(["old", "mid", "new"]);
  });

  it("places missing created_at after dated sessions", () => {
    const sessions: SessionInfo[] = [
      { id: "undated", agent_name: "cursor", status: "active", work_dir: "/ws" },
      { id: "old", agent_name: "cursor", status: "active", work_dir: "/ws", created_at: "2026-12-07T12:00:00Z" },
    ];
    expect(sortSessionsForList(sessions).map((s) => s.id)).toEqual(["old", "undated"]);
  });

  it("keeps input order when no created_at is parseable", () => {
    const sessions: SessionInfo[] = [
      { id: "b", agent_name: "cursor", status: "active", work_dir: "/ws" },
      { id: "a", agent_name: "cursor", status: "active", work_dir: "/ws", created_at: "not-a-date" },
    ];
    expect(sortSessionsForList(sessions).map((s) => s.id)).toEqual(["b", "a"]);
  });
});
