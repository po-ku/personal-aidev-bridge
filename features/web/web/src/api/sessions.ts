import { ApiError, apiRequest, SessionInfo } from "./client";

export type SandboxMode = "read-only" | "workspace-write" | "danger-full-access";

export type CreateSessionParams = {
  agent?: string;
  sandboxMode?: SandboxMode;
};

export type ToolBlock = {
  id: string;
  name: string;
  input?: string;
  output?: string;
  isError?: boolean;
};

export type ChatMessage = {
  id: string;
  role: "user" | "assistant";
  content: string;
  tools?: ToolBlock[];
};

export type TokenUsage = {
  input_tokens?: number;
  output_tokens?: number;
  total_tokens?: number;
};

export type StreamEvent =
  | { type: "text"; content: string }
  | { type: "tool_use"; tool_call_id: string; tool_name: string; tool_input?: Record<string, unknown> }
  | { type: "tool_result"; tool_call_id: string; content: string }
  | { type: "result"; content?: string; usage?: TokenUsage }
  | { type: "error"; content: string }
  | { type: "system"; content?: string };

type CreateSessionResponse = {
  id?: string;
  session_id?: string;
  agent_name?: string;
  status: string;
  work_dir?: string;
  model?: string;
};

// createSession creates a new session in workDir with the specified agent and sandbox mode.
export async function createSession(workDir: string, params?: CreateSessionParams): Promise<SessionInfo> {
  const agent = params?.agent ?? "cursor";
  const sandboxMode = params?.sandboxMode ?? "read-only";
  const res = await apiRequest<CreateSessionResponse>("/api/v1/sessions", {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({
      agent,
      work_dir: workDir,
      sandbox_mode: sandboxMode,
    }),
  });
  return {
    id: res.id ?? res.session_id ?? "",
    agent_name: res.agent_name ?? agent,
    status: res.status,
    work_dir: res.work_dir ?? workDir,
    model: res.model,
    sandbox_mode: sandboxMode,
  };
}

type RawHistoryMessage = {
  role: string;
  content: string;
  seq?: number;
};

// getSessionHistory fetches persisted messages for a session in workDir.
export async function getSessionHistory(id: string, workDir: string): Promise<ChatMessage[]> {
  const raw = await apiRequest<RawHistoryMessage[]>(
    `/api/v1/sessions/${encodeURIComponent(id)}/messages?work_dir=${encodeURIComponent(workDir)}`,
  );
  return raw
    .filter((m) => m.role === "user" || m.role === "assistant")
    .map((m, idx) => ({
      id: `hist-${m.seq ?? idx}`,
      role: m.role as "user" | "assistant",
      content: m.content,
    }));
}

// sendMessageStream sends a text message and streams arctic-tern SSE StreamEvents via onEvent.
export async function sendMessageStream(
  id: string,
  workDir: string,
  message: string,
  onEvent: (ev: StreamEvent) => void,
  signal: AbortSignal,
): Promise<void> {
  const resp = await fetch(
    `/api/v1/sessions/${encodeURIComponent(id)}/messages?work_dir=${encodeURIComponent(workDir)}`,
    {
      method: "POST",
      headers: {
        "Content-Type": "application/json",
        Accept: "text/event-stream",
      },
      body: JSON.stringify({
        content: [{ type: "text", text: message }],
      }),
      signal,
    },
  );

  if (!resp.ok) {
    const text = await resp.text();
    throw new ApiError(resp.status, text.trim() || `HTTP ${resp.status}`);
  }
  if (!resp.body) {
    return;
  }

  const reader = resp.body.getReader();
  const decoder = new TextDecoder();
  let buffer = "";

  try {
    while (true) {
      const { value, done } = await reader.read();
      if (done) {
        break;
      }
      buffer += decoder.decode(value, { stream: true });
      const frames = buffer.split("\n\n");
      buffer = frames.pop() ?? "";
      for (const frame of frames) {
        emitSSEFrame(frame, onEvent);
      }
    }
    if (buffer.trim()) {
      emitSSEFrame(buffer, onEvent);
    }
  } finally {
    reader.releaseLock();
  }
}

function emitSSEFrame(frame: string, onEvent: (ev: StreamEvent) => void): void {
  const dataLines = frame
    .split("\n")
    .filter((line) => line.startsWith("data:"))
    .map((line) => line.slice(5).trim());
  if (dataLines.length === 0) {
    return;
  }
  const payload = dataLines.join("\n");
  try {
    const parsed = JSON.parse(payload) as StreamEvent;
    if (parsed && typeof parsed.type === "string") {
      onEvent(parsed);
    }
  } catch {
    // Ignore malformed SSE frames.
  }
}

// cancelTurn aborts the in-flight turn without closing the session.
export async function cancelTurn(id: string): Promise<void> {
  const resp = await fetch(`/api/v1/sessions/${encodeURIComponent(id)}/cancel`, {
    method: "POST",
    headers: { "Content-Type": "application/json" },
  });
  if (!resp.ok) {
    const text = await resp.text();
    throw new ApiError(resp.status, text.trim() || `HTTP ${resp.status}`);
  }
}
