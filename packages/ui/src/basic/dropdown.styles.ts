import * as stylex from "@stylexjs/stylex";
import { OVERLAY_SURFACE } from "../control-surface";
import { controlStyles } from "../control.styles";
import {
  optionPopupStyles,
  overlayMotion,
  type OverlayState,
} from "./overlay.styles";
import { popup } from "./popup.stylex";
import {
  color,
  fontSize,
  layout,
  space,
  surface,
  weight,
} from "../tokens.stylex";
import { optionItem } from "./option-item.styles";

const styles = stylex.create({
  popover: {
    "@layer components": {
      minWidth: `min(13.75rem, ${popup.width})`,
      maxWidth: `min(24rem, ${popup.width})`,
      maxHeight: popup.height,
    },
  },
  menu: {
    "@layer components": {
      position: "relative",
      display: "flex",
      flexDirection: "column",
      gap: space.s0_5,
      padding: layout.menuInset,
    },
  },
  section: {
    "@layer components": {
      display: "flex",
      flexDirection: "column",
      gap: space.s0_5,
    },
  },
  header: {
    "@layer components": {
      paddingInline: space.s2,
      paddingTop: space.s1_5,
      paddingBottom: space.s1,
      color: color.muted,
      fontSize: fontSize.uiXs,
      fontWeight: weight.medium,
      lineHeight: "var(--control-line-height-xs)",
    },
  },
  separator: {
    "@layer components": {
      flexShrink: 0,
      height: 1,
      marginInline: space.s2,
      backgroundColor: surface.separator,
    },
  },
  danger: { "@layer components": { color: color.dangerSoftForeground } },
  shortcut: { "@layer components": { marginInlineStart: "auto" } },
  // At the end of the first line, whether the row has one or more.
  mark: {
    "@layer components": {
      marginInlineStart: "auto",
      marginBlock: "calc((1lh - var(--icon-md)) / 2)",
    },
  },
  submenu: { "@layer components": { color: color.muted } },
});

export const dropdownClasses = {
  popover: (state: OverlayState, instantExit?: boolean) =>
    stylex.props(
      OVERLAY_SURFACE.face,
      optionPopupStyles.surface,
      styles.popover,
      !(instantExit && state.transitionStatus === "ending") &&
        overlayMotion(state),
    ).className,
  menu: stylex.props(styles.menu, optionPopupStyles.list).className,
  section: stylex.props(styles.section).className,
  header: stylex.props(styles.header).className,
  separator: stylex.props(styles.separator).className,
  item: (
    state: Parameters<typeof optionItem>[0],
    pressed: boolean,
    variant?: "danger",
  ) =>
    stylex.props(optionItem(state, pressed), variant && styles[variant])
      .className,
  shortcut: stylex.props(styles.shortcut).className,
  check: (selected: boolean) =>
    stylex.props(
      styles.mark,
      controlStyles.checkmark,
      selected && controlStyles.checked,
    ).className,
  submenu: stylex.props(styles.mark, styles.submenu).className,
};
