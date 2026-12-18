import { FormEvent, useEffect, useRef, useState } from "react";
import { listAgents } from "./api/agents";
import { ApiError, discardSession, listSessions, SessionInfo } from "./api/client";
import { disableBrowserPush, enableBrowserPush, getVapidConfig } from "./api/push";
import {
  cancelTurn,
  ChatMessage,
  createSession,
  followMessageStream,
  getSessionHistory,
  SandboxMode,
  sendMessageStream,
  StreamEvent,
  StreamHandlers,
  TokenUsage,
  ToolBlock,
} from "./api/sessions";
import { addWorkspace, listWorkspaces, removeWorkspace, Workspace } from "./api/workspaces";
import { ChatView } from "./components/ChatView";
import { MarkdownOverlay, ViewerState } from "./components/MarkdownOverlay";
import { NewSessionForm } from "./components/NewSessionForm";
import { computeContextUsage } from "./contextUsage";
import { clearLaunchParamsFromHistory, parseLaunchParams } from "./launchParams";
import { hasPushSubscription, isStandalone } from "./pushEnv";
import {
  forgetSandboxMode,
  rememberSandboxMode,
  resolveSandboxMode,
} from "./sandboxModeStore";
import { formatSessionListLabel, sortSessionsForList } from "./sessionListLabel";
import { isAbsoluteWorkspace } from "./workspace/workspace";

const FOLLOW_BACKOFF_MS = [500, 1000, 2000];

type State =
  | { kind: "idle" }
  | { kind: "loading"; workDir: string }
  | { kind: "ready"; workDir: string; sessions: SessionInfo[] }
  | { kind: "error"; workDir: string; message: string }
  | { kind: "login" };

function ensureLiveAssistant(messages: ChatMessage[]): {
  messages: ChatMessage[];
  assistantID: string;
  addedPlaceholder: boolean;
} {
  const last = messages[messages.length - 1];
  if (last?.role === "assistant") {
    return { messages, assistantID: last.id, addedPlaceholder: false };
  }
  const assistantID = `a-follow-${Date.now()}`;
  return {
    messages: [...messages, { id: assistantID, role: "assistant", content: "", tools: [] }],
    assistantID,
    addedPlaceholder: true,
  };
}

