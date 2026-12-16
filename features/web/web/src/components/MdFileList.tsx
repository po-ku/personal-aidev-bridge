import { useEffect, useState } from "react";
import { ApiError } from "../api/client";
import { listMarkdownFiles, MarkdownFileList } from "../api/markdown";

export type MdFileListProps = {
  workDir: string;
  onSelect: (path: string) => void;
  onClose: () => void;
  onUnauthorized: () => void;
};

type State =
  | { kind: "loading" }
  | { kind: "ready"; list: MarkdownFileList }
  | { kind: "error"; message: string };

export function MdFileList({ workDir, onSelect, onClose, onUnauthorized }: MdFileListProps) {
  const [state, setState] = useState<State>({ kind: "loading" });
  const [filter, setFilter] = useState("");

  useEffect(() => {
    let cancelled = false;
    setState({ kind: "loading" });
    listMarkdownFiles(workDir).then(
      (list) => {
        if (!cancelled) {
          setState({ kind: "ready", list });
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
        setState({
          kind: "error",
          message: err instanceof Error ? err.message : "一覧の取得に失敗しました",
        });
      },
    );
    return () => {
      cancelled = true;
    };
    // onUnauthorized is intentionally not a dependency: a new callback identity must not refetch.
  }, [workDir]);

  const needle = filter.trim().toLowerCase();
  const visible =
    state.kind === "ready"
      ? state.list.files.filter((f) => needle === "" || f.path.toLowerCase().includes(needle))
      : [];

  return (
    <section aria-label="Markdown 一覧">
      <header className="md-viewer-header">
        <h2>Markdown 一覧</h2>
        <button type="button" data-testid="md-list-close" onClick={onClose}>
          閉じる
        </button>
      </header>
      <input
        type="search"
        data-testid="md-file-filter"
        aria-label="ファイル名で絞り込み"
        placeholder="絞り込み"
        value={filter}
        onChange={(e) => setFilter(e.target.value)}
      />
      {state.kind === "loading" && <p>読み込み中...</p>}
      {state.kind === "error" && <p role="alert">{state.message}</p>}
      {state.kind === "ready" && state.list.truncated && (
        <p data-testid="md-file-truncated">件数が多いため一部のみ表示しています</p>
      )}
      {state.kind === "ready" && visible.length === 0 && (
        <p data-testid="md-file-empty">Markdown ファイルがありません</p>
      )}
      {visible.length > 0 && (
        <ul data-testid="md-file-list" className="md-file-list">
          {visible.map((f) => (
            <li key={f.path}>
              <button
                type="button"
                data-testid="md-file-item"
                className="md-file-item"
                onClick={() => onSelect(f.path)}
              >
                <span className="md-file-path">{f.path}</span>{" "}
                <span className="md-file-mtime">{new Date(f.mod_time).toLocaleString("ja-JP")}</span>
              </button>
            </li>
          ))}
        </ul>
      )}
    </section>
  );
}
