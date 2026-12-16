const SCHEME_RE = /^[a-z][a-z0-9+.-]*:/i;
const HTTP_RE = /^https?:/i;

// isSafeUrl allows only http(s) and scheme-less relative references.
export function isSafeUrl(url: string): boolean {
  const trimmed = url.trim();
  if (trimmed === "" || trimmed.startsWith("//")) {
    return false;
  }
  if (SCHEME_RE.test(trimmed)) {
    return HTTP_RE.test(trimmed);
  }
  return true;
}

// safeUrlTransform is the react-markdown urlTransform: unsafe URLs become "".
export function safeUrlTransform(url: string): string {
  return isSafeUrl(url) ? url : "";
}

// isExternalHttpUrl is true for absolute http(s) URLs (rendered as real links).
export function isExternalHttpUrl(url: string): boolean {
  return HTTP_RE.test(url.trim());
}
