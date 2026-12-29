/**
 * A local User Timing trace is opt-in. Use numeric boundaries so concurrent
 * component openings never read one another's marks or expose identities.
 */
export function componentTiming() {
  if (!performance.getEntriesByName("flame.components", "mark").length) return;
  let start = performance.now();
  return (
    phase:
      "connect" | "queue" | "admit" | "module" | "asset" | "read" | "acquire" | "delegate" | "draw",
  ) => {
    const end = performance.now();
    performance.measure("flame.component." + phase, { start, end });
    start = end;
  };
}
