import { fireEvent, render, screen, waitFor } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { ApiError, discardSession, listSessions, SessionInfo } from "./api/client";
import { disableBrowserPush, enableBrowserPush, getVapidConfig } from "./api/push";
import {
  cancelTurn,
  createSession,
  followMessageStream,
  getSessionHistory,
  sendMessageStream,
  StreamEvent,
  StreamHandlers,
} from "./api/sessions";
import { addWorkspace, listWorkspaces, removeWorkspace } from "./api/workspaces";
import { App } from "./App";

vi.mock("./api/workspaces", async (importOriginal) => {
  const actual = await importOriginal<typeof import("./api/workspaces")>();
  return {
    ...actual,
    listWorkspaces: vi.fn(),
    addWorkspace: vi.fn(),
    removeWorkspace: vi.fn(),
  };
});

vi.mock("./api/client", async (importOriginal) => {
  const actual = await importOriginal<typeof import("./api/client")>();
  return {
    ...actual,
    listSessions: vi.fn(),
    discardSession: vi.fn(),
  };
});

vi.mock("./api/sessions", async (importOriginal) => {
  const actual = await importOriginal<typeof import("./api/sessions")>();
  return {
    ...actual,
    createSession: vi.fn(),
    getSessionHistory: vi.fn(),
    sendMessageStream: vi.fn(),
    followMessageStream: vi.fn(),
    cancelTurn: vi.fn(),
  };
});

vi.mock("./api/skills", () => ({
  listSkills: vi.fn().mockResolvedValue([]),
}));

function asHandlers(handlers: ((ev: StreamEvent) => void) | StreamHandlers): StreamHandlers {
  return typeof handlers === "function" ? { onEvent: handlers } : handlers;
}

vi.mock("./api/push", async (importOriginal) => {
  const actual = await importOriginal<typeof import("./api/push")>();
  return {
    ...actual,
    getVapidConfig: vi.fn(),
    enableBrowserPush: vi.fn(),
    disableBrowserPush: vi.fn(),
  };
});

const listSessionsMock = vi.mocked(listSessions);
const discardSessionMock = vi.mocked(discardSession);
const createSessionMock = vi.mocked(createSession);
const getSessionHistoryMock = vi.mocked(getSessionHistory);
const sendMessageStreamMock = vi.mocked(sendMessageStream);
const followMessageStreamMock = vi.mocked(followMessageStream);
const cancelTurnMock = vi.mocked(cancelTurn);
const listWorkspacesMock = vi.mocked(listWorkspaces);
const addWorkspaceMock = vi.mocked(addWorkspace);
const removeWorkspaceMock = vi.mocked(removeWorkspace);
const getVapidConfigMock = vi.mocked(getVapidConfig);
const enableBrowserPushMock = vi.mocked(enableBrowserPush);
const disableBrowserPushMock = vi.mocked(disableBrowserPush);

function deferred<T>() {
  let resolve!: (val: T) => void;
  let reject!: (err: unknown) => void;
  const promise = new Promise<T>((res, rej) => {
    resolve = res;
    reject = rej;
  });
  return { promise, resolve, reject };
}

