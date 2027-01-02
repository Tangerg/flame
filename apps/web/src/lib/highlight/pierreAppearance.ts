import { registerCustomCSSVariableTheme } from "@pierre/diffs";
import { codeInk } from "@flame/ui";
import { TOKEN_KINDS } from "./tokenKinds";
import { color, font, fontSize, leading, surface } from "@flame/ui/tokens.stylex";

const plain = color.foreground;

registerCustomCSSVariableTheme("flame-code", {
  foreground: plain,
  background: surface.surfaceTertiary,
  "token-constant": plain,
  "token-punctuation": plain,
  ...Object.fromEntries(Object.entries(TOKEN_KINDS).map(([token, kind]) => [token, codeInk[kind]])),
});
export const CODE_RENDERING = { preferredHighlighter: "shiki-js" as const, theme: "flame-code" };

/** A view that places rows before drawing them needs their exact height. */
export const codeRowHeight = (size: number) => Math.round(size * 1.65);

/** WebKit keeps the document's colors of a selection out of a shadow root. */
export const PIERRE_APPEARANCE = `:host {
  color-scheme: inherit;
  --diffs-font-family: ${font.mono};
  --diffs-header-font-family: ${font.sans};
  --diffs-font-size: ${fontSize.code};
  --diffs-line-height: ${leading.relaxed};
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
}
::selection {
  color: ${color.foreground};
  background: ${surface.selection};
}`;

export const FIND_APPEARANCE = `:host {
  --diffs-bg-search-match-override: ${surface.match};
  --diffs-fg-search-match-override: ${color.foreground};
  --diffs-bg-search-match-current-override: ${surface.accent};
  --diffs-fg-search-match-current-override: ${color.accentForeground};
}`;

/** Rows end on whole pixels, so no seam shows between the fills of two of them. */
export const DIFF_APPEARANCE = `${PIERRE_APPEARANCE}
:host {
  --diffs-line-height: round(${fontSize.code} * ${leading.relaxed}, 1px);
  --diffs-addition-base: ${color.successSoftForeground};
  --diffs-deletion-base: ${color.dangerSoftForeground};
  --diffs-modified-base: ${color.accentSoftForeground};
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
  color: ${color.muted};
}`;
