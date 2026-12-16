import { useEffect, useState } from "react";

export type MermaidBlockProps = { source: string };

type State =
  | { kind: "pending" }
  | { kind: "ready"; svg: string }
  | { kind: "error"; message: string };

// Module-level queue: mermaid.render must not run concurrently.
let renderChain: Promise<unknown> = Promise.resolve();
let renderSeq = 0;

function prefersDark(): boolean {
  return typeof window.matchMedia === "function" && window.matchMedia("(prefers-color-scheme: dark)").matches;
}

// renderMermaid lazy-loads mermaid (separate chunk) and renders source to an SVG string.
function renderMermaid(source: string): Promise<string> {
  const id = `mermaid-${++renderSeq}`;
  const task = renderChain.then(async () => {
    const mermaid = (await import("mermaid")).default;
    mermaid.initialize({
      startOnLoad: false,
      securityLevel: "strict",
      theme: prefersDark() ? "dark" : "default",
    });
    try {
      const { svg } = await mermaid.render(id, source);
      return svg;
    } finally {
      // mermaid leaves a temporary node behind (notably on failure).
      document.getElementById(`d${id}`)?.remove();
    }
  });
  renderChain = task.catch(() => undefined);
  return task;
}

export function MermaidBlock({ source }: MermaidBlockProps) {
  const [state, setState] = useState<State>({ kind: "pending" });

  useEffect(() => {
    let cancelled = false;
    setState({ kind: "pending" });
    renderMermaid(source).then(
      (svg) => {
        if (!cancelled) {
          setState({ kind: "ready", svg });
        }
      },
      (err: unknown) => {
        if (!cancelled) {
          const first = (err instanceof Error ? err.message : String(err)).split("\n")[0];
          setState({ kind: "error", message: first });
        }
      },
    );
    return () => {
      cancelled = true;
    };
  }, [source]);

  if (state.kind === "pending") {
    return (
      <p className="mermaid-pending" data-testid="mermaid-pending">
        図を描画中…
      </p>
    );
  }
  if (state.kind === "error") {
    return (
      <div className="mermaid-error" data-testid="mermaid-error" role="alert">
        <p>Mermaid の描画に失敗しました: {state.message}</p>
        <pre>
          <code>{source}</code>
        </pre>
      </div>
    );
  }
  // The SVG comes from mermaid's strict (sanitizing) mode; no other input is injected.
  return <div className="mermaid-diagram" data-testid="mermaid-diagram" dangerouslySetInnerHTML={{ __html: state.svg }} />;
}
