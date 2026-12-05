import type { UsageLike } from "../contextUsage";

// SessionInfo is the subset of arctic-tern client/v1 SessionInfo used by the UI.
export type SessionInfo = {
  id: string;
  agent_name: string;
  status: string;
  work_dir: string;
  model?: string;
  sandbox_mode?: string;
  created_at?: string;
  usage?: UsageLike;
};

export class ApiError extends Error {
  constructor(
    readonly status: number,
    message: string,
  ) {
    super(message);
    this.name = "ApiError";
  }
}

// apiRequest calls a relative API path and throws ApiError on non-2xx.
export async function apiRequest<T>(path: string, init?: RequestInit): Promise<T> {
  const resp = await fetch(path, init);
  if (!resp.ok) {
    const text = await resp.text();
    throw new ApiError(resp.status, text.trim() || `HTTP ${resp.status}`);
  }
  if (resp.status === 204) {
    return undefined as T;
  }
  return (await resp.json()) as T;
}

// listSessions returns sessions that belong to workDir only (agentd filters by work_dir).
export async function listSessions(workDir: string): Promise<SessionInfo[]> {
  const data = await apiRequest<SessionInfo[] | { sessions?: SessionInfo[] }>(
    `/api/v1/sessions?work_dir=${encodeURIComponent(workDir)}`,
  );
  if (Array.isArray(data)) {
    return data;
  }
  return data?.sessions ?? [];
}

// discardSession deletes one session of workDir. Resolves on 204.
export async function discardSession(id: string, workDir: string): Promise<void> {
  await apiRequest<void>(
    `/api/v1/sessions/${encodeURIComponent(id)}?work_dir=${encodeURIComponent(workDir)}`,
    { method: "DELETE" },
  );
}
