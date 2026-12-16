import { FormEvent, KeyboardEvent, useEffect, useRef, useState } from "react";
import { SessionInfo } from "../api/client";
import { listSkills, SkillInfo } from "../api/skills";
import { ChatMessage, TokenUsage } from "../api/sessions";
import { computeContextUsage, formatContextUsage } from "../contextUsage";
import { MessageBody } from "./MessageBody";

export type ChatViewProps = {
  session: SessionInfo;
  workDir: string;
  messages: ChatMessage[];
  streaming: boolean;
  error: string | null;
  usage: TokenUsage | null;
  onSend: (text: string) => void;
  onCancel: () => void;
  onOpenMarkdown?: (path: string) => void;
};

function lineAtCaret(text: string, caret: number): { line: string; lineStart: number; lineEnd: number } {
  const safeCaret = Math.max(0, Math.min(caret, text.length));
  const lineStart = text.lastIndexOf("\n", safeCaret - 1) + 1;
  const nextNl = text.indexOf("\n", safeCaret);
  const lineEnd = nextNl === -1 ? text.length : nextNl;
  return { line: text.slice(lineStart, lineEnd), lineStart, lineEnd };
}

export function ChatView({
  session,
  workDir,
  messages,
  streaming,
  error,
  usage,
  onSend,
  onCancel,
  onOpenMarkdown,
}: ChatViewProps) {
  const [input, setInput] = useState("");
  const [caret, setCaret] = useState(0);
  const [skills, setSkills] = useState<SkillInfo[] | null>(null);
  const [suggestOpen, setSuggestOpen] = useState(false);
  const [suggestSuppressed, setSuggestSuppressed] = useState(false);
  const loadingSkills = useRef(false);

  const { line, lineStart, lineEnd } = lineAtCaret(input, caret);
  const slashQuery = line.startsWith("/") ? line.slice(1) : null;
  const headerContext = computeContextUsage(usage);

  useEffect(() => {
    if (slashQuery === null) {
      setSuggestOpen(false);
      setSuggestSuppressed(false);
      return;
    }
    if (!suggestSuppressed) {
      setSuggestOpen(true);
    }
    if (skills !== null || loadingSkills.current) {
      return;
    }
    loadingSkills.current = true;
    void listSkills(workDir)
      .then((items) => setSkills(items))
      .catch(() => setSkills([]))
      .finally(() => {
        loadingSkills.current = false;
      });
  }, [slashQuery, skills, workDir, suggestSuppressed]);

  const filteredSkills =
    slashQuery === null || skills === null
      ? []
      : skills.filter((s) => s.name.toLowerCase().startsWith(slashQuery.toLowerCase()));

  function submitMessage() {
    const trimmed = input.trim();
    if (!trimmed || streaming) {
      return;
    }
    setInput("");
    setCaret(0);
    setSuggestOpen(false);
    onSend(trimmed);
  }

  function handleSubmit(e: FormEvent) {
    e.preventDefault();
    submitMessage();
  }

  // Enter inserts a newline; Ctrl/Cmd+Enter sends.
  function handleKeyDown(e: KeyboardEvent<HTMLTextAreaElement>) {
    if (e.key === "Escape" && suggestOpen) {
      e.preventDefault();
      setSuggestOpen(false);
      return;
    }
    if (e.key !== "Enter" || !(e.ctrlKey || e.metaKey) || e.nativeEvent.isComposing) {
      return;
    }
    e.preventDefault();
    submitMessage();
  }

  function applySkill(name: string) {
    const next = `${input.slice(0, lineStart)}/${name}${input.slice(lineEnd)}`;
    const nextCaret = lineStart + name.length + 1;
    setInput(next);
    setCaret(nextCaret);
    setSuggestSuppressed(true);
    setSuggestOpen(false);
  }

  return (
    <section aria-label="チャット">
      <header>
        <h2>セッション: {session.id}</h2>
        {usage && (
          <p data-testid="chat-usage">
            tokens: in={usage.input_tokens ?? usage.inputTokens ?? 0} / out=
            {usage.output_tokens ?? usage.outputTokens ?? 0}
            {headerContext && (
              <>
                {" "}
                · 概算 {headerContext.used > 0 && headerContext.percent === 0 ? "<1" : headerContext.percent}%
              </>
            )}
          </p>
        )}
      </header>

      <div data-testid="chat-messages">
        {messages.map((m) => (
          <article key={m.id} data-role={m.role}>
            <strong>{m.role === "user" ? "あなた" : "アシスタント"}</strong>
            <p className="chat-message-body" data-testid="chat-message-body">
              <MessageBody
                content={m.content}
                workDir={workDir}
                linkify={m.role === "assistant"}
                onOpenMarkdown={onOpenMarkdown}
              />
            </p>
            {m.tools && m.tools.length > 0 && (
              <details data-testid="tool-history" className="tool-history">
                <summary>ツール実行 ({m.tools.length}件)</summary>
                <ul className="tool-history-list">
                  {m.tools.map((tool) => (
                    <li key={tool.id} data-testid="tool-history-item" className="tool-history-item">
                      <strong>{tool.name}</strong>
                      {tool.input && <pre>{tool.input}</pre>}
                      {tool.output && <pre>{tool.output}</pre>}
                    </li>
                  ))}
                </ul>
              </details>
            )}
            {m.contextUsage && (
              <p className="chat-context-usage" data-testid="chat-context-usage">
                {formatContextUsage(m.contextUsage)}
              </p>
            )}
          </article>
        ))}
      </div>

      {error && <p role="alert">{error}</p>}

      <form id="chat-composer" onSubmit={handleSubmit}>
        <textarea
          aria-label="メッセージ"
          data-testid="chat-input"
          className="chat-input"
          rows={3}
          value={input}
          disabled={streaming}
          onChange={(e) => {
            setSuggestSuppressed(false);
            setInput(e.target.value);
            setCaret(e.target.selectionStart ?? e.target.value.length);
          }}
          onSelect={(e) => setCaret(e.currentTarget.selectionStart ?? 0)}
          onKeyDown={handleKeyDown}
        />
        {suggestOpen && !suggestSuppressed && filteredSkills.length > 0 && (
          <ul data-testid="skill-suggest" className="skill-suggest">
            {filteredSkills.map((skill) => (
              <li key={skill.name}>
                <button
                  type="button"
                  data-testid="skill-suggest-item"
                  className="skill-suggest-item"
                  onClick={() => applySkill(skill.name)}
                >
                  <strong>/{skill.name}</strong>
                  {skill.description ? <span> — {skill.description}</span> : null}
                </button>
              </li>
            ))}
          </ul>
        )}
        {streaming ? (
          <button type="button" data-testid="chat-cancel" className="chat-action" onClick={onCancel}>
            停止
          </button>
        ) : (
          <button type="submit" data-testid="chat-send" className="chat-action">
            送信
          </button>
        )}
      </form>
    </section>
  );
}
