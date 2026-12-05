// isAbsoluteWorkspace reports whether path looks like an absolute POSIX path.
export function isAbsoluteWorkspace(path: string): boolean {
  const trimmed = path.trim();
  return trimmed.startsWith("/") && trimmed.length > 0;
}