describe("App", () => {
  beforeEach(() => {
    vi.resetAllMocks();
    listWorkspacesMock.mockResolvedValue([]);
    listSessionsMock.mockResolvedValue([]);
    getSessionHistoryMock.mockResolvedValue([]);
    // Idle sessions have no active turn; open-path follow ends quietly with 409.
    followMessageStreamMock.mockRejectedValue(new ApiError(409, "no active turn"));
    getVapidConfigMock.mockResolvedValue({ enabled: false });
    window.history.replaceState({}, "", "/");
  });

  afterEach(() => {
    window.history.replaceState({}, "", "/");
  });

  it("switches workspaces and lists only the target workspace sessions", async () => {
    listSessionsMock.mockResolvedValueOnce([
      { id: "SB", agent_name: "cursor", status: "active", work_dir: "/ws-b" },
    ]);

    render(<App />);
    fireEvent.change(screen.getByLabelText("ワークスペース"), { target: { value: "/ws-b" } });
    fireEvent.click(screen.getByRole("button", { name: "切替" }));

    expect(await screen.findByText(/SB/)).toBeInTheDocument();
    expect(listSessionsMock).toHaveBeenCalledWith("/ws-b");
  });

  it("discards a session and reloads the session list", async () => {
    listSessionsMock
      .mockResolvedValueOnce([{ id: "S1", agent_name: "cursor", status: "active", work_dir: "/ws-a" }])
      .mockResolvedValueOnce([]);
    discardSessionMock.mockResolvedValueOnce(undefined);

    render(<App />);
    fireEvent.change(screen.getByLabelText("ワークスペース"), { target: { value: "/ws-a" } });
    fireEvent.click(screen.getByRole("button", { name: "切替" }));
    expect(await screen.findByText(/S1/)).toBeInTheDocument();

    fireEvent.click(screen.getByRole("button", { name: "破棄 S1" }));
    await waitFor(() => {
      expect(screen.queryByText(/S1/)).not.toBeInTheDocument();
    });
    expect(discardSessionMock).toHaveBeenCalledWith("S1", "/ws-a");
    expect(listSessionsMock).toHaveBeenCalledTimes(2);
  });

  it("clears previous workspace rows immediately on switch", async () => {
    const wsBDeferred = deferred<SessionInfo[]>();
    listSessionsMock
      .mockResolvedValueOnce([{ id: "SA", agent_name: "cursor", status: "active", work_dir: "/ws-a" }])
      .mockReturnValueOnce(wsBDeferred.promise);

    render(<App />);
    fireEvent.change(screen.getByLabelText("ワークスペース"), { target: { value: "/ws-a" } });
    fireEvent.click(screen.getByRole("button", { name: "切替" }));
    expect(await screen.findByText(/SA/)).toBeInTheDocument();

    fireEvent.change(screen.getByLabelText("ワークスペース"), { target: { value: "/ws-b" } });
    fireEvent.click(screen.getByRole("button", { name: "切替" }));
    expect(screen.queryByText(/SA/)).not.toBeInTheDocument();

    wsBDeferred.resolve([{ id: "SB", agent_name: "cursor", status: "active", work_dir: "/ws-b" }]);
    expect(await screen.findByText(/SB/)).toBeInTheDocument();
  });

  it("discards stale responses from an earlier workspace", async () => {
    const wsADeferred = deferred<SessionInfo[]>();
    listSessionsMock
      .mockReturnValueOnce(wsADeferred.promise)
      .mockResolvedValueOnce([{ id: "SB", agent_name: "cursor", status: "active", work_dir: "/ws-b" }]);

    render(<App />);
    fireEvent.change(screen.getByLabelText("ワークスペース"), { target: { value: "/ws-a" } });
    fireEvent.click(screen.getByRole("button", { name: "切替" }));

    fireEvent.change(screen.getByLabelText("ワークスペース"), { target: { value: "/ws-b" } });
    fireEvent.click(screen.getByRole("button", { name: "切替" }));
    expect(await screen.findByText(/SB/)).toBeInTheDocument();

    wsADeferred.resolve([{ id: "SA", agent_name: "cursor", status: "active", work_dir: "/ws-a" }]);
    await waitFor(() => {
      expect(screen.queryByText(/SA/)).not.toBeInTheDocument();
    });
  });

  it("rejects relative workspace paths without calling API", async () => {
    render(<App />);
    fireEvent.change(screen.getByLabelText("ワークスペース"), { target: { value: "ws-a" } });
    fireEvent.click(screen.getByRole("button", { name: "切替" }));

    expect(await screen.findByRole("alert")).toBeInTheDocument();
    expect(listSessionsMock).not.toHaveBeenCalled();
  });

  it("shows error alert on API 503", async () => {
    listSessionsMock.mockRejectedValueOnce(new ApiError(503, "agentd unavailable"));

    render(<App />);
    fireEvent.change(screen.getByLabelText("ワークスペース"), { target: { value: "/ws-a" } });
    fireEvent.click(screen.getByRole("button", { name: "切替" }));

    expect(await screen.findByRole("alert")).toHaveTextContent("agentd unavailable");
  });

  it("shows login form on API 401", async () => {
    listSessionsMock.mockRejectedValueOnce(new ApiError(401, "unauthorized"));

    render(<App />);
    fireEvent.change(screen.getByLabelText("ワークスペース"), { target: { value: "/ws-a" } });
    fireEvent.click(screen.getByRole("button", { name: "切替" }));

    expect(await screen.findByLabelText("トークン")).toBeInTheDocument();
  });

  it("creates a new session, streams response, and aborts stream on workspace switch", async () => {
    const newSess: SessionInfo = { id: "S-NEW", agent_name: "cursor", status: "active", work_dir: "/ws-a" };
    listSessionsMock
      .mockResolvedValueOnce([])
      .mockResolvedValueOnce([newSess])
      .mockResolvedValueOnce([]);
    createSessionMock.mockResolvedValueOnce(newSess);
    getSessionHistoryMock.mockResolvedValueOnce([]);

    let capturedSignal: AbortSignal | undefined;
    const streamHold = deferred<void>();
    sendMessageStreamMock.mockImplementationOnce(async (_id, _wd, _msg, handlers, signal) => {
      capturedSignal = signal;
      asHandlers(handlers).onEvent({ type: "text", content: "応答中..." });
      await streamHold.promise;
    });
    cancelTurnMock.mockResolvedValueOnce(undefined);

    render(<App />);
    fireEvent.change(screen.getByLabelText("ワークスペース"), { target: { value: "/ws-a" } });
    fireEvent.click(screen.getByRole("button", { name: "切替" }));
    expect(await screen.findByTestId("create-session-btn")).toBeInTheDocument();

    fireEvent.change(screen.getByTestId("sandbox-mode-select"), { target: { value: "workspace-write" } });
    fireEvent.click(screen.getByTestId("create-session-btn"));
    expect(await screen.findByText("セッション: S-NEW")).toBeInTheDocument();
    expect(createSessionMock).toHaveBeenCalledWith("/ws-a", { sandboxMode: "workspace-write" });

    fireEvent.change(screen.getByTestId("chat-input"), { target: { value: "テスト" } });
    fireEvent.click(screen.getByTestId("chat-send"));
    expect(await screen.findByText("応答中...")).toBeInTheDocument();

    // Switch workspace while streaming: signal must be aborted and chat cleared.
    fireEvent.change(screen.getByLabelText("ワークスペース"), { target: { value: "/ws-b" } });
    fireEvent.click(screen.getByRole("button", { name: "切替" }));

    await waitFor(() => {
      expect(capturedSignal?.aborted).toBe(true);
      expect(screen.queryByText("応答中...")).not.toBeInTheDocument();
    });
    streamHold.resolve();
  });

  it("loads, selects, adds, and removes registered workspaces", async () => {
    listWorkspacesMock.mockResolvedValueOnce([{ name: "proj-a", path: "/ws-a" }]);
    listSessionsMock.mockResolvedValueOnce([
      { id: "SA", agent_name: "cursor", status: "active", work_dir: "/ws-a" },
    ]);
    addWorkspaceMock.mockResolvedValueOnce({ name: "proj-b", path: "/ws-b" });
    removeWorkspaceMock.mockResolvedValueOnce(undefined);

    render(<App />);
    const selectBtn = await screen.findByTestId("ws-select-proj-a");
    fireEvent.click(selectBtn);
    expect(await screen.findByText(/SA/)).toBeInTheDocument();

    fireEvent.change(screen.getByLabelText("ワークスペース名"), { target: { value: "proj-b" } });
    fireEvent.change(screen.getByLabelText("ワークスペースパス"), { target: { value: "/ws-b" } });
    fireEvent.click(screen.getByRole("button", { name: "追加" }));
    expect(await screen.findByTestId("ws-select-proj-b")).toBeInTheDocument();

    fireEvent.click(screen.getByRole("button", { name: "解除 proj-a" }));
    await waitFor(() => {
      expect(screen.queryByTestId("ws-select-proj-a")).not.toBeInTheDocument();
    });
  });

  it("shows push toggle only when VAPID is enabled and toggles subscription", async () => {
    getVapidConfigMock.mockResolvedValue({ enabled: true, public_key: "pk" });
    enableBrowserPushMock.mockResolvedValue({
      endpoint: "https://push.example/1",
      keys: { p256dh: "p", auth: "a" },
    });
    disableBrowserPushMock.mockResolvedValue(undefined);

    render(<App />);
    const toggle = await screen.findByTestId("push-toggle-btn");
    expect(toggle).toHaveTextContent("通知をオン");

    fireEvent.click(toggle);
    await waitFor(() => {
      expect(enableBrowserPushMock).toHaveBeenCalledWith("pk");
      expect(screen.getByTestId("push-toggle-btn")).toHaveTextContent("通知をオフ");
    });

    fireEvent.click(screen.getByTestId("push-toggle-btn"));
    await waitFor(() => {
      expect(disableBrowserPushMock).toHaveBeenCalled();
      expect(screen.getByTestId("push-toggle-btn")).toHaveTextContent("通知をオン");
    });
  });

  it("hides push toggle when VAPID is disabled", async () => {
    render(<App />);
    await waitFor(() => {
      expect(getVapidConfigMock).toHaveBeenCalled();
    });
    expect(screen.queryByTestId("push-toggle-btn")).not.toBeInTheDocument();
  });

  it("opens workspace and session from launch params", async () => {
    window.history.replaceState({}, "", "/?work_dir=%2Fws-a&session=S1");
    listWorkspacesMock.mockResolvedValue([{ name: "proj-a", path: "/ws-a" }]);
    listSessionsMock.mockResolvedValue([
      { id: "S1", agent_name: "cursor", status: "active", work_dir: "/ws-a" },
    ]);
    getSessionHistoryMock.mockResolvedValue([
      { id: "hist-1", role: "user", content: "hello from history" },
    ]);
    followMessageStreamMock.mockRejectedValueOnce(new ApiError(409, "no active turn"));

    render(<App />);

    expect(await screen.findByText("hello from history")).toBeInTheDocument();
    expect(screen.getByTestId("chat-messages")).toBeInTheDocument();
    expect(listSessionsMock).toHaveBeenCalledWith("/ws-a");
    expect(getSessionHistoryMock).toHaveBeenCalledWith("S1", "/ws-a");
    await waitFor(() => {
      expect(followMessageStreamMock).toHaveBeenCalledWith(
        "S1",
        "/ws-a",
        null,
        expect.anything(),
        expect.any(AbortSignal),
      );
    });
    await waitFor(() => {
      expect(window.location.search).toBe("");
    });
  });

  it("follows an active turn after selecting a session from the list", async () => {
    const sess: SessionInfo = { id: "S1", agent_name: "cursor", status: "active", work_dir: "/ws-a" };
    listSessionsMock.mockResolvedValueOnce([sess]);
    getSessionHistoryMock.mockResolvedValueOnce([
      { id: "hist-1", role: "user", content: "prior" },
      { id: "hist-2", role: "assistant", content: "partial " },
    ]);
    followMessageStreamMock.mockImplementationOnce(async (_id, _wd, from, handlers) => {
      expect(from).toBeNull();
      asHandlers(handlers).onEvent({ type: "text", content: "more" });
      asHandlers(handlers).onEvent({
        type: "result",
        usage: { input_tokens: 40000, cached_input_tokens: 40000, output_tokens: 1 },
      });
    });

    render(<App />);
    fireEvent.change(screen.getByLabelText("ワークスペース"), { target: { value: "/ws-a" } });
    fireEvent.click(screen.getByRole("button", { name: "切替" }));
    fireEvent.click(await screen.findByRole("button", { name: /^S1 \(/ }));

    expect(await screen.findByText("partial more")).toBeInTheDocument();
    expect(screen.getByTestId("chat-context-usage")).toHaveTextContent("40%");
    expect(screen.queryByTestId("chat-cancel")).not.toBeInTheDocument();
    expect(followMessageStreamMock).toHaveBeenCalledWith(
      "S1",
      "/ws-a",
      null,
      expect.anything(),
      expect.any(AbortSignal),
    );
  });

  it("stays quiet when open-path follow returns 409", async () => {
    const sess: SessionInfo = { id: "S1", agent_name: "cursor", status: "active", work_dir: "/ws-a" };
    listSessionsMock.mockResolvedValueOnce([sess]);
    getSessionHistoryMock.mockResolvedValueOnce([
      { id: "hist-1", role: "user", content: "only history" },
    ]);
    followMessageStreamMock.mockRejectedValueOnce(new ApiError(409, "no active turn"));

    render(<App />);
    fireEvent.change(screen.getByLabelText("ワークスペース"), { target: { value: "/ws-a" } });
    fireEvent.click(screen.getByRole("button", { name: "切替" }));
    fireEvent.click(await screen.findByRole("button", { name: /^S1 \(/ }));

    expect(await screen.findByText("only history")).toBeInTheDocument();
    await waitFor(() => {
      expect(followMessageStreamMock).toHaveBeenCalled();
    });
    expect(screen.queryByRole("alert")).not.toBeInTheDocument();
    expect(screen.queryByTestId("chat-cancel")).not.toBeInTheDocument();
    expect(screen.queryByText(/ストリームを再接続できませんでした/)).not.toBeInTheDocument();
  });

  it("ignores session-only launch params without work_dir", async () => {
    window.history.replaceState({}, "", "/?session=S1");
    listWorkspacesMock.mockResolvedValueOnce([{ name: "proj-a", path: "/ws-a" }]);

    render(<App />);

    expect(await screen.findByLabelText("ワークスペース")).toBeInTheDocument();
    await waitFor(() => {
      expect(listWorkspacesMock).toHaveBeenCalled();
    });
    expect(listSessionsMock).not.toHaveBeenCalled();
    expect(screen.queryByTestId("chat-messages")).not.toBeInTheDocument();
  });

  it("opens workspace but not chat when launch session is unknown", async () => {
    window.history.replaceState({}, "", "/?work_dir=%2Fws-a&session=missing");
    listWorkspacesMock.mockResolvedValueOnce([{ name: "proj-a", path: "/ws-a" }]);
    listSessionsMock.mockResolvedValueOnce([
      { id: "S1", agent_name: "cursor", status: "active", work_dir: "/ws-a" },
    ]);

    render(<App />);

    expect(await screen.findByText(/S1/)).toBeInTheDocument();
    expect(screen.queryByTestId("chat-messages")).not.toBeInTheDocument();
    expect(getSessionHistoryMock).not.toHaveBeenCalled();
  });

  it("attaches approximate context usage on result events", async () => {
    const sess: SessionInfo = { id: "S1", agent_name: "cursor", status: "active", work_dir: "/ws-a" };
    listSessionsMock.mockResolvedValueOnce([sess]);
    getSessionHistoryMock.mockResolvedValueOnce([]);
    sendMessageStreamMock.mockImplementationOnce(async (_id, _wd, _msg, handlers) => {
      const h = asHandlers(handlers);
      h.onEvent({ type: "text", content: "done" });
      h.onEvent({
        type: "result",
        usage: { input_tokens: 50000, cached_input_tokens: 50000, output_tokens: 1 },
      });
    });

    render(<App />);
    fireEvent.change(screen.getByLabelText("ワークスペース"), { target: { value: "/ws-a" } });
    fireEvent.click(screen.getByRole("button", { name: "切替" }));
    fireEvent.click(await screen.findByRole("button", { name: /^S1 \(/ }));
    expect(await screen.findByTestId("chat-input")).toBeInTheDocument();

    fireEvent.change(screen.getByTestId("chat-input"), { target: { value: "hi" } });
    fireEvent.click(screen.getByTestId("chat-send"));

    expect(await screen.findByTestId("chat-context-usage")).toHaveTextContent("概算 context:");
    expect(screen.getByTestId("chat-context-usage")).toHaveTextContent("50%");
    expect(screen.getByTestId("chat-usage")).toHaveTextContent("概算 50%");
  });

  it("does not derive context percent from session-level billing sums", async () => {
    const sess: SessionInfo = {
      id: "S1",
      agent_name: "cursor",
      status: "active",
      work_dir: "/ws-a",
      usage: {
        input_tokens: 509425,
        cached_input_tokens: 9632640,
        output_tokens: 9,
        source: "derived_session_sum",
      },
    };
    listSessionsMock.mockResolvedValueOnce([sess]);
    getSessionHistoryMock.mockResolvedValueOnce([
      { id: "hist-1", role: "user", content: "hi" },
      { id: "hist-2", role: "assistant", content: "hello" },
    ]);

    render(<App />);
    fireEvent.change(screen.getByLabelText("ワークスペース"), { target: { value: "/ws-a" } });
    fireEvent.click(screen.getByRole("button", { name: "切替" }));
    fireEvent.click(await screen.findByRole("button", { name: /^S1 \(/ }));

    expect(await screen.findByText("hello")).toBeInTheDocument();
    expect(screen.getByTestId("chat-usage")).toHaveTextContent("in=509425");
    expect(screen.getByTestId("chat-usage")).not.toHaveTextContent("概算");
    expect(screen.queryByTestId("chat-context-usage")).not.toBeInTheDocument();
  });

  it("reconnects via follow after an unexpected stream disconnect", async () => {
    const sess: SessionInfo = { id: "S1", agent_name: "cursor", status: "active", work_dir: "/ws-a" };
    listSessionsMock.mockResolvedValueOnce([sess]);
    getSessionHistoryMock.mockResolvedValueOnce([]);
    sendMessageStreamMock.mockRejectedValueOnce(new TypeError("network down"));
    followMessageStreamMock
      .mockRejectedValueOnce(new ApiError(409, "no active turn"))
      .mockImplementationOnce(async (_id, _wd, from, handlers) => {
        expect(from).toBeNull();
        asHandlers(handlers).onEvent({ type: "text", content: "recovered" });
        asHandlers(handlers).onEvent({ type: "result", usage: { input_tokens: 1, output_tokens: 1 } });
      });

    render(<App />);
    fireEvent.change(screen.getByLabelText("ワークスペース"), { target: { value: "/ws-a" } });
    fireEvent.click(screen.getByRole("button", { name: "切替" }));
    fireEvent.click(await screen.findByRole("button", { name: /^S1 \(/ }));
    fireEvent.change(await screen.findByTestId("chat-input"), { target: { value: "hi" } });
    fireEvent.click(screen.getByTestId("chat-send"));

    expect(await screen.findByText("recovered", {}, { timeout: 2000 })).toBeInTheDocument();
    expect(followMessageStreamMock).toHaveBeenCalled();
  });

  it("does not follow after an explicit cancel abort", async () => {
    const sess: SessionInfo = { id: "S1", agent_name: "cursor", status: "active", work_dir: "/ws-a" };
    listSessionsMock.mockResolvedValueOnce([sess]);
    getSessionHistoryMock.mockResolvedValueOnce([]);
    const streamHold = deferred<void>();
    sendMessageStreamMock.mockImplementationOnce(async (_id, _wd, _msg, _handlers, signal) => {
      await streamHold.promise;
      if (signal.aborted) {
        throw new DOMException("Aborted", "AbortError");
      }
    });
    cancelTurnMock.mockResolvedValueOnce(undefined);

    render(<App />);
    fireEvent.change(screen.getByLabelText("ワークスペース"), { target: { value: "/ws-a" } });
    fireEvent.click(screen.getByRole("button", { name: "切替" }));
    fireEvent.click(await screen.findByRole("button", { name: /^S1 \(/ }));
    await waitFor(() => {
      expect(followMessageStreamMock).toHaveBeenCalledTimes(1);
    });
    const followCallsAfterOpen = followMessageStreamMock.mock.calls.length;
    fireEvent.change(await screen.findByTestId("chat-input"), { target: { value: "hi" } });
    fireEvent.click(screen.getByTestId("chat-send"));
    expect(await screen.findByTestId("chat-cancel")).toBeInTheDocument();
    fireEvent.click(screen.getByTestId("chat-cancel"));
    streamHold.resolve();

    await waitFor(() => {
      expect(cancelTurnMock).toHaveBeenCalledWith("S1");
    });
    expect(followMessageStreamMock.mock.calls.length).toBe(followCallsAfterOpen);
  });

  it("does not auto-load unregistered work_dir from launch params", async () => {
    window.history.replaceState({}, "", "/?work_dir=%2Fws-unknown&session=S1");
    listWorkspacesMock.mockResolvedValueOnce([{ name: "proj-a", path: "/ws-a" }]);

    render(<App />);

    expect(await screen.findByTestId("launch-error")).toHaveTextContent("未登録のワークスペースです");
    expect(listSessionsMock).not.toHaveBeenCalled();
    expect(screen.queryByTestId("chat-messages")).not.toBeInTheDocument();
  });
});
