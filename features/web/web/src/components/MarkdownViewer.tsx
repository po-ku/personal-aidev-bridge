import { useEffect, useState } from "react";
import { ApiError } from "../api/client";
import { getMarkdown, MarkdownDocument } from "../api/markdown";
import { MarkdownRenderer } from "./MarkdownRenderer";

export type MarkdownViewerProps = {
  workDir: string;
  path: string;
  onBack?: () => void;
  onClose: () => void;
  onUnauthorized: () => void;
};

type State =
  | { kind: "loading" }
  | { kind: "ready"; doc: MarkdownDocument }
  | { kind: "error"; message: string };

function errorMessage(err: unknown): string {
  if (err instanceof ApiError) {
    switch (err.status) {
      case 404:
        return "ファイルが見つかりません";
      case 413:
        return "ファイルが大きすぎて表示できません";
      case 400:
      case 403:
        return err.message;
      default:
        return "読み込みに失敗しました";
    }
  }
  return "読み込みに失敗しました";
}

export function MarkdownViewer({ workDir, path, onBack, onClose, onUnauthorized }: MarkdownViewerProps) {
  const [state, setState] = useState<State>({ kind: "loading" });
  const [showSource, setShowSource] = useState(false);

  useEffect(() => {
    let cancelled = false;
    setState({ kind: "loading" });
    getMarkdown(workDir, path).then(
      (doc) => {
        if (!cancelled) {
          setState({ kind: "ready", doc });
        }
      },
      (err: unknown) => {
        if (cancelled) {
          return;
        }
        if (err instanceof ApiError && err.status === 401) {
          onUnauthorized();
          return;
        }
        setState({ kind: "error", message: errorMessage(err) });
      },
    );
    return () => {
      cancelled = true;
    };
    // onUnauthorized is intentionally not a dependency: a new callback identity must not refetch.
  }, [workDir, path]);

  return (
    <section aria-label="Markdown">
      <header className="md-viewer-header">
        {onBack && (
          <button type="button" data-testid="md-viewer-back" onClick={onBack}>
            一覧へ
          </button>
        )}
        <h2 data-testid="md-viewer-title">{path}</h2>
        <button
          type="button"
          data-testid="md-source-toggle"
          aria-pressed={showSource}
          onClick={() => setShowSource((v) => !v)}
        >
          {showSource ? "表示" : "ソース"}
        </button>
        <button type="button" data-testid="md-viewer-close" onClick={onClose}>
          閉じる
        </button>
      </header>
      {state.kind === "loading" && <p data-testid="md-viewer-loading">読み込み中...</p>}
      {state.kind === "error" && (
        <p role="alert" data-testid="md-viewer-error">
          {state.message}
        </p>
      )}
      {state.kind === "ready" &&
        (showSource ? (
          <pre className="md-source" data-testid="md-source">
            {state.doc.content}
          </pre>
        ) : (
          <MarkdownRenderer source={state.doc.content} />
        ))}
    </section>
  );
}
