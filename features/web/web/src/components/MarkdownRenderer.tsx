import type { ComponentProps } from "react";
import ReactMarkdown, { type Components, type ExtraProps } from "react-markdown";
import remarkGfm from "remark-gfm";
import { isExternalHttpUrl, safeUrlTransform } from "../markdownUrl";
import { MermaidBlock } from "./MermaidBlock";

export type MarkdownRendererProps = { source: string };

function isMermaidClass(className: unknown): boolean {
  if (Array.isArray(className)) {
    return className.includes("language-mermaid");
  }
  return typeof className === "string" && /language-mermaid/.test(className);
}

const mdComponents: Components = {
  a({ href, children }: ComponentProps<"a">) {
    if (href && isExternalHttpUrl(href)) {
      return (
        <a href={href} target="_blank" rel="noopener noreferrer">
          {children}
        </a>
      );
    }
    return <span className="md-link-disabled">{children}</span>;
  },
  img({ alt }: ComponentProps<"img">) {
    return (
      <span className="md-image-placeholder" data-testid="md-image-placeholder">
        [画像{alt ? `: ${alt}` : ""}]
      </span>
    );
  },
  pre({ node, children }: ComponentProps<"pre"> & ExtraProps) {
    const first = node?.children?.[0];
    if (first?.type === "element" && first.tagName === "code" && isMermaidClass(first.properties?.className)) {
      return <>{children}</>;
    }
    return <pre>{children}</pre>;
  },
  code({ className, children }: ComponentProps<"code">) {
    if (isMermaidClass(className)) {
      return <MermaidBlock source={String(children).replace(/\n$/, "")} />;
    }
    return <code className={className}>{children}</code>;
  },
};

// MarkdownRenderer renders GFM markdown as HTML. Raw HTML is never interpreted
// (react-markdown shows it as text without rehype-raw), unsafe URLs are blanked,
// images are not loaded, and mermaid fences become diagrams.
export function MarkdownRenderer({ source }: MarkdownRendererProps) {
  return (
    <div className="md-rendered" data-testid="md-rendered">
      <ReactMarkdown remarkPlugins={[remarkGfm]} urlTransform={safeUrlTransform} components={mdComponents}>
        {source}
      </ReactMarkdown>
    </div>
  );
}
