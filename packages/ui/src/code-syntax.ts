const codeAccent =
  "color-mix(in oklab, var(--accent-soft-foreground) 90%, var(--foreground))";

// The accent's complement at the same lightness, so a custom accent keeps both inks apart.
const codeName =
  "color-mix(in oklab, oklch(from var(--accent-soft-foreground) l calc(c * 0.8) calc(h + 195)) 82%, var(--foreground))";

export const codeSyntaxColors = {
  foreground: "var(--foreground)",
  background: "var(--surface-tertiary)",
  "token-comment": "var(--muted)",
  "token-keyword": codeAccent,
  "token-string-expression": "var(--success-soft-foreground)",
  "token-string": "var(--success-soft-foreground)",
  "token-constant": "var(--foreground)",
  "token-parameter": "var(--foreground-soft)",
  "token-function": codeName,
  "token-punctuation": "var(--foreground)",
  "token-link": codeAccent,
  "token-inserted": "var(--success-soft-foreground)",
  "token-deleted": "var(--danger-soft-foreground)",
};
