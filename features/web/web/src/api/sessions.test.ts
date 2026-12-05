import { afterEach, describe, expect, it, vi } from "vitest";
import { cancelTurn, createSession, getSessionHistory, sendMessageStream, StreamEvent } from "./sessions";

describe("api/sessions", () => {
  afterEach(() => {
    vi.unstubAllGlobals();
  });

  it("posts agent, work_dir, and sandbox_mode in createSession", async () => {
    const fetchMock = vi.fn().mockResolvedValue(
      new Response(JSON.stringify({ id: "S1", agent_name: "cursor", status: "active", work_dir: "/ws-a" }), {
        status: 201,
        headers: { "Content-Type": "application/json" },
      }),
    );
    vi.stubGlobal("fetch", fetchMock);

    const created = await createSession("/ws-a", { sandboxMode: "workspace-write" });
    expect(created.id).toBe("S1");
    expect(fetchMock).toHaveBeenCalledWith(
      "/api/v1/sessions",
      expect.objectContaining({
        method: "POST",
        body: JSON.stringify({ agent: "cursor", work_dir: "/ws-a", sandbox_mode: "workspace-write" }),
      }),
    );
  });

  it("loads session history messages", async () => {
    const fetchMock = vi.fn().mockResolvedValue(
      new Response(
        JSON.stringify([
          { role: "user", content: "hello", seq: 1 },
          { role: "assistant", content: "world", seq: 2 },
        ]),
        { status: 200, headers: { "Content-Type": "application/json" } },
      ),
    );
    vi.stubGlobal("fetch", fetchMock);

    const msgs = await getSessionHistory("S1", "/ws-a");
    expect(fetchMock).toHaveBeenCalledWith("/api/v1/sessions/S1/messages?work_dir=%2Fws-a", undefined);
    expect(msgs).toEqual([
      { id: "hist-1", role: "user", content: "hello" },
      { id: "hist-2", role: "assistant", content: "world" },
    ]);
  });

  it("parses chunked SSE stream events in order", async () => {
    const encoder = new TextEncoder();
    const stream = new ReadableStream<Uint8Array>({
      start(controller) {
        controller.enqueue(encoder.encode('data: {"type":"text","content":"Hel'));
        controller.enqueue(encoder.encode('lo"}\n\ndata: {"type":"tool_use","tool_call_id":"t1","tool_name":"read"}\n\n'));
        controller.enqueue(encoder.encode('data: {"type":"result","usage":{"input_tokens":10,"output_tokens":5}}\n\n'));
        controller.close();
      },
    });
    const fetchMock = vi.fn().mockResolvedValue(new Response(stream, { status: 200 }));
    vi.stubGlobal("fetch", fetchMock);

    const events: StreamEvent[] = [];
    const ac = new AbortController();
    await sendMessageStream("S1", "/ws-a", "hi", (ev) => events.push(ev), ac.signal);

    expect(fetchMock).toHaveBeenCalledWith(
      "/api/v1/sessions/S1/messages?work_dir=%2Fws-a",
      expect.objectContaining({
        method: "POST",
        headers: expect.objectContaining({
          Accept: "text/event-stream",
        }),
      }),
    );
    expect(events).toEqual([
      { type: "text", content: "Hello" },
      { type: "tool_use", tool_call_id: "t1", tool_name: "read" },
      { type: "result", usage: { input_tokens: 10, output_tokens: 5 } },
    ]);
  });

  it("encodes work_dir with spaces in sendMessageStream", async () => {
    const fetchMock = vi.fn().mockResolvedValue(new Response(null, { status: 200 }));
    vi.stubGlobal("fetch", fetchMock);

    const ac = new AbortController();
    await sendMessageStream("S1", "/ws a", "hi", () => {}, ac.signal);

    expect(fetchMock).toHaveBeenCalledWith(
      "/api/v1/sessions/S1/messages?work_dir=%2Fws%20a",
      expect.objectContaining({ method: "POST" }),
    );
  });

  it("calls cancel endpoint in cancelTurn", async () => {
    const fetchMock = vi.fn().mockResolvedValue(new Response(null, { status: 200 }));
    vi.stubGlobal("fetch", fetchMock);

    await expect(cancelTurn("S1")).resolves.toBeUndefined();
    expect(fetchMock).toHaveBeenCalledWith(
      "/api/v1/sessions/S1/cancel",
      expect.objectContaining({ method: "POST" }),
    );
  });
});
