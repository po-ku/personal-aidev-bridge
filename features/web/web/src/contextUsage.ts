export const DEFAULT_CONTEXT_WINDOW = 200_000;

export type ContextUsageView = {
  percent: number;
  used: number;
  window: number;
};

// computeContextUsage returns an approximate IDE-like context fraction.
// Numerator is input + cache-read tokens; denominator is a configured window.
export function computeContextUsage(
  usage: { input_tokens?: number; cached_input_tokens?: number } | null | undefined,
  window: number = DEFAULT_CONTEXT_WINDOW,
): ContextUsageView | null {
  if (!usage || window <= 0) {
    return null;
  }
  const used = (usage.input_tokens ?? 0) + (usage.cached_input_tokens ?? 0);
  const percent = Math.round((used / window) * 100);
  return { percent, used, window };
}

export function formatContextUsage(view: ContextUsageView): string {
  return `概算 context: ${view.percent}% (${view.used.toLocaleString("en-US")} / ${view.window.toLocaleString("en-US")})`;
}
