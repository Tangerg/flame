import { registerCustomCSSVariableTheme } from "@pierre/diffs";
import { codeInk } from "@flame/ui";
import { TOKEN_KINDS } from "./tokenKinds";

const plain = "var(--foreground)";

registerCustomCSSVariableTheme("flame-code", {
  foreground: plain,
  background: "var(--surface-tertiary)",
  "token-constant": plain,
  "token-punctuation": plain,
  ...Object.fromEntries(Object.entries(TOKEN_KINDS).map(([token, kind]) => [token, codeInk[kind]])),
});
export const CODE_RENDERING = { preferredHighlighter: "shiki-js" as const, theme: "flame-code" };

/** A view that places rows before drawing them needs their exact height. */
export const codeRowHeight = (fontSize: number) => Math.round(fontSize * 1.65);

export const PIERRE_APPEARANCE = `:host {
  color-scheme: inherit;
  --diffs-font-family: var(--font-mono);
  --diffs-header-font-family: var(--font-sans);
  --diffs-font-size: var(--fs-code);
  --diffs-line-height: var(--leading-relaxed);
  --diffs-tab-size: 4;
}
[data-code] {
  font-variant-ligatures: none;
  text-spacing-trim: space-all;
  text-autospace: no-autospace;
}
[data-code] [data-line] {
  -webkit-user-select: text;
  user-select: text;
}`;

export const FIND_APPEARANCE = `:host {
  --diffs-bg-search-match-override: var(--accent-match);
  --diffs-fg-search-match-override: var(--foreground);
  --diffs-bg-search-match-current-override: var(--accent);
  --diffs-fg-search-match-current-override: var(--accent-foreground);
}`;

/** Rows end on whole pixels, so no seam shows between the fills of two of them. */
export const DIFF_APPEARANCE = `${PIERRE_APPEARANCE}
:host {
  --diffs-line-height: round(var(--fs-code) * var(--leading-relaxed), 1px);
  --diffs-addition-base: var(--success-soft-foreground);
  --diffs-deletion-base: var(--danger-soft-foreground);
  --diffs-modified-base: var(--accent-soft-foreground);
  --diffs-bg-separator-override: var(--diffs-bg);
  --diffs-gap-style: 2px solid transparent;
}
[data-background] :is([data-column-number], [data-gutter-buffer]) {
  --mix-light: 88%;
  --mix-dark: 80%;
}
[data-gutter] [data-separator=line-info-basic] [data-separator-wrapper] {
  inset-inline: 100% auto;
  inline-size: max-content;
}
[data-separator=line-info-basic] [data-separator-content] {
  color: var(--muted);
}`;
