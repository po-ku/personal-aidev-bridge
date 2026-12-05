export const DEFAULT_CONTEXT_WINDOW = 200_000;

export type ContextUsageView = {
  percent: number;
  used: number;
  window: number;
};

// UsageLike accepts arctic-tern snake_case and Cursor CLI camelCase token fields.
export type UsageLike = {
  input_tokens?: number;
  output_tokens?: number;
  total_tokens?: number;
  cached_input_tokens?: number;
  cache_creation_input_tokens?: number;
  inputTokens?: number;
  outputTokens?: number;
  totalTokens?: number;
  cacheReadTokens?: number;
  cachedInputTokens?: number;
  cacheCreationInputTokens?: number;
  source?: string;
};

function firstFiniteNumber(...vals: unknown[]): number | undefined {
  for (const v of vals) {
    if (typeof v === "number" && Number.isFinite(v)) {
      return v;
    }
  }
  return undefined;
}

// normalizeUsageFields maps camelCase Cursor usage keys onto snake_case TokenUsage fields.
export function normalizeUsageFields(raw: UsageLike | null | undefined): {
  input_tokens?: number;
  output_tokens?: number;
  total_tokens?: number;
  cached_input_tokens?: number;
  cache_creation_input_tokens?: number;
  source?: string;
} | undefined {
  if (!raw || typeof raw !== "object") {
    return undefined;
  }
  const input_tokens = firstFiniteNumber(raw.input_tokens, raw.inputTokens);
  const output_tokens = firstFiniteNumber(raw.output_tokens, raw.outputTokens);
  const total_tokens = firstFiniteNumber(raw.total_tokens, raw.totalTokens);
  const cached_input_tokens = firstFiniteNumber(
    raw.cached_input_tokens,
    raw.cacheReadTokens,
    raw.cachedInputTokens,
  );
  const cache_creation_input_tokens = firstFiniteNumber(
    raw.cache_creation_input_tokens,
    raw.cacheCreationInputTokens,
  );
  const source = typeof raw.source === "string" ? raw.source : undefined;
  return {
    ...(input_tokens !== undefined ? { input_tokens } : {}),
    ...(output_tokens !== undefined ? { output_tokens } : {}),
    ...(total_tokens !== undefined ? { total_tokens } : {}),
    ...(cached_input_tokens !== undefined ? { cached_input_tokens } : {}),
    ...(cache_creation_input_tokens !== undefined ? { cache_creation_input_tokens } : {}),
    ...(source !== undefined ? { source } : {}),
  };
}

// computeContextUsage returns an approximate IDE-like context fraction (0–100).
//
// For a *single* model call, input + cacheRead ≈ prompt size. Cursor's turn
// result.usage (and session derived_session_sum) instead sum billing tokens
// across many calls, so the pair routinely exceeds the real window (hundreds
// or thousands of %). Those aggregates are not occupancy — return null rather
// than invent a capped percentage.
export function computeContextUsage(
  usage: UsageLike | null | undefined,
  window: number = DEFAULT_CONTEXT_WINDOW,
): ContextUsageView | null {
  if (!usage || window <= 0) {
    return null;
  }
  if (usage.source === "derived_session_sum") {
    return null;
  }
  const normalized = normalizeUsageFields(usage) ?? {};
  const used = (normalized.input_tokens ?? 0) + (normalized.cached_input_tokens ?? 0);
  if (used > window) {
    return null;
  }
  const percent = Math.round((used / window) * 100);
  return { percent, used, window };
}

export function formatContextUsage(view: ContextUsageView): string {
  const pctLabel = view.used > 0 && view.percent === 0 ? "<1" : String(view.percent);
  return `概算 context: ${pctLabel}% (${view.used.toLocaleString("en-US")} / ${view.window.toLocaleString("en-US")})`;
}
