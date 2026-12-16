import { useEffect } from "react";
import { MarkdownViewer } from "./MarkdownViewer";
import { MdFileList } from "./MdFileList";

export type ViewerState =
  | { kind: "closed" }
  | { kind: "list"; workDir: string }
  | { kind: "file"; workDir: string; path: string; fromList: boolean };

export type MarkdownOverlayProps = {
  viewer: ViewerState;
  setViewer: (next: ViewerState) => void;
  onUnauthorized: () => void;
};

// MarkdownOverlay shows the markdown list/viewer above the page. It is a sibling of
// ChatView, so opening and closing it never remounts the chat.
export function MarkdownOverlay({ viewer, setViewer, onUnauthorized }: MarkdownOverlayProps) {
  const open = viewer.kind !== "closed";

  useEffect(() => {
    if (!open) {
      return;
    }
    function onKeyDown(e: KeyboardEvent) {
      if (e.key === "Escape") {
        setViewer({ kind: "closed" });
      }
    }
    window.addEventListener("keydown", onKeyDown);
    return () => window.removeEventListener("keydown", onKeyDown);
  }, [open, setViewer]);

  if (viewer.kind === "closed") {
    return null;
  }
  const close = () => setViewer({ kind: "closed" });
  return (
    <div className="md-overlay" role="dialog" aria-modal="true" aria-label="Markdown ビューア" data-testid="md-viewer">
      {viewer.kind === "list" ? (
        <MdFileList
          workDir={viewer.workDir}
          onSelect={(path) => setViewer({ kind: "file", workDir: viewer.workDir, path, fromList: true })}
          onClose={close}
          onUnauthorized={onUnauthorized}
        />
      ) : (
        <MarkdownViewer
          key={`${viewer.workDir}\u0000${viewer.path}`}
          workDir={viewer.workDir}
          path={viewer.path}
          onBack={viewer.fromList ? () => setViewer({ kind: "list", workDir: viewer.workDir }) : undefined}
          onClose={close}
          onUnauthorized={onUnauthorized}
        />
      )}
    </div>
  );
}
