// Different WebView bridge versions reject with either strings or Errors.
export function visibleError(reason: unknown): string {
  const message =
    reason instanceof Error
      ? reason.message
      : String(reason).replace(/^Error: /, "");
  return message === "cancelled" ? "" : message;
}
