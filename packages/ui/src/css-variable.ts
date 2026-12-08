// Theme timing variables are read once per document: themes set them statically, not per frame.
const cache = new Map<string, number | undefined>();

export function cssTime(name: string): number | undefined {
  if (typeof document === "undefined") return undefined;
  if (cache.has(name)) return cache.get(name);
  const raw = getComputedStyle(document.documentElement)
    .getPropertyValue(name)
    .trim();
  const value = raw.endsWith("ms")
    ? Number.parseFloat(raw)
    : raw.endsWith("s")
      ? Number.parseFloat(raw) * 1000
      : undefined;
  const time = Number.isFinite(value) ? value : undefined;
  cache.set(name, time);
  return time;
}
