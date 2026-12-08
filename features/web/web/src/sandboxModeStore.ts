import type { SessionInfo } from "./api/client";

const STORAGE_KEY = "pab.web.sandboxModes";

function readMap(): Record<string, string> {
  try {
    const raw = localStorage.getItem(STORAGE_KEY);
    if (!raw) {
      return {};
    }
    const parsed: unknown = JSON.parse(raw);
    if (!parsed || typeof parsed !== "object" || Array.isArray(parsed)) {
      return {};
    }
    const out: Record<string, string> = {};
    for (const [k, v] of Object.entries(parsed as Record<string, unknown>)) {
      if (typeof v === "string" && v.trim()) {
        out[k] = v;
      }
    }
    return out;
  } catch {
    return {};
  }
}

function writeMap(map: Record<string, string>): void {
  localStorage.setItem(STORAGE_KEY, JSON.stringify(map));
}

export function rememberSandboxMode(sessionId: string, mode: string): void {
  if (!sessionId || !mode.trim()) {
    return;
  }
  const map = readMap();
  map[sessionId] = mode.trim();
  writeMap(map);
}

export function forgetSandboxMode(sessionId: string): void {
  const map = readMap();
  if (!(sessionId in map)) {
    return;
  }
  delete map[sessionId];
  writeMap(map);
}

export function lookupSandboxMode(sessionId: string): string | undefined {
  return readMap()[sessionId];
}

/** Prefer API sandbox_mode; fall back to remembered create-time mode, else unknown. */
export function resolveSandboxMode(sess: Pick<SessionInfo, "id" | "sandbox_mode">): string {
  const fromApi = sess.sandbox_mode?.trim();
  if (fromApi) {
    return fromApi;
  }
  return lookupSandboxMode(sess.id) ?? "unknown";
}
