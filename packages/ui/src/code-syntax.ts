const codeAccent =
  "color-mix(in oklab, var(--accent-soft-foreground) 90%, var(--foreground))";

export const codeSyntaxColors = {
  foreground: "var(--foreground)",
  background: "var(--surface-tertiary)",
  "token-comment": "var(--muted)",
  "token-keyword": codeAccent,
  "token-string-expression": "var(--success-soft-foreground)",
  "token-string": "var(--success-soft-foreground)",
  "token-constant": codeAccent,
  "token-parameter": "var(--foreground-soft)",
  "token-function": codeAccent,
  "token-punctuation": "var(--foreground)",
  "token-link": codeAccent,
  "token-inserted": "var(--success-soft-foreground)",
  "token-deleted": "var(--danger-soft-foreground)",
};
