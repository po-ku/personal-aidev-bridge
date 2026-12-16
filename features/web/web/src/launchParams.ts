export type LaunchParams = {
  workDir: string | null;
  sessionId: string | null;
  markdown: string | null;
};

// parseLaunchParams reads work_dir, session and md (workspace-relative markdown path) from a query string.
// Accepts location.search ("?...") or a raw query without the leading "?".
export function parseLaunchParams(search: string): LaunchParams {
  const raw = search.startsWith("?") ? search.slice(1) : search;
  const params = new URLSearchParams(raw);
  const workDir = params.get("work_dir");
  const sessionId = params.get("session");
  const markdown = params.get("md");
  return {
    workDir: workDir && workDir.length > 0 ? workDir : null,
    sessionId: sessionId && sessionId.length > 0 ? sessionId : null,
    markdown: markdown && markdown.length > 0 ? markdown : null,
  };
}

// clearLaunchParamsFromHistory drops search/hash from the current history entry.
export function clearLaunchParamsFromHistory(): void {
  const path = window.location.pathname || "/";
  window.history.replaceState({}, "", path);
}
