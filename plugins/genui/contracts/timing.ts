/**
 * Capture the opt-in once per stream. A new update resets the clock so a
 * pause between chunks is never charged to Express or to rendering.
 */
export function genuiTiming() {
  if (!performance.getEntriesByName("flame.genui", "mark").length) return;
  let start = performance.now();
  return (
    phase?:
      | "catalog"
      | "document"
      | "grammar"
      | "stream"
      | "compile"
      | "policy"
      | "project"
      | "display",
  ) => {
    const end = performance.now();
    if (phase) performance.measure("flame.genui." + phase, { start, end });
    start = end;
  };
}
