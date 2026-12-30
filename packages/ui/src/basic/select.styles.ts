import type { Select } from "@base-ui/react/select";
import * as stylex from "@stylexjs/stylex";
import { controlStyles } from "../control.styles";
import { fieldFace, type FieldCondition } from "./field-face.styles";
import { optionItem } from "./option-item.styles";
import {
  optionPopupStyles,
  overlayMotion,
  type OverlayState,
} from "../overlay.styles";
import { color, layout, motion, radius, space, type } from "../tokens.stylex";

// A list keeps its text and marks on the edges of its trigger.
const TEXT_START = `calc(${space.s3} - ${layout.menuInset})`;
const TEXT_END = `calc(${space.s7} - ${layout.menuInset})`;
const MARK_END = `calc(${space.s2} - ${layout.menuInset})`;

const styles = stylex.create({
  trigger: {
    "@layer components": {
      position: "relative",
      display: "flex",
      alignItems: "center",
      minWidth: 0,
      gap: space.s2,
      minHeight: layout.controlHeight,
      paddingInlineStart: space.s3,
      paddingInlineEnd: space.s7,
      paddingBlock: "max(0px, (var(--control-height-md) - 1lh) / 2)",
      userSelect: "none",
      cursor: "var(--cursor-interactive)",
    },
  },
  value: {
    "@layer components": {
      flex: "1 1 0%",
      minWidth: 0,
      textAlign: "start",
      overflowWrap: "anywhere",
    },
  },
  placeholder: {
    "@layer components": { color: "var(--field-placeholder)" },
  },
  indicator: {
    "@layer components": {
      position: "absolute",
      insetBlock: 0,
      insetInlineEnd: space.s2,
      marginBlock: "auto",
      display: "flex",
      flexShrink: 0,
      alignItems: "center",
      justifyContent: "center",
      color: "var(--field-placeholder)",
      transitionProperty: "rotate",
      transitionDuration: motion.fast,
      transitionTimingFunction: motion.easeOut,
    },
  },
  openIndicator: { "@layer components": { rotate: "180deg" } },
  popup: {
    "@layer components": {
      minWidth: "var(--anchor-width)",
      // A long option wraps instead of drawing the list across the window.
      maxWidth: "min(26rem, var(--available-width))",
      maxHeight: "var(--available-height)",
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
    margin: layout.menuInset,
    borderRadius: radius.menu,
    "--search-field-inset": TEXT_START,
  },
  list: {
    "@layer components": {
      position: "relative",
      display: { default: "flex", ":empty": "none" },
      flexDirection: "column",
      gap: space.s1,
      padding: layout.menuInset,
      outline: "none",
    },
  },
  // What comes before and after the current choice stays in view.
  shortList: {
    "@layer components": {
      scrollPaddingBlock: `calc(${layout.menuInset} + 2 * ${layout.menuRowHeight})`,
    },
  },
  // The search above it brings the space between them.
  searchedList: { "@layer components": { paddingBlockStart: 0 } },
  empty: {
    display: { default: "flex", ":empty": "none" },
    alignItems: "center",
    minHeight: layout.menuRowHeight,
    marginInline: layout.menuInset,
    marginBlockEnd: layout.menuInset,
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
    translate: "0 -50%",
  },
});

/** What opens a choice, which a picker with its own popup wears too. */
export const selectClasses = {
  trigger: (condition: FieldCondition) =>
    stylex.props(fieldFace(condition), styles.trigger).className,
  value: (placeholder?: boolean, kind: "choice" | "file" = "choice") =>
    stylex.props(
      styles.value,
      kind === "choice" && styles.twoLines,
      placeholder && styles.placeholder,
    ).className,
  indicator: (open?: boolean) =>
    stylex.props(styles.indicator, open && styles.openIndicator).className,
};

export const selectListClasses = {
  popup: (state: OverlayState, kind?: "searched" | "short") =>
    stylex.props(
      optionPopupStyles.surface,
      styles.popup,
      kind === "searched" && styles.searchedPopup,
      kind === "short" && styles.shortPopup,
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
  option: (state: Select.Item.State, pressed: boolean) =>
    stylex.props(optionItem(state, pressed), styles.option).className,
  copy: stylex.props(styles.copy).className,
  description: stylex.props(controlStyles.description, styles.twoLines)
    .className,
  detail: stylex.props(styles.detail, type.uiXs).className,
  mark: stylex.props(styles.mark).className,
};
