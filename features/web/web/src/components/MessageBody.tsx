import { splitMarkdownPaths } from "../markdownPaths";

export type MessageBodyProps = {
  content: string;
  workDir: string;
  linkify: boolean; // true only for assistant messages
  onOpenMarkdown?: (path: string) => void;
};

// MessageBody renders chat text; when linkify is set, workspace .md paths become buttons.
// Display-only: the text content is identical to the input.
export function MessageBody({ content, workDir, linkify, onOpenMarkdown }: MessageBodyProps) {
  if (!linkify || !onOpenMarkdown) {
    return <>{content}</>;
  }
  return (
    <>
      {splitMarkdownPaths(content, workDir).map((seg, i) =>
        seg.kind === "text" ? (
          <span key={i}>{seg.text}</span>
        ) : (
          <button
            key={i}
            type="button"
            className="md-path-link"
            data-testid="md-path-link"
            data-md-path={seg.path}
            onClick={() => onOpenMarkdown(seg.path)}
          >
            {seg.text}
          </button>
        ),
      )}
    </>
  );
}
