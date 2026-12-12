import * as stylex from "@stylexjs/stylex";
import { optionPopupStyles } from "./overlay.styles";
const styles = stylex.create({
  base: {
    "@layer components": {
      position: "relative",
      width: {
        default: "100%",
        ':where(*) [data-slot="separator"][data-orientation="horizontal"]':
          "94%",
      },
      padding: "var(--option-popup-inset, 0.25rem)",
      marginTop: {
        ":where(*) > * + *": "0.25rem",
      },
      marginInlineStart: {
        ':where(*) [data-slot="separator"][data-orientation="horizontal"]':
          "3%",
      },
    },
  },
});
export interface ListBoxVariants {
  variant?: "danger" | "default";
}
export function listboxVariants() {
  return stylex.props(styles.base, optionPopupStyles.list).className;
}
