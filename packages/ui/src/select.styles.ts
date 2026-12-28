import type { Select } from "@base-ui/react/select";
import * as stylex from "@stylexjs/stylex";
import { controlStyles } from "./control.styles";
import { descriptionVariants } from "./description.styles";
import { optionItemStyles } from "./option-item.styles";
import {
  optionPopupStyles,
  overlayMotion,
  overlayPlacement,
  type OverlayState,
} from "./overlay.styles";
import { color, type } from "./tokens.stylex";

// A list keeps its text and marks on the edges of its trigger.
const TEXT_START = "calc(0.75rem - var(--option-popup-inset))";
const TEXT_END = "calc(1.75rem - var(--option-popup-inset))";
const MARK_END = "calc(0.5rem - var(--option-popup-inset))";

const styles = stylex.create({
  trigger: {
    "@layer components": {
      "--select-fill": "var(--field-background, var(--default))",
      "--select-hover-fill": "var(--field-hover)",
      "--select-focus-fill": "var(--field-focus)",
      "--select-shadow": "var(--field-shadow)",
      "--select-focus-ring":
        "0 0 0 var(--ring-offset-width) var(--background), 0 0 0 calc(2px + var(--ring-offset-width)) var(--focus)",
      position: "relative",
      isolation: "isolate",
      display: "flex",
      alignItems: "center",
      minWidth: 0,
      gap: "0.5rem",
      minHeight:
        "max(var(--control-target-min, 0px), var(--control-height-md, 2.25rem))",
      borderRadius: "var(--field-radius)",
      borderStyle: "solid",
      borderWidth: "var(--field-border-width, var(--border-width))",
      borderColor: {
        default: "var(--field-border)",
        "@media (hover: hover)": { ":hover": "var(--field-border-hover)" },
        ":focus-visible": "var(--field-border-focus)",
      },
      backgroundColor: {
        default: "var(--select-fill)",
        "@media (hover: hover)": { ":hover": "var(--select-hover-fill)" },
        ":focus-visible": "var(--select-focus-fill)",
      },
      paddingInlineStart: "0.75rem",
      paddingInlineEnd: "1.75rem",
      paddingBlock:
        "min(0.5rem, max(0px, calc((var(--control-height-md, 2.25rem) - 1lh) / 2)))",
      fontSize: "0.875rem",
      lineHeight: "var(--control-line-height-sm)",
      color: "var(--field-foreground, var(--foreground))",
      boxShadow: {
        default: "var(--select-shadow)",
        ":focus:not(:focus-visible)":
          "var(--select-pointer-focus-shadow, var(--select-shadow))",
        ":focus-visible": "var(--select-focus-ring), var(--select-shadow)",
      },
      outline: "none",
      userSelect: "none",
      WebkitTapHighlightColor: "transparent",
      transition:
        "background-color 150ms ease, border-color 150ms ease, box-shadow 150ms var(--ease-out)",
      cursor: "var(--cursor-interactive)",
    },
  },
  secondary: {
    "@layer components": {
      "--select-fill": "var(--fill)",
      "--select-hover-fill": "var(--fill-hover)",
      "--select-focus-fill": "var(--fill)",
      "--select-shadow": "0 0 transparent",
    },
  },
  invalid: {
    "@layer components": {
      "--select-fill": "var(--select-focus-fill)",
      "--select-focus-ring": "0 0 0 2px var(--danger)",
      "--select-pointer-focus-shadow":
        "0 0 0 2px var(--danger), var(--select-shadow)",
      outline: "1px solid var(--danger)",
    },
  },
  value: {
    "@layer components": {
      flex: "1 1 0%",
      minWidth: 0,
      textAlign: "start",
      fontSize: "var(--field-text-size, 0.875rem)",
      lineHeight: "var(--control-line-height-sm)",
      overflowWrap: "anywhere",
      color: "currentcolor",
    },
  },
  placeholder: {
    "@layer components": {
      color: "var(--field-placeholder, var(--muted))",
    },
  },
  indicator: {
    "@layer components": {
      position: "absolute",
      insetBlock: 0,
      insetInlineEnd: "0.5rem",
      marginBlock: "auto",
      display: "flex",
      flexShrink: 0,
      alignItems: "center",
      justifyContent: "center",
      color: "var(--field-placeholder, var(--muted))",
      transition:
        "rotate 150ms cubic-bezier(0.4, 0, 0.2, 1), color 150ms cubic-bezier(0.4, 0, 0.2, 1)",
    },
  },
  openIndicator: { "@layer components": { rotate: "180deg" } },
  popup: {
    "@layer components": {
      minWidth: "var(--anchor-width)",
      // A long option wraps instead of drawing the list across the window.
      maxWidth: "min(26rem, var(--available-width))",
      maxHeight: "var(--available-height)",
      transformOrigin: "var(--transform-origin)",
      fontSize: "0.875rem",
      lineHeight: "var(--control-line-height-sm)",
      outline: "none",
    },
  },
  // Holds its width while options come and go.
  searchedPopup: {
    "@layer components": {
      width: "max(var(--anchor-width), min(20rem, var(--available-width)))",
      maxWidth: "none",
      maxHeight: "min(24rem, var(--available-height))",
    },
  },
  // Stands beside a text that is being written, not in its place.
  shortPopup: {
    "@layer components": {
      maxHeight: "min(16rem, var(--available-height))",
    },
  },
  search: {
    flexShrink: 0,
    margin: "var(--option-popup-inset)",
    borderRadius:
      "max(0px, calc(var(--option-popup-radius) - var(--option-popup-inset)))",
    "--search-field-inset": TEXT_START,
  },
  list: {
    "@layer components": {
      position: "relative",
      display: { default: "flex", ":empty": "none" },
      flexDirection: "column",
      gap: "0.25rem",
      paddingInline: "var(--option-popup-inset)",
      paddingBlock: "var(--option-popup-inset)",
      outline: "none",
    },
  },
  // What comes before and after the current choice stays in view.
  shortList: {
    "@layer components": {
      scrollPaddingBlock:
        "calc(var(--option-popup-inset) + 2 * var(--option-popup-row-height))",
    },
  },
  // The search above it brings the space between them.
  searchedList: { "@layer components": { paddingBlockStart: 0 } },
  empty: {
    display: { default: "flex", ":empty": "none" },
    alignItems: "center",
    minHeight: "var(--option-popup-row-height)",
    marginInline: "var(--option-popup-inset)",
    marginBlockEnd: "var(--option-popup-inset)",
    paddingInline: TEXT_START,
    color: color.muted,
  },
  option: {
    "@layer components": {
      flexShrink: 0,
      paddingInlineStart: TEXT_START,
      paddingInlineEnd: TEXT_END,
    },
  },
  copy: {
    flex: "1 1 auto",
    minWidth: 0,
    overflowWrap: "anywhere",
  },
  twoLines: {
    display: "-webkit-box",
    overflow: "hidden",
    WebkitBoxOrient: "vertical",
    WebkitLineClamp: 2,
  },
  detail: {
    flexShrink: 0,
    color: color.muted,
    fontVariantNumeric: "tabular-nums",
  },
  mark: {
    position: "absolute",
    top: "50%",
    insetInlineEnd: MARK_END,
    width: "1rem",
    translate: "0 -50%",
  },
});

