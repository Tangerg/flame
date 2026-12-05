export function fontStack(family: string, kind: "sans" | "mono"): string {
  const fallback = `var(--font-${kind}-default)`;
  if (!family) return fallback;
  const name = family.replace(/["\\]/g, "\\$&").replace(/[\n\r\f]/g, "\\a ");
  return `"${name}", ${fallback}`;
}
