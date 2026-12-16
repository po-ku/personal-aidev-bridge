export type BodySegment =
  | { kind: "text"; text: string }
  | { kind: "mdpath"; text: string; path: string };

// Token chars exclude whitespace, quotes, brackets and markdown emphasis so that
// `docs/a.md`, **docs/a.md** and [x](docs/a.md) yield a clean path. The lookahead
// rejects .mdx / .md.bak / .md-old.
const MD_TOKEN_RE = /[^\s"'`<>()[\]{}*|,;:!?]+\.md(?![\w-]|\.\w)/gi;

const EXCLUDED_SEGMENTS = new Set([".git", "node_modules"]);

// normalizeMdPath returns a workspace-relative path, or null when the token must not be linked.
function normalizeMdPath(token: string, workDir: string): string | null {
  let path = token;
  if (path.startsWith("/")) {
    const prefix = workDir.endsWith("/") ? workDir : `${workDir}/`;
    if (!workDir || !path.startsWith(prefix)) {
      return null;
    }
    path = path.slice(prefix.length);
  }
  while (path.startsWith("./")) {
    path = path.slice(2);
  }
  if (path === "" || path.includes("://") || path.startsWith("~") || path.startsWith("@")) {
    return null;
  }
  for (const seg of path.split("/")) {
    if (seg === ".." || seg === "" || EXCLUDED_SEGMENTS.has(seg)) {
      return null;
    }
  }
  return path;
}

// splitMarkdownPaths splits chat text into plain text and linkable workspace-relative .md paths.
// Joining every segment's text always reproduces the input.
export function splitMarkdownPaths(content: string, workDir: string): BodySegment[] {
  const segments: BodySegment[] = [];
  let last = 0;
  const pushText = (text: string) => {
    if (text === "") {
      return;
    }
    const prev = segments[segments.length - 1];
    if (prev && prev.kind === "text") {
      prev.text += text;
    } else {
      segments.push({ kind: "text", text });
    }
  };

  for (const m of content.matchAll(MD_TOKEN_RE)) {
    const start = m.index ?? 0;
    const token = m[0];
    pushText(content.slice(last, start));
    const path = normalizeMdPath(token, workDir);
    if (path === null) {
      pushText(token);
    } else {
      segments.push({ kind: "mdpath", text: token, path });
    }
    last = start + token.length;
  }
  pushText(content.slice(last));
  return segments;
}