export interface SelectVariants {
  variant?: "primary" | "secondary";
}

/** The trigger's look, which a picker with its own popup wears too. */
export function selectVariants({ variant = "primary" }: SelectVariants = {}) {
  return {
    trigger: ({
      disabled,
      invalid,
    }: { disabled?: boolean; invalid?: boolean } = {}) =>
      stylex.props(
        styles.trigger,
        variant === "secondary" && styles.secondary,
        invalid && styles.invalid,
        disabled && controlStyles.disabled,
        controlStyles.reduceTransition,
      ).className,
    value: (placeholder?: boolean, kind: "choice" | "file" = "choice") =>
      stylex.props(
        styles.value,
        kind === "choice" && styles.twoLines,
        placeholder && styles.placeholder,
      ).className,
    indicator: (open?: boolean) =>
      stylex.props(
        styles.indicator,
        open && styles.openIndicator,
        controlStyles.reduceTransition,
      ).className,
  };
}

export const selectListClasses = {
  popup: (state: OverlayState, kind?: "searched" | "short") =>
    stylex.props(
      optionPopupStyles.surface,
      styles.popup,
      kind === "searched" && styles.searchedPopup,
      kind === "short" && styles.shortPopup,
      overlayPlacement(state.side),
      overlayMotion(state),
    ).className,
  search: stylex.props(styles.search).className,
  list: stylex.props(styles.list, optionPopupStyles.list).className,
  shortList: stylex.props(styles.list, optionPopupStyles.list, styles.shortList)
    .className,
  searchedList: stylex.props(
    styles.list,
    styles.searchedList,
    optionPopupStyles.list,
  ).className,
  empty: stylex.props(styles.empty).className,
  option: ({ disabled, highlighted }: Select.Item.State, pressed: boolean) =>
    stylex.props(
      optionItemStyles.item,
      styles.option,
      highlighted && optionItemStyles.highlighted,
      pressed && !disabled && optionItemStyles.pressed,
      disabled && controlStyles.disabled,
      controlStyles.reduceTransition,
    ).className,
  copy: stylex.props(styles.copy).className,
  description: [
    descriptionVariants(),
    stylex.props(styles.twoLines).className,
  ].join(" "),
  detail: stylex.props(styles.detail, type.uiXs).className,
  mark: stylex.props(styles.mark).className,
};
