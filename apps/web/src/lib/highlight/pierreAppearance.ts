import { registerCustomCSSVariableTheme } from "@pierre/diffs";
import { codeSyntaxColors } from "@flame/ui";

registerCustomCSSVariableTheme("flame-code", codeSyntaxColors);
export const CODE_RENDERING = { preferredHighlighter: "shiki-js" as const, theme: "flame-code" };

export const PIERRE_APPEARANCE = `:host {
  color-scheme: inherit;
  --diffs-font-family: var(--font-mono);
  --diffs-header-font-family: var(--font-sans);
  --diffs-font-size: var(--fs-code);
  --diffs-line-height: var(--leading-relaxed);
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
