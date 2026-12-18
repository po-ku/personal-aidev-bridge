import { act, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { listAgents } from "./api/agents";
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
import { getMarkdown, listMarkdownFiles } from "./api/markdown";
import { addWorkspace, listWorkspaces, removeWorkspace } from "./api/workspaces";
import { App } from "./App";
import { hasPushSubscription, isStandalone } from "./pushEnv";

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

vi.mock("./api/agents", () => ({
  listAgents: vi.fn(),
}));

vi.mock("./api/skills", () => ({
  listSkills: vi.fn().mockResolvedValue([]),
}));

vi.mock("./api/markdown", () => ({
  listMarkdownFiles: vi.fn(),
  getMarkdown: vi.fn(),
}));

vi.mock("mermaid", () => ({
  default: { initialize: vi.fn(), render: vi.fn() },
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

vi.mock("./pushEnv", () => ({
  isStandalone: vi.fn(() => false),
  hasPushSubscription: vi.fn(async () => false),
}));

const listMarkdownFilesMock = vi.mocked(listMarkdownFiles);
const getMarkdownMock = vi.mocked(getMarkdown);
const listAgentsMock = vi.mocked(listAgents);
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
const isStandaloneMock = vi.mocked(isStandalone);
const hasPushSubscriptionMock = vi.mocked(hasPushSubscription);

function deferred<T>() {
  let resolve!: (val: T) => void;
  let reject!: (err: unknown) => void;
  const promise = new Promise<T>((res, rej) => {
    resolve = res;
    reject = rej;
  });
  return { promise, resolve, reject };
}

function openNavMenu() {
  const toggle = screen.getByTestId("nav-menu-toggle");
  if (toggle.getAttribute("aria-expanded") !== "true") {
    fireEvent.click(toggle);
  }
  expect(screen.getByTestId("nav-menu")).not.toHaveAttribute("hidden");
}

function closeNavMenu() {
  const toggle = screen.getByTestId("nav-menu-toggle");
  if (toggle.getAttribute("aria-expanded") === "true") {
    fireEvent.click(toggle);
  }
  expect(screen.getByTestId("nav-menu")).toHaveAttribute("hidden");
}

/** Open menu and switch workspace; menu stays open so follow-up menu actions can proceed. */
async function switchWorkspace(path: string) {
  openNavMenu();
  fireEvent.change(screen.getByLabelText("ワークスペース"), { target: { value: path } });
  fireEvent.click(screen.getByRole("button", { name: "切替" }));
  await waitFor(() => {
    expect(listSessionsMock).toHaveBeenCalledWith(path);
  });
  expect(screen.getByTestId("nav-menu-toggle")).toHaveAttribute("aria-expanded", "true");
}

describe("App", () => {
  beforeEach(() => {
    vi.resetAllMocks();
    localStorage.clear();
    isStandaloneMock.mockReturnValue(false);
    hasPushSubscriptionMock.mockResolvedValue(false);
    listWorkspacesMock.mockResolvedValue([]);
    listAgentsMock.mockResolvedValue(["cursor"]);
    listSessionsMock.mockResolvedValue([]);
    getSessionHistoryMock.mockResolvedValue([]);
    // Idle sessions have no active turn; open-path follow ends quietly with 409.
    followMessageStreamMock.mockRejectedValue(new ApiError(409, "no active turn"));
    getVapidConfigMock.mockResolvedValue({ enabled: false });
    listMarkdownFilesMock.mockResolvedValue({ files: [], truncated: false });
    getMarkdownMock.mockResolvedValue({ path: "x.md", content: "", size: 0, mod_time: "2026-01-01T00:00:00Z" });
    window.history.replaceState({}, "", "/");
  });

  afterEach(() => {
    window.history.replaceState({}, "", "/");
  });

  it("starts with nav menu closed and jump-bottom pointing at page-bottom", () => {
    render(<App />);
    expect(screen.getByTestId("nav-menu-toggle")).toHaveAttribute("aria-expanded", "false");
    expect(screen.getByTestId("nav-menu")).toHaveAttribute("hidden");
    const jump = screen.getByTestId("jump-bottom");
    expect(jump).toHaveTextContent("一番下へ");
    expect(jump).toHaveAttribute("href", "#page-bottom");
    expect(document.getElementById("page-bottom")).not.toBeNull();
  });

  it("toggles nav menu open and closed", () => {
    render(<App />);
    openNavMenu();
    expect(screen.getByTestId("nav-menu-toggle")).toHaveAttribute("aria-expanded", "true");
    expect(screen.getByLabelText("ワークスペース")).toBeInTheDocument();
    closeNavMenu();
    expect(screen.getByTestId("nav-menu-toggle")).toHaveAttribute("aria-expanded", "false");
  });

  it("closes nav menu on Escape", () => {
    render(<App />);
    openNavMenu();
    fireEvent.keyDown(window, { key: "Escape" });
    expect(screen.getByTestId("nav-menu-toggle")).toHaveAttribute("aria-expanded", "false");
    expect(screen.getByTestId("nav-menu")).toHaveAttribute("hidden");
  });

  it("keeps nav menu open after a successful workspace switch", async () => {
    listSessionsMock.mockResolvedValueOnce([]);
    render(<App />);
    openNavMenu();
    fireEvent.change(screen.getByLabelText("ワークスペース"), { target: { value: "/ws-a" } });
    fireEvent.click(screen.getByRole("button", { name: "切替" }));
    await waitFor(() => {
      expect(listSessionsMock).toHaveBeenCalledWith("/ws-a");
    });
    expect(screen.getByTestId("nav-menu-toggle")).toHaveAttribute("aria-expanded", "true");
    expect(screen.getByTestId("nav-menu")).not.toHaveAttribute("hidden");
  });

  it("switches workspaces and lists only the target workspace sessions", async () => {
    listSessionsMock.mockResolvedValueOnce([
      { id: "SB", agent_name: "cursor", status: "active", work_dir: "/ws-b" },
    ]);

    render(<App />);
    await switchWorkspace("/ws-b");
    expect(await screen.findByRole("button", { name: /^1\. SB \(/ })).toBeInTheDocument();
    expect(listSessionsMock).toHaveBeenCalledWith("/ws-b");
  });

  it("discards a session and reloads the session list", async () => {
    listSessionsMock
      .mockResolvedValueOnce([{ id: "S1", agent_name: "cursor", status: "active", work_dir: "/ws-a" }])
      .mockResolvedValueOnce([]);
    discardSessionMock.mockResolvedValueOnce(undefined);

    render(<App />);
    await switchWorkspace("/ws-a");
    expect(await screen.findByRole("button", { name: /^1\. S1 \(/ })).toBeInTheDocument();

    fireEvent.click(screen.getByRole("button", { name: "破棄 S1" }));
    await waitFor(() => {
      expect(screen.queryByRole("button", { name: /^1\. S1 \(/ })).not.toBeInTheDocument();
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
    await switchWorkspace("/ws-a");
    expect(await screen.findByRole("button", { name: /^1\. SA \(/ })).toBeInTheDocument();

    fireEvent.change(screen.getByLabelText("ワークスペース"), { target: { value: "/ws-b" } });
    fireEvent.click(screen.getByRole("button", { name: "切替" }));
    expect(screen.queryByRole("button", { name: /^1\. SA \(/ })).not.toBeInTheDocument();

    wsBDeferred.resolve([{ id: "SB", agent_name: "cursor", status: "active", work_dir: "/ws-b" }]);
    expect(await screen.findByRole("button", { name: /^1\. SB \(/ })).toBeInTheDocument();
    expect(screen.getByTestId("nav-menu-toggle")).toHaveAttribute("aria-expanded", "true");
  });

  it("discards stale responses from an earlier workspace", async () => {
    const wsADeferred = deferred<SessionInfo[]>();
    listSessionsMock
      .mockReturnValueOnce(wsADeferred.promise)
      .mockResolvedValueOnce([{ id: "SB", agent_name: "cursor", status: "active", work_dir: "/ws-b" }]);

    render(<App />);
    openNavMenu();
    fireEvent.change(screen.getByLabelText("ワークスペース"), { target: { value: "/ws-a" } });
    fireEvent.click(screen.getByRole("button", { name: "切替" }));
    // Still loading ws-a; switch to ws-b before ws-a resolves.
    fireEvent.change(screen.getByLabelText("ワークスペース"), { target: { value: "/ws-b" } });
    fireEvent.click(screen.getByRole("button", { name: "切替" }));
    expect(await screen.findByRole("button", { name: /^1\. SB \(/ })).toBeInTheDocument();
    expect(screen.getByTestId("nav-menu-toggle")).toHaveAttribute("aria-expanded", "true");

    wsADeferred.resolve([{ id: "SA", agent_name: "cursor", status: "active", work_dir: "/ws-a" }]);
    await waitFor(() => {
      expect(screen.queryByRole("button", { name: /^1\. SA \(/ })).not.toBeInTheDocument();
    });
  });

  it("rejects relative workspace paths without calling API", async () => {
    render(<App />);
    openNavMenu();
    fireEvent.change(screen.getByLabelText("ワークスペース"), { target: { value: "ws-a" } });
    fireEvent.click(screen.getByRole("button", { name: "切替" }));

    expect(await screen.findByRole("alert")).toBeInTheDocument();
    expect(listSessionsMock).not.toHaveBeenCalled();
    expect(screen.getByTestId("nav-menu-toggle")).toHaveAttribute("aria-expanded", "true");
  });

  it("shows error alert on API 503", async () => {
    listSessionsMock.mockRejectedValueOnce(new ApiError(503, "agentd unavailable"));

    render(<App />);
    openNavMenu();
    fireEvent.change(screen.getByLabelText("ワークスペース"), { target: { value: "/ws-a" } });
    fireEvent.click(screen.getByRole("button", { name: "切替" }));
    expect(await screen.findByRole("alert")).toHaveTextContent("agentd unavailable");
  });

  it("shows login form on API 401", async () => {
    listSessionsMock.mockRejectedValueOnce(new ApiError(401, "unauthorized"));

    render(<App />);
    openNavMenu();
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
    await switchWorkspace("/ws-a");
    expect(await screen.findByTestId("create-session-btn")).toBeInTheDocument();

    expect(screen.getByTestId("sandbox-mode-select")).toHaveValue("workspace-write");
    expect(screen.getByTestId("agent-select")).toHaveValue("cursor");
    fireEvent.click(screen.getByTestId("create-session-btn"));
    expect(await screen.findByText("セッション: S-NEW")).toBeInTheDocument();
    expect(createSessionMock).toHaveBeenCalledWith("/ws-a", {
      sandboxMode: "workspace-write",
      agent: "cursor",
    });

    fireEvent.change(screen.getByTestId("chat-input"), { target: { value: "テスト" } });
    fireEvent.click(screen.getByTestId("chat-send"));
    expect(await screen.findByText("応答中...")).toBeInTheDocument();

    openNavMenu();
    expect(screen.getByTestId("chat-cancel")).toBeInTheDocument();
    closeNavMenu();
    expect(screen.getByTestId("chat-cancel")).toBeInTheDocument();

    // Switch workspace while streaming: signal must be aborted and chat cleared.
    await switchWorkspace("/ws-b");

    await waitFor(() => {
      expect(capturedSignal?.aborted).toBe(true);
      expect(screen.queryByText("応答中...")).not.toBeInTheDocument();
    });
    streamHold.resolve();
  });

  it("keeps composer input across nav menu open and close", async () => {
    const sess: SessionInfo = { id: "S1", agent_name: "cursor", status: "active", work_dir: "/ws-a" };
    listSessionsMock.mockResolvedValueOnce([sess]);
    getSessionHistoryMock.mockResolvedValueOnce([]);

    render(<App />);
    await switchWorkspace("/ws-a");
    fireEvent.click(await screen.findByRole("button", { name: /^1\. S1 \(/ }));
    expect(await screen.findByTestId("chat-input")).toBeInTheDocument();
    expect(screen.getByTestId("jump-bottom")).toHaveAttribute("href", "#chat-composer");
    expect(document.getElementById("chat-composer")).not.toBeNull();

    fireEvent.change(screen.getByTestId("chat-input"), { target: { value: "下書き" } });
    openNavMenu();
    closeNavMenu();
    expect(screen.getByTestId("chat-input")).toHaveValue("下書き");
    expect(screen.getByTestId("chat-messages")).toBeInTheDocument();
  });

  it("loads, selects, adds, and removes registered workspaces", async () => {
    listWorkspacesMock.mockResolvedValueOnce([{ name: "proj-a", path: "/ws-a" }]);
    listSessionsMock.mockResolvedValueOnce([
      { id: "SA", agent_name: "cursor", status: "active", work_dir: "/ws-a" },
    ]);
    addWorkspaceMock.mockResolvedValueOnce({ name: "proj-b", path: "/ws-b" });
    removeWorkspaceMock.mockResolvedValueOnce(undefined);

    render(<App />);
    openNavMenu();
    const selectBtn = await screen.findByTestId("ws-select-proj-a");
    fireEvent.click(selectBtn);
    await waitFor(() => {
      expect(listSessionsMock).toHaveBeenCalledWith("/ws-a");
    });
    expect(screen.getByTestId("nav-menu-toggle")).toHaveAttribute("aria-expanded", "true");
    expect(await screen.findByRole("button", { name: /^1\. SA \(/ })).toBeInTheDocument();

    fireEvent.change(screen.getByLabelText("ワークスペース名"), { target: { value: "proj-b" } });
    fireEvent.change(screen.getByLabelText("ワークスペースパス"), { target: { value: "/ws-b" } });
    fireEvent.click(screen.getByRole("button", { name: "追加" }));
    expect(await screen.findByTestId("ws-select-proj-b")).toBeInTheDocument();

    fireEvent.click(screen.getByRole("button", { name: "解除 proj-a" }));
    await waitFor(() => {
      expect(screen.queryByTestId("ws-select-proj-a")).not.toBeInTheDocument();
    });
  });

  it("rejects push enable outside standalone and keeps label on", async () => {
    getVapidConfigMock.mockResolvedValue({ enabled: true, public_key: "pk" });
    isStandaloneMock.mockReturnValue(false);

    render(<App />);
    openNavMenu();
    const toggle = await screen.findByTestId("push-toggle-btn");
    expect(toggle).toHaveTextContent("通知をオン");
    fireEvent.click(toggle);
    expect(await screen.findByRole("alert")).toHaveTextContent(/ホーム画面のアプリ/);
    expect(enableBrowserPushMock).not.toHaveBeenCalled();
    expect(screen.getByTestId("push-toggle-btn")).toHaveTextContent("通知をオン");
  });

  it("enables push in standalone and confirms before disable", async () => {
    getVapidConfigMock.mockResolvedValue({ enabled: true, public_key: "pk" });
    isStandaloneMock.mockReturnValue(true);
    enableBrowserPushMock.mockResolvedValue({
      endpoint: "https://push.example/1",
      keys: { p256dh: "p", auth: "a" },
    });
    disableBrowserPushMock.mockResolvedValue(undefined);
    const confirmMock = vi.spyOn(window, "confirm").mockReturnValue(true);

    render(<App />);
    openNavMenu();
    const toggle = await screen.findByTestId("push-toggle-btn");
    expect(toggle).toHaveTextContent("通知をオン");

    fireEvent.click(toggle);
    await waitFor(() => {
      expect(enableBrowserPushMock).toHaveBeenCalledWith("pk");
      expect(screen.getByTestId("push-toggle-btn")).toHaveTextContent("通知をオフ");
    });

    fireEvent.click(screen.getByTestId("push-toggle-btn"));
    await waitFor(() => {
      expect(confirmMock).toHaveBeenCalled();
      expect(disableBrowserPushMock).toHaveBeenCalled();
      expect(screen.getByTestId("push-toggle-btn")).toHaveTextContent("通知をオン");
    });
    confirmMock.mockRestore();
  });

  it("keeps subscription when push-off confirm is cancelled", async () => {
    getVapidConfigMock.mockResolvedValue({ enabled: true, public_key: "pk" });
    isStandaloneMock.mockReturnValue(true);
    hasPushSubscriptionMock.mockResolvedValue(true);
    const confirmMock = vi.spyOn(window, "confirm").mockReturnValue(false);

    render(<App />);
    openNavMenu();
    expect(await screen.findByTestId("push-toggle-btn")).toHaveTextContent("通知をオフ");
    fireEvent.click(screen.getByTestId("push-toggle-btn"));
    await waitFor(() => {
      expect(confirmMock).toHaveBeenCalled();
    });
    expect(disableBrowserPushMock).not.toHaveBeenCalled();
    expect(screen.getByTestId("push-toggle-btn")).toHaveTextContent("通知をオフ");
    confirmMock.mockRestore();
  });

  it("lists sessions oldest-first with ordinal labels", async () => {
    listSessionsMock.mockResolvedValueOnce([
      {
        id: "S-NEW",
        agent_name: "cursor",
        status: "active",
        work_dir: "/ws-a",
        sandbox_mode: "read-only",
        created_at: "2026-12-08T12:00:00Z",
      },
      {
        id: "S-OLD",
        agent_name: "cursor",
        status: "active",
        work_dir: "/ws-a",
        sandbox_mode: "workspace-write",
        created_at: "2026-12-07T12:00:00Z",
      },
    ]);

    render(<App />);
    await switchWorkspace("/ws-a");
    expect(
      await screen.findByRole("button", { name: "1. S-OL (cursor / workspace-write / active)" }),
    ).toBeInTheDocument();
    expect(
      screen.getByRole("button", { name: "2. S-NE (cursor / read-only / active)" }),
    ).toBeInTheDocument();
  });

  it("shows registered agents and creates with selected claudecode", async () => {
    listAgentsMock.mockResolvedValue(["cursor", "claudecode"]);
    const newSess: SessionInfo = {
      id: "S-CL",
      agent_name: "claudecode",
      status: "active",
      work_dir: "/ws-a",
    };
    listSessionsMock.mockResolvedValueOnce([]).mockResolvedValueOnce([newSess]);
    createSessionMock.mockResolvedValueOnce(newSess);

    render(<App />);
    await switchWorkspace("/ws-a");
    expect(await screen.findByTestId("agent-select")).toBeInTheDocument();
    await waitFor(() => {
      expect(screen.getByRole("option", { name: "Claude Code" })).toBeInTheDocument();
    });
    fireEvent.change(screen.getByTestId("agent-select"), { target: { value: "claudecode" } });
    fireEvent.click(screen.getByTestId("create-session-btn"));
    await waitFor(() => {
      expect(createSessionMock).toHaveBeenCalledWith("/ws-a", {
        sandboxMode: "workspace-write",
        agent: "claudecode",
      });
    });
    expect(
      await screen.findByRole("button", {
        name: "1. S-CL (claudecode / workspace-write / active)",
      }),
    ).toBeInTheDocument();
  });

  it("falls back to cursor when listAgents fails", async () => {
    listAgentsMock.mockRejectedValueOnce(new ApiError(500, "agents down"));
    listSessionsMock.mockResolvedValueOnce([]);

    render(<App />);
    await switchWorkspace("/ws-a");
    expect(await screen.findByTestId("agent-select")).toHaveValue("cursor");
    expect(screen.getByRole("option", { name: "Cursor" })).toBeInTheDocument();
    expect(screen.queryByRole("option", { name: "Claude Code" })).not.toBeInTheDocument();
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
    await switchWorkspace("/ws-a");
    fireEvent.click(await screen.findByRole("button", { name: /^1\. S1 \(/ }));

    expect(await screen.findByText("partial more")).toBeInTheDocument();
    expect(screen.getByTestId("chat-context-usage")).toHaveTextContent("40%");
    expect(screen.queryByTestId("chat-cancel")).not.toBeInTheDocument();
    expect(screen.getByTestId("nav-menu-toggle")).toHaveAttribute("aria-expanded", "false");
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
    await switchWorkspace("/ws-a");
    fireEvent.click(await screen.findByRole("button", { name: /^1\. S1 \(/ }));

    expect(await screen.findByText("only history")).toBeInTheDocument();
    await waitFor(() => {
      expect(followMessageStreamMock).toHaveBeenCalled();
    });
    expect(screen.queryByRole("alert")).not.toBeInTheDocument();
    expect(screen.queryByTestId("chat-cancel")).not.toBeInTheDocument();
    expect(screen.queryByText(/ストリームを再接続できませんでした/)).not.toBeInTheDocument();
  });

  it("open-path follow retries with from after mid-stream failure without duplicating text", async () => {
    const sess: SessionInfo = { id: "S1", agent_name: "cursor", status: "active", work_dir: "/ws-a" };
    listSessionsMock.mockResolvedValueOnce([sess]);
    getSessionHistoryMock.mockResolvedValueOnce([
      { id: "hist-1", role: "user", content: "prior" },
      { id: "hist-2", role: "assistant", content: "partial " },
    ]);
    followMessageStreamMock
      .mockImplementationOnce(async (_id, _wd, from, handlers) => {
        expect(from).toBeNull();
        const h = asHandlers(handlers);
        h.onLogicalEventId?.(42);
        h.onEvent({ type: "text", content: "live" });
        throw new TypeError("network down");
      })
      .mockImplementationOnce(async (_id, _wd, from, handlers) => {
        expect(from).toBe(42);
        const h = asHandlers(handlers);
        h.onEvent({ type: "text", content: " more" });
        h.onEvent({ type: "result", usage: { input_tokens: 1, output_tokens: 1 } });
      });

    render(<App />);
    await switchWorkspace("/ws-a");
    fireEvent.click(await screen.findByRole("button", { name: /^1\. S1 \(/ }));

    expect(await screen.findByText("partial live more", {}, { timeout: 3000 })).toBeInTheDocument();
    expect(screen.queryByText("partial live live")).not.toBeInTheDocument();
    expect(screen.queryByTestId("chat-cancel")).not.toBeInTheDocument();
    expect(followMessageStreamMock).toHaveBeenCalledTimes(2);
    expect(followMessageStreamMock.mock.calls[1][2]).toBe(42);
  });

  it("open-path follow retries after clean EOF without result", async () => {
    const sess: SessionInfo = { id: "S1", agent_name: "cursor", status: "active", work_dir: "/ws-a" };
    listSessionsMock.mockResolvedValueOnce([sess]);
    getSessionHistoryMock.mockResolvedValueOnce([
      { id: "hist-1", role: "user", content: "prior" },
      { id: "hist-2", role: "assistant", content: "" },
    ]);
    followMessageStreamMock
      .mockImplementationOnce(async (_id, _wd, from, handlers) => {
        expect(from).toBeNull();
        const h = asHandlers(handlers);
        h.onLogicalEventId?.(7);
        h.onEvent({ type: "text", content: "chunk" });
        // Resolve without result (clean EOF).
      })
      .mockImplementationOnce(async (_id, _wd, from, handlers) => {
        expect(from).toBe(7);
        const h = asHandlers(handlers);
        h.onEvent({ type: "result", usage: { input_tokens: 1, output_tokens: 1 } });
      });

    render(<App />);
    await switchWorkspace("/ws-a");
    fireEvent.click(await screen.findByRole("button", { name: /^1\. S1 \(/ }));

    expect(await screen.findByText("chunk", {}, { timeout: 3000 })).toBeInTheDocument();
    await waitFor(
      () => {
        expect(followMessageStreamMock).toHaveBeenCalledTimes(2);
      },
      { timeout: 3000 },
    );
    expect(followMessageStreamMock.mock.calls[1][2]).toBe(7);
    expect(screen.queryByTestId("chat-cancel")).not.toBeInTheDocument();
    expect(screen.queryByText(/実行中ターンへの再接続に失敗しました/)).not.toBeInTheDocument();
    expect(screen.getByText("chunk").textContent).toBe("chunk");
  });

  it("open-path follow keeps history text when retrying with from null", async () => {
    const sess: SessionInfo = { id: "S1", agent_name: "cursor", status: "active", work_dir: "/ws-a" };
    listSessionsMock.mockResolvedValueOnce([sess]);
    getSessionHistoryMock.mockResolvedValueOnce([
      { id: "hist-1", role: "user", content: "prior" },
      { id: "hist-2", role: "assistant", content: "partial " },
    ]);
    followMessageStreamMock
      .mockImplementationOnce(async (_id, _wd, from, handlers) => {
        expect(from).toBeNull();
        asHandlers(handlers).onEvent({ type: "text", content: "live" });
        throw new TypeError("network down");
      })
      .mockImplementationOnce(async (_id, _wd, from, handlers) => {
        expect(from).toBeNull();
        const h = asHandlers(handlers);
        h.onEvent({ type: "text", content: "again" });
        h.onEvent({ type: "result", usage: { input_tokens: 1, output_tokens: 1 } });
      });

    render(<App />);
    await switchWorkspace("/ws-a");
    fireEvent.click(await screen.findByRole("button", { name: /^1\. S1 \(/ }));

    expect(await screen.findByText("partial again", {}, { timeout: 3000 })).toBeInTheDocument();
    expect(screen.queryByText(/^live$/)).not.toBeInTheDocument();
    expect(screen.getByText("partial again").textContent).toBe("partial again");
    expect(followMessageStreamMock).toHaveBeenCalledTimes(2);
  });

  it("ignores session-only launch params without work_dir", async () => {
    window.history.replaceState({}, "", "/?session=S1");
    listWorkspacesMock.mockResolvedValueOnce([{ name: "proj-a", path: "/ws-a" }]);

    render(<App />);
    await waitFor(() => {
      expect(listWorkspacesMock).toHaveBeenCalled();
    });
    openNavMenu();
    expect(screen.getByLabelText("ワークスペース")).toBeInTheDocument();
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
    await waitFor(() => {
      expect(listSessionsMock).toHaveBeenCalledWith("/ws-a");
    });
    openNavMenu();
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
    await switchWorkspace("/ws-a");
    fireEvent.click(await screen.findByRole("button", { name: /^1\. S1 \(/ }));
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
    await switchWorkspace("/ws-a");
    fireEvent.click(await screen.findByRole("button", { name: /^1\. S1 \(/ }));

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
    await switchWorkspace("/ws-a");
    fireEvent.click(await screen.findByRole("button", { name: /^1\. S1 \(/ }));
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
    await switchWorkspace("/ws-a");
    fireEvent.click(await screen.findByRole("button", { name: /^1\. S1 \(/ }));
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
    openNavMenu();
    expect(await screen.findByTestId("launch-error")).toHaveTextContent("未登録のワークスペースです");
    expect(listSessionsMock).not.toHaveBeenCalled();
    expect(screen.queryByTestId("chat-messages")).not.toBeInTheDocument();
  });

  describe("markdown viewer", () => {
    const sampleDoc = {
      path: "docs/sample.md",
      content: "# Sample Title\n\n| a | b |\n|---|---|\n| 1 | 2 |\n",
      size: 40,
      mod_time: "2026-01-01T00:00:00Z",
    };

    it("opens the markdown list from the nav menu and renders a selected file", async () => {
      listMarkdownFilesMock.mockResolvedValue({
        files: [{ path: "docs/sample.md", size: 40, mod_time: "2026-01-01T00:00:00Z" }],
        truncated: false,
      });
      getMarkdownMock.mockResolvedValue(sampleDoc);
      render(<App />);
      await switchWorkspace("/ws-a");
      await waitFor(() => expect(screen.getByTestId("md-list-open")).toBeEnabled());

      fireEvent.click(screen.getByTestId("md-list-open"));
      expect(await screen.findByTestId("md-viewer")).toBeInTheDocument();
      expect(listMarkdownFilesMock).toHaveBeenCalledWith("/ws-a");
      expect(screen.getByTestId("nav-menu-toggle")).toHaveAttribute("aria-expanded", "false");

      fireEvent.click(await screen.findByTestId("md-file-item"));
      expect(await screen.findByTestId("md-rendered")).toBeInTheDocument();
      expect(getMarkdownMock).toHaveBeenCalledWith("/ws-a", "docs/sample.md");
      const viewer = screen.getByTestId("md-viewer");
      expect(viewer.querySelector("h1")?.textContent).toBe("Sample Title");
      expect(viewer.querySelector("table")).not.toBeNull();
    });

    it("disables the list button until a workspace is ready", async () => {
      render(<App />);
      await act(async () => {});
      openNavMenu();
      expect(screen.getByTestId("md-list-open")).toBeDisabled();
    });

    it("goes back to the list only when the file was opened from the list", async () => {
      listMarkdownFilesMock.mockResolvedValue({
        files: [{ path: "docs/sample.md", size: 40, mod_time: "2026-01-01T00:00:00Z" }],
        truncated: false,
      });
      getMarkdownMock.mockResolvedValue(sampleDoc);
      render(<App />);
      await switchWorkspace("/ws-a");
      await waitFor(() => expect(screen.getByTestId("md-list-open")).toBeEnabled());
      fireEvent.click(screen.getByTestId("md-list-open"));
      fireEvent.click(await screen.findByTestId("md-file-item"));
      await screen.findByTestId("md-rendered");

      fireEvent.click(screen.getByTestId("md-viewer-back"));
      expect(await screen.findByTestId("md-file-list")).toBeInTheDocument();
      fireEvent.click(screen.getByTestId("md-list-close"));
      expect(screen.queryByTestId("md-viewer")).not.toBeInTheDocument();
    });

    it("opens from an assistant md path and keeps the chat state when closed", async () => {
      window.history.replaceState({}, "", "/?work_dir=%2Fws-a&session=S1");
      listWorkspacesMock.mockResolvedValue([{ name: "proj-a", path: "/ws-a" }]);
      listSessionsMock.mockResolvedValue([
        { id: "S1", agent_name: "cursor", status: "active", work_dir: "/ws-a" },
      ]);
      getSessionHistoryMock.mockResolvedValue([
        { id: "h1", role: "assistant", content: "仕様は docs/sample.md にあります" },
      ]);
      getMarkdownMock.mockResolvedValue(sampleDoc);

      render(<App />);
      const link = await screen.findByTestId("md-path-link");
      const input = screen.getByTestId("chat-input") as HTMLTextAreaElement;
      await waitFor(() => expect(input).toBeEnabled());
      fireEvent.change(input, { target: { value: "draft message" } });
      const historyCalls = getSessionHistoryMock.mock.calls.length;

      fireEvent.click(link);
      expect(await screen.findByTestId("md-rendered")).toBeInTheDocument();
      expect(getMarkdownMock).toHaveBeenCalledWith("/ws-a", "docs/sample.md");
      expect(screen.queryByTestId("md-viewer-back")).not.toBeInTheDocument();

      fireEvent.click(screen.getByTestId("md-viewer-close"));
      expect(screen.queryByTestId("md-viewer")).not.toBeInTheDocument();
      expect((screen.getByTestId("chat-input") as HTMLTextAreaElement).value).toBe("draft message");
      expect(getSessionHistoryMock.mock.calls.length).toBe(historyCalls);

      // Escape also closes the viewer.
      fireEvent.click(screen.getByTestId("md-path-link"));
      expect(await screen.findByTestId("md-viewer")).toBeInTheDocument();
      fireEvent.keyDown(window, { key: "Escape" });
      expect(screen.queryByTestId("md-viewer")).not.toBeInTheDocument();
      expect((screen.getByTestId("chat-input") as HTMLTextAreaElement).value).toBe("draft message");
    });

    it("opens the viewer from a deep link and clears the query", async () => {
      window.history.replaceState({}, "", "/?work_dir=%2Fws-a&md=docs%2Fsample.md");
      listWorkspacesMock.mockResolvedValue([{ name: "proj-a", path: "/ws-a" }]);
      getMarkdownMock.mockResolvedValue(sampleDoc);

      render(<App />);
      expect(await screen.findByTestId("md-rendered")).toBeInTheDocument();
      expect(getMarkdownMock).toHaveBeenCalledWith("/ws-a", "docs/sample.md");
      await waitFor(() => expect(window.location.search).toBe(""));
    });

    it("opens the viewer from a deep link even when listing sessions fails", async () => {
      window.history.replaceState({}, "", "/?work_dir=%2Fws-a&md=docs%2Fsample.md");
      listWorkspacesMock.mockResolvedValue([{ name: "proj-a", path: "/ws-a" }]);
      listSessionsMock.mockRejectedValue(new Error("agentd down"));
      getMarkdownMock.mockResolvedValue(sampleDoc);

      render(<App />);
      expect(await screen.findByTestId("md-rendered")).toBeInTheDocument();
    });

    it("opens both the chat and the viewer when session and md are given", async () => {
      window.history.replaceState({}, "", "/?work_dir=%2Fws-a&session=S1&md=docs%2Fsample.md");
      listWorkspacesMock.mockResolvedValue([{ name: "proj-a", path: "/ws-a" }]);
      listSessionsMock.mockResolvedValue([
        { id: "S1", agent_name: "cursor", status: "active", work_dir: "/ws-a" },
      ]);
      getSessionHistoryMock.mockResolvedValue([{ id: "h1", role: "user", content: "hello history" }]);
      getMarkdownMock.mockResolvedValue(sampleDoc);

      render(<App />);
      expect(await screen.findByTestId("md-rendered")).toBeInTheDocument();
      expect(await screen.findByText("hello history")).toBeInTheDocument();
    });

    it("does not open the viewer for an unregistered work_dir", async () => {
      window.history.replaceState({}, "", "/?work_dir=%2Fws-unknown&md=docs%2Fsample.md");
      listWorkspacesMock.mockResolvedValue([{ name: "proj-a", path: "/ws-a" }]);

      render(<App />);
      openNavMenu();
      expect(await screen.findByTestId("launch-error")).toHaveTextContent("未登録のワークスペースです");
      expect(screen.queryByTestId("md-viewer")).not.toBeInTheDocument();
      expect(getMarkdownMock).not.toHaveBeenCalled();
    });

    it("shows the login screen when the viewer gets 401", async () => {
      window.history.replaceState({}, "", "/?work_dir=%2Fws-a&md=docs%2Fsample.md");
      listWorkspacesMock.mockResolvedValue([{ name: "proj-a", path: "/ws-a" }]);
      getMarkdownMock.mockRejectedValue(new ApiError(401, "unauthorized"));

      render(<App />);
      expect(await screen.findByRole("heading", { name: "ログイン" })).toBeInTheDocument();
    });
  });
});
