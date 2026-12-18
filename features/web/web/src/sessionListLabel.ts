import type { SessionInfo } from "./api/client";

/** Visible session id prefix on list buttons (character count, not hex digits). */
export function shortSessionId(id: string): string {
  return id.slice(0, 4);
}

/** Build list button label: "1. a1b2 (claudecode / workspace-write / active)". ordinal is 1-based. */
export function formatSessionListLabel(
  sess: Pick<SessionInfo, "id" | "status" | "sandbox_mode"> & { agent_name?: string },
  ordinal: number,
): string {
  const agent = sess.agent_name?.trim() || "unknown";
  const mode = sess.sandbox_mode?.trim() || "unknown";
  return `${ordinal}. ${shortSessionId(sess.id)} (${agent} / ${mode} / ${sess.status})`;
}

function createdAtMs(raw: string | undefined): number | null {
  if (!raw?.trim()) {
    return null;
  }
  const ms = Date.parse(raw);
  return Number.isNaN(ms) ? null : ms;
}

/**
 * Oldest-first by created_at. Missing/invalid timestamps sort after dated ones.
 * If no session has a parseable created_at, keep input order.
 */
export function sortSessionsForList(sessions: SessionInfo[]): SessionInfo[] {
  const dated = sessions.some((s) => createdAtMs(s.created_at) != null);
  if (!dated) {
    return sessions.slice();
  }
  return sessions
    .map((s, index) => ({ s, index, t: createdAtMs(s.created_at) }))
    .sort((a, b) => {
      const ta = a.t ?? Number.POSITIVE_INFINITY;
      const tb = b.t ?? Number.POSITIVE_INFINITY;
      if (ta !== tb) {
        return ta - tb;
      }
      return a.index - b.index;
    })
    .map((x) => x.s);
}
