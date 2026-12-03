import { FormEvent, useState } from "react";
import { SessionInfo } from "../api/client";
import { ChatMessage, TokenUsage } from "../api/sessions";

export type ChatViewProps = {
  session: SessionInfo;
  messages: ChatMessage[];
  streaming: boolean;
  error: string | null;
  usage: TokenUsage | null;
  onSend: (text: string) => void;
  onCancel: () => void;
};

export function ChatView({ session, messages, streaming, error, usage, onSend, onCancel }: ChatViewProps) {
  const [input, setInput] = useState("");

  function handleSubmit(e: FormEvent) {
    e.preventDefault();
    const trimmed = input.trim();
    if (!trimmed || streaming) {
      return;
    }
    setInput("");
    onSend(trimmed);
  }

  return (
    <section aria-label="チャット">
      <header>
        <h2>セッション: {session.id}</h2>
        {usage && (
          <p data-testid="chat-usage">
            tokens: in={usage.input_tokens ?? 0} / out={usage.output_tokens ?? 0}
          </p>
        )}
      </header>

      <div data-testid="chat-messages">
        {messages.map((m) => (
          <article key={m.id} data-role={m.role}>
            <strong>{m.role === "user" ? "あなた" : "アシスタント"}</strong>
            <p>{m.content}</p>
            {m.tools && m.tools.length > 0 && (
              <div>
                {m.tools.map((tool) => (
                  <details key={tool.id} data-testid="tool-block">
                    <summary>ツール: {tool.name}</summary>
                    {tool.input && <pre>{tool.input}</pre>}
                    {tool.output && <pre>{tool.output}</pre>}
                  </details>
                ))}
              </div>
            )}
          </article>
        ))}
      </div>

      {error && <p role="alert">{error}</p>}

      <form onSubmit={handleSubmit}>
        <input
          type="text"
          aria-label="メッセージ"
          data-testid="chat-input"
          value={input}
          disabled={streaming}
          onChange={(e) => setInput(e.target.value)}
        />
        {streaming ? (
          <button type="button" data-testid="chat-cancel" onClick={onCancel}>
            停止
          </button>
        ) : (
          <button type="submit" data-testid="chat-send">
            送信
          </button>
        )}
      </form>
    </section>
  );
}