export function App() {
  const [workspaces, setWorkspaces] = useState<Workspace[]>([]);
  const [newWsName, setNewWsName] = useState("");
  const [newWsPath, setNewWsPath] = useState("");
  const [wsError, setWsError] = useState<string | null>(null);
  const [inputWorkDir, setInputWorkDir] = useState("");
  const [state, setState] = useState<State>({ kind: "idle" });
  const [selectedSession, setSelectedSession] = useState<SessionInfo | null>(null);
  const [messages, setMessages] = useState<ChatMessage[]>([]);
  const [streaming, setStreaming] = useState(false);
  const [chatError, setChatError] = useState<string | null>(null);
  const [usage, setUsage] = useState<TokenUsage | null>(null);
  const [pushEnabled, setPushEnabled] = useState(false);
  const [pushPublicKey, setPushPublicKey] = useState("");
  const [pushSubscribed, setPushSubscribed] = useState(false);
  const [pushBusy, setPushBusy] = useState(false);
  const [pushError, setPushError] = useState<string | null>(null);
  const [launchError, setLaunchError] = useState<string | null>(null);
  const [navOpen, setNavOpen] = useState(false);
  const [viewer, setViewer] = useState<ViewerState>({ kind: "closed" });
  const [agents, setAgents] = useState<string[]>(["cursor"]);

  const activeWorkDirRef = useRef("");
  const abortRef = useRef<AbortController | null>(null);
  const lastEventIdRef = useRef<number | null>(null);

  useEffect(() => {
    if (!navOpen) {
      return;
    }
    function onKeyDown(e: KeyboardEvent) {
      if (e.key === "Escape") {
        setNavOpen(false);
      }
    }
    window.addEventListener("keydown", onKeyDown);
    return () => window.removeEventListener("keydown", onKeyDown);
  }, [navOpen]);

  useEffect(() => {
    let cancelled = false;

    async function openSessionChat(workDir: string, sess: SessionInfo) {
      abortRef.current?.abort();
      abortRef.current = null;
      setNavOpen(false);
      setSelectedSession(sess);
      setMessages([]);
      setStreaming(false);
      setChatError(null);
      // Session-level usage is a billing sum (derived_session_sum), not prompt occupancy.
      // Keep absolute token totals in the header; context % comes only from turn result events.
      setUsage(sess.usage ?? null);
      try {
        const history = await getSessionHistory(sess.id, workDir);
        if (cancelled || activeWorkDirRef.current !== workDir) {
          return;
        }
        setMessages(history);
        await followActiveTurnAfterHistory(sess.id, workDir, history);
      } catch (err) {
        if (cancelled || activeWorkDirRef.current !== workDir) {
          return;
        }
        if (err instanceof ApiError && err.status === 401) {
          setState({ kind: "login" });
          return;
        }
        setChatError(err instanceof Error ? err.message : "履歴の取得に失敗しました");
      }
    }

    async function applyLaunchParams(registered: Workspace[]) {
      const { workDir, sessionId, markdown } = parseLaunchParams(window.location.search);
      if (!workDir) {
        return;
      }
      setLaunchError(null);
      if (!registered.some((ws) => ws.path === workDir)) {
        setLaunchError(`未登録のワークスペースです: ${workDir}`);
        if (!cancelled) {
          clearLaunchParamsFromHistory();
        }
        return;
      }
      // Open the viewer before listing sessions so markdown stays readable when agentd is down.
      setViewer(
        markdown ? { kind: "file", workDir, path: markdown, fromList: false } : { kind: "closed" },
      );
      setInputWorkDir(workDir);
      activeWorkDirRef.current = workDir;
      abortRef.current?.abort();
      abortRef.current = null;
      setSelectedSession(null);
      setMessages([]);
      setStreaming(false);
      setChatError(null);
      setUsage(null);
      setState({ kind: "loading", workDir });
      try {
        const sessions = await listSessions(workDir);
        if (cancelled || activeWorkDirRef.current !== workDir) {
          return;
        }
        setState({ kind: "ready", workDir, sessions });
        setNavOpen(false);
        if (sessionId) {
          const sess = sessions.find((s) => s.id === sessionId);
          if (sess) {
            await openSessionChat(workDir, sess);
          }
        }
        if (!cancelled) {
          clearLaunchParamsFromHistory();
        }
      } catch (err) {
        if (cancelled || activeWorkDirRef.current !== workDir) {
          return;
        }
        if (err instanceof ApiError && err.status === 401) {
          setState({ kind: "login" });
          return;
        }
        setState({
          kind: "error",
          workDir,
          message: err instanceof Error ? err.message : "セッション一覧の取得に失敗しました",
        });
        clearLaunchParamsFromHistory();
      }
    }

    void listWorkspaces()
      .then(async (list) => {
        if (cancelled) {
          return;
        }
        setWorkspaces(list);
        await applyLaunchParams(list);
      })
      .catch((err) => {
        if (cancelled) {
          return;
        }
        if (err instanceof ApiError && err.status === 401) {
          setState({ kind: "login" });
        }
      });
    void getVapidConfig()
      .then(async (cfg) => {
        if (cancelled) {
          return;
        }
        if (cfg.enabled) {
          setPushEnabled(true);
          setPushPublicKey(cfg.public_key);
          try {
            const subscribed = await hasPushSubscription();
            if (!cancelled) {
              setPushSubscribed(subscribed);
            }
          } catch {
            // Subscription probe is best-effort; keep default false.
          }
        }
      })
      .catch(() => {
        // Push is optional; hide toggle when config cannot be loaded.
      });
    void listAgents()
      .then((names) => {
        if (cancelled) {
          return;
        }
        setAgents(names.length > 0 ? names : ["cursor"]);
      })
      .catch(() => {
        if (!cancelled) {
          setAgents(["cursor"]);
        }
      });

    const onPopState = () => {
      void listWorkspaces()
        .then(async (list) => {
          if (cancelled) {
            return;
          }
          setWorkspaces(list);
          await applyLaunchParams(list);
        })
        .catch((err) => {
          if (cancelled) {
            return;
          }
          if (err instanceof ApiError && err.status === 401) {
            setState({ kind: "login" });
          }
        });
    };
    window.addEventListener("popstate", onPopState);

    return () => {
      cancelled = true;
      abortRef.current?.abort();
      window.removeEventListener("popstate", onPopState);
    };
  }, []);

  async function handlePushToggle() {
    setPushError(null);
    if (!isStandalone()) {
      setPushError("ホーム画面のアプリから開いて通知をオンにしてください");
      return;
    }
    if (pushSubscribed) {
      if (!window.confirm("通知をオフにしますか？")) {
        return;
      }
      setPushBusy(true);
      try {
        await disableBrowserPush();
        setPushSubscribed(false);
      } catch (err) {
        setPushError(err instanceof Error ? err.message : "Push 設定に失敗しました");
      } finally {
        setPushBusy(false);
      }
      return;
    }
    setPushBusy(true);
    try {
      await enableBrowserPush(pushPublicKey);
      setPushSubscribed(true);
    } catch (err) {
      setPushError(err instanceof Error ? err.message : "Push 設定に失敗しました");
    } finally {
      setPushBusy(false);
    }
  }

  function resetChat() {
    abortRef.current?.abort();
    abortRef.current = null;
    setSelectedSession(null);
    setMessages([]);
    setStreaming(false);
    setChatError(null);
    setUsage(null);
  }

  function makeApplyEvent(assistantID: string, onResult: () => void) {
    return (ev: StreamEvent) => {
      if (ev.type === "text") {
        setMessages((prev) =>
          prev.map((m) => (m.id === assistantID ? { ...m, content: m.content + ev.content } : m)),
        );
      } else if (ev.type === "tool_use") {
        const block: ToolBlock = {
          id: ev.tool_call_id || `tool-${Date.now()}`,
          name: ev.tool_name,
          input: ev.tool_input ? JSON.stringify(ev.tool_input) : undefined,
        };
        setMessages((prev) =>
          prev.map((m) => (m.id === assistantID ? { ...m, tools: [...(m.tools ?? []), block] } : m)),
        );
      } else if (ev.type === "tool_result") {
        setMessages((prev) =>
          prev.map((m) => {
            if (m.id !== assistantID) return m;
            const tools = (m.tools ?? []).map((t) =>
              t.id === ev.tool_call_id ? { ...t, output: ev.content } : t,
            );
            return { ...m, tools };
          }),
        );
      } else if (ev.type === "result") {
        onResult();
        if (ev.usage) {
          setUsage(ev.usage);
          const ctx = computeContextUsage(ev.usage);
          if (ctx) {
            setMessages((prev) =>
              prev.map((m) => (m.id === assistantID ? { ...m, contextUsage: ctx } : m)),
            );
          }
        }
      } else if (ev.type === "error") {
        setChatError(ev.content);
      }
    };
  }

  async function followActiveTurnAfterHistory(
    sessID: string,
    workDir: string,
    history: ChatMessage[],
  ): Promise<void> {
    const live = ensureLiveAssistant(history);
    setMessages(live.messages);
    setStreaming(true);
    lastEventIdRef.current = null;

    abortRef.current?.abort();
    const ac = new AbortController();
    abortRef.current = ac;

    // Baseline after history+placeholder; used when retrying with from==null.
    const baselineMessages = live.messages;

    let sawResult = false;
    const handlers: StreamHandlers = {
      onEvent: makeApplyEvent(live.assistantID, () => {
        sawResult = true;
      }),
      onLogicalEventId: (id) => {
        lastEventIdRef.current = id;
      },
    };

    const sleep = (ms: number) =>
      new Promise<void>((resolve) => {
        window.setTimeout(resolve, ms);
      });

    try {
      for (let attempt = 0; attempt < FOLLOW_BACKOFF_MS.length; attempt++) {
        if (ac.signal.aborted || sawResult) {
          return;
        }
        if (attempt > 0) {
          await sleep(FOLLOW_BACKOFF_MS[attempt]);
          if (ac.signal.aborted || sawResult) {
            return;
          }
        }

        const from = lastEventIdRef.current;
        // Open-path: never wipe assistant to empty (would drop history text).
        // Only restore pre-live baseline when replaying from the start.
        if (attempt > 0 && from == null) {
          setMessages(baselineMessages);
        }

        try {
          await followMessageStream(sessID, workDir, from, handlers, ac.signal);
          if (sawResult || ac.signal.aborted) {
            return;
          }
          // Clean EOF without result: continue backoff loop (do NOT return idle).
          console.debug("open-path follow ended without result; retrying", { attempt, from });
        } catch (err) {
          if (ac.signal.aborted) {
            return;
          }
          if (err instanceof ApiError && err.status === 401) {
            setState({ kind: "login" });
            return;
          }
          if (err instanceof ApiError && err.status === 409) {
            // Quiet fallback: restore history without open-path error banner.
            setMessages(history);
            return;
          }
          console.debug("open-path follow failed", { attempt, err });
        }
      }
      if (!sawResult && !ac.signal.aborted) {
        setChatError("実行中ターンへの再接続に失敗しました");
      }
    } finally {
      if (abortRef.current === ac) {
        abortRef.current = null;
        setStreaming(false);
      }
    }
  }

  async function loadWorkspace(workDir: string) {
    activeWorkDirRef.current = workDir;
    resetChat();
    setState({ kind: "loading", workDir });
    try {
      const sessions = await listSessions(workDir);
      if (activeWorkDirRef.current !== workDir) {
        return;
      }
      setState({ kind: "ready", workDir, sessions });
    } catch (err) {
      if (activeWorkDirRef.current !== workDir) {
        return;
      }
      if (err instanceof ApiError && err.status === 401) {
        setState({ kind: "login" });
        return;
      }
      setState({
        kind: "error",
        workDir,
        message: err instanceof Error ? err.message : "セッション一覧の取得に失敗しました",
      });
    }
  }

  function handleSwitch(e: FormEvent) {
    e.preventDefault();
    const trimmed = inputWorkDir.trim();
    if (!isAbsoluteWorkspace(trimmed)) {
      resetChat();
      setState({
        kind: "error",
        workDir: trimmed,
        message: "ワークスペースは絶対パス（/ で始まるパス）を指定してください",
      });
      return;
    }
    void loadWorkspace(trimmed);
  }

  async function handleDiscard(id: string, workDir: string) {
    try {
      await discardSession(id, workDir);
      forgetSandboxMode(id);
      if (selectedSession?.id === id) {
        resetChat();
      }
      const sessions = await listSessions(workDir);
      if (activeWorkDirRef.current === workDir) {
        setState({ kind: "ready", workDir, sessions });
      }
    } catch (err) {
      if (err instanceof ApiError && err.status === 401) {
        setState({ kind: "login" });
        return;
      }
      setState({
        kind: "error",
        workDir,
        message: err instanceof Error ? err.message : "破棄に失敗しました",
      });
    }
  }

  async function handleCreateSession(sandboxMode: SandboxMode, agent: string) {
    if (state.kind !== "ready") {
      return;
    }
    const workDir = state.workDir;
    try {
      const created = await createSession(workDir, { sandboxMode, agent });
      if (created.id) {
        rememberSandboxMode(created.id, sandboxMode);
      }
      const sessions = await listSessions(workDir);
      if (activeWorkDirRef.current !== workDir) {
        return;
      }
      setState({ kind: "ready", workDir, sessions });
      resetChat();
      setSelectedSession(created);
    } catch (err) {
      if (err instanceof ApiError && err.status === 401) {
        setState({ kind: "login" });
        return;
      }
      setChatError(err instanceof Error ? err.message : "セッションの作成に失敗しました");
    }
  }

  async function handleSelectSession(sess: SessionInfo) {
    if (state.kind !== "ready") {
      return;
    }
    const workDir = state.workDir;
    resetChat();
    setNavOpen(false);
    setSelectedSession(sess);
    setUsage(sess.usage ?? null);
    try {
      const history = await getSessionHistory(sess.id, workDir);
      if (activeWorkDirRef.current !== workDir) {
        return;
      }
      setMessages(history);
      await followActiveTurnAfterHistory(sess.id, workDir, history);
    } catch (err) {
      if (err instanceof ApiError && err.status === 401) {
        setState({ kind: "login" });
        return;
      }
      setChatError(err instanceof Error ? err.message : "履歴の取得に失敗しました");
    }
  }

  async function handleSendMessage(text: string) {
    if (!selectedSession || state.kind !== "ready") {
      return;
    }
    const workDir = state.workDir;
    const sessID = selectedSession.id;
    const userMsg: ChatMessage = { id: `u-${Date.now()}`, role: "user", content: text };
    const assistantID = `a-${Date.now()}`;
    const assistantMsg: ChatMessage = { id: assistantID, role: "assistant", content: "", tools: [] };

    setChatError(null);
    setMessages((prev) => [...prev, userMsg, assistantMsg]);
    setStreaming(true);
    lastEventIdRef.current = null;

    abortRef.current?.abort();
    const ac = new AbortController();
    abortRef.current = ac;

    let sawResult = false;
    const handlers: StreamHandlers = {
      onEvent: makeApplyEvent(assistantID, () => {
        sawResult = true;
      }),
      onLogicalEventId: (id) => {
        lastEventIdRef.current = id;
      },
    };

    const sleep = (ms: number) =>
      new Promise<void>((resolve) => {
        window.setTimeout(resolve, ms);
      });

    try {
      try {
        await sendMessageStream(sessID, workDir, text, handlers, ac.signal);
        if (sawResult || ac.signal.aborted) {
          return;
        }
      } catch (err) {
        if (ac.signal.aborted) {
          return;
        }
        if (err instanceof ApiError && err.status === 401) {
          setState({ kind: "login" });
          return;
        }
        // Fall through to follow reconnect for unexpected disconnects.
        console.debug("message stream disconnected; attempting follow", err);
      }

      for (let attempt = 0; attempt < FOLLOW_BACKOFF_MS.length; attempt++) {
        if (ac.signal.aborted || sawResult) {
          return;
        }
        await sleep(FOLLOW_BACKOFF_MS[attempt]);
        if (ac.signal.aborted) {
          return;
        }
        const from = lastEventIdRef.current;
        if (from == null) {
          setMessages((prev) =>
            prev.map((m) => (m.id === assistantID ? { ...m, content: "", tools: [] } : m)),
          );
        }
        try {
          await followMessageStream(sessID, workDir, from, handlers, ac.signal);
          if (sawResult || ac.signal.aborted) {
            return;
          }
        } catch (err) {
          if (ac.signal.aborted) {
            return;
          }
          if (err instanceof ApiError && err.status === 401) {
            setState({ kind: "login" });
            return;
          }
          if (err instanceof ApiError && err.status === 409) {
            try {
              const history = await getSessionHistory(sessID, workDir);
              if (activeWorkDirRef.current === workDir) {
                setMessages(history);
              }
            } catch {
              // Keep prior UI state when history reload fails.
            }
            setChatError("ストリームを再接続できませんでした（ターン終了済み）");
            return;
          }
          console.debug("follow reconnect failed", { attempt, err });
        }
      }
      if (!sawResult && !ac.signal.aborted) {
        setChatError("ストリームが切断され、再接続に失敗しました");
      }
    } finally {
      if (abortRef.current === ac) {
        abortRef.current = null;
        setStreaming(false);
      }
    }
  }

  async function handleCancelTurn() {
    if (!selectedSession) {
      return;
    }
    abortRef.current?.abort();
    abortRef.current = null;
    setStreaming(false);
    try {
      await cancelTurn(selectedSession.id);
    } catch (err) {
      setChatError(err instanceof Error ? err.message : "キャンセルに失敗しました");
    }
  }

  async function handleAddWorkspace(e: FormEvent) {
    e.preventDefault();
    setWsError(null);
    try {
      const added = await addWorkspace(newWsName.trim(), newWsPath.trim());
      setWorkspaces((prev) => [...prev, added]);
      setNewWsName("");
      setNewWsPath("");
    } catch (err) {
      if (err instanceof ApiError && err.status === 401) {
        setState({ kind: "login" });
        return;
      }
      setWsError(err instanceof Error ? err.message : "ワークスペースの登録に失敗しました");
    }
  }

  async function handleRemoveWorkspace(name: string) {
    setWsError(null);
    try {
      await removeWorkspace(name);
      setWorkspaces((prev) => prev.filter((w) => w.name !== name));
    } catch (err) {
      if (err instanceof ApiError && err.status === 401) {
        setState({ kind: "login" });
        return;
      }
      setWsError(err instanceof Error ? err.message : "ワークスペースの解除に失敗しました");
    }
  }

  if (state.kind === "login") {
    return (
      <main key="login-view">
        <h1>ログイン</h1>
        <form method="post" action="/login">
          <label htmlFor="token">トークン</label>
          <input key="login-token" id="token" type="password" name="token" aria-label="トークン" required />
          <button type="submit">ログイン</button>
        </form>
      </main>
    );
  }

  const jumpHref = selectedSession ? "#chat-composer" : "#page-bottom";

  return (
    <main key="app-view">
      <header className="app-top-bar">
        <h1>personal-aidev-bridge</h1>
        <button
          type="button"
          data-testid="nav-menu-toggle"
          aria-expanded={navOpen}
          aria-controls="nav-menu"
          onClick={() => setNavOpen((open) => !open)}
        >
          メニュー
        </button>
        <a data-testid="jump-bottom" href={jumpHref}>
          一番下へ
        </a>
      </header>

      <div
        id="nav-menu"
        data-testid="nav-menu"
        role="region"
        aria-label="セッションメニュー"
        hidden={!navOpen}
      >
        {pushEnabled && (
          <section aria-label="Push 通知">
            <button
              type="button"
              data-testid="push-toggle-btn"
              disabled={pushBusy}
              onClick={() => void handlePushToggle()}
            >
              {isStandalone() && pushSubscribed ? "通知をオフ" : "通知をオン"}
            </button>
            {pushError && <p role="alert">{pushError}</p>}
          </section>
        )}

        <section aria-label="Markdown">
          <button
            type="button"
            data-testid="md-list-open"
            disabled={state.kind !== "ready"}
            onClick={() => {
              if (state.kind !== "ready") {
                return;
              }
              setNavOpen(false);
              setViewer({ kind: "list", workDir: state.workDir });
            }}
          >
            Markdown 一覧
          </button>
        </section>

        <section aria-label="登録済みワークスペース">
          {workspaces.length > 0 && (
            <ul>
              {workspaces.map((ws) => (
                <li key={ws.name}>
                  <button
                    type="button"
                    data-testid={`ws-select-${ws.name}`}
                    onClick={() => {
                      setInputWorkDir(ws.path);
                      void loadWorkspace(ws.path);
                    }}
                  >
                    {ws.name} ({ws.path})
                  </button>
                  <button
                    type="button"
                    aria-label={`解除 ${ws.name}`}
                    onClick={() => void handleRemoveWorkspace(ws.name)}
                  >
                    解除
                  </button>
                </li>
              ))}
            </ul>
          )}
          <form onSubmit={(e) => void handleAddWorkspace(e)}>
            <input
              aria-label="ワークスペース名"
              placeholder="名前"
              value={newWsName}
              onChange={(e) => setNewWsName(e.target.value)}
            />
            <input
              aria-label="ワークスペースパス"
              placeholder="/abs/path"
              value={newWsPath}
              onChange={(e) => setNewWsPath(e.target.value)}
            />
            <button type="submit">追加</button>
          </form>
          {wsError && <p role="alert">{wsError}</p>}
          {launchError && (
            <p role="alert" data-testid="launch-error">
              {launchError}
            </p>
          )}
        </section>

        <form onSubmit={handleSwitch}>
          <label htmlFor="workspace-input">ワークスペース</label>
          <input
            id="workspace-input"
            aria-label="ワークスペース"
            value={inputWorkDir}
            onChange={(e) => setInputWorkDir(e.target.value)}
          />
          <button type="submit">切替</button>
        </form>

        {state.kind === "loading" && <p>読み込み中...</p>}
        {state.kind === "error" && <p role="alert">{state.message}</p>}

        {state.kind === "ready" && (
          <>
            <NewSessionForm disabled={streaming} agents={agents} onCreate={handleCreateSession} />
            <ul>
              {sortSessionsForList(state.sessions).map((s, i) => {
                const view = { ...s, sandbox_mode: resolveSandboxMode(s) };
                return (
                  <li key={s.id}>
                    <button type="button" onClick={() => void handleSelectSession(s)}>
                      {formatSessionListLabel(view, i + 1)}
                    </button>
                    <button
                      type="button"
                      aria-label={`破棄 ${s.id}`}
                      onClick={() => void handleDiscard(s.id, state.workDir)}
                    >
                      破棄
                    </button>
                  </li>
                );
              })}
            </ul>
          </>
        )}
      </div>

      {selectedSession && state.kind === "ready" && (
        <ChatView
          session={selectedSession}
          workDir={state.workDir}
          messages={messages}
          streaming={streaming}
          error={chatError}
          usage={usage}
          onSend={(text) => void handleSendMessage(text)}
          onCancel={() => void handleCancelTurn()}
          onOpenMarkdown={(path) =>
            setViewer({ kind: "file", workDir: state.workDir, path, fromList: false })
          }
        />
      )}

      <MarkdownOverlay
        viewer={viewer}
        setViewer={setViewer}
        onUnauthorized={() => setState({ kind: "login" })}
      />

      <div id="page-bottom" />
    </main>
  );
}
