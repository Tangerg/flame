import * as stylex from "@stylexjs/stylex";
import { controlStyles } from "../control.styles";
const styles = stylex.create({
  root: {
    "@layer components": {
      display: "flex",
      gap: "0.5rem",
    },
  },
  horizontal: {
    "@layer components": {
      flexDirection: "column",
    },
  },
  vertical: {
    "@layer components": {
      flexDirection: "row",
    },
  },
  listContainer: {
    "@layer components": {
      position: "relative",
      backgroundColor: "var(--fill)",
      borderRadius: "calc(var(--radius) * 2.5)",
      display: {
        ':has(> :is([data-left-scroll="true"], [data-left-right-scroll="true"], [data-top-scroll="true"], [data-top-bottom-scroll="true"])) > [data-tabs-scroll="prev"]':
          "inline-flex",
        ':has(> :is([data-right-scroll="true"], [data-left-right-scroll="true"], [data-bottom-scroll="true"], [data-top-bottom-scroll="true"])) > [data-tabs-scroll="next"]':
          "inline-flex",
      },
    },
  },
  underlineContainer: {
    "@layer components": {
      backgroundColor: "transparent",
      borderRadius: 0,
      borderColor: "var(--border)",
      borderStyle: "solid",
    },
  },
  underlineHorizontal: {
    "@layer components": {
      borderBlockEndWidth: 1,
    },
  },
  underlineVertical: {
    "@layer components": {
      borderInlineStartWidth: 1,
    },
  },
  scrollerHorizontal: {
    "@layer components": {
      "--scroll-shadow-clear": "1.25rem",
      scrollPaddingInline: "2.5rem",
    },
  },
  scrollerVertical: {
    "@layer components": {
      height: "100%",
    },
  },
  scroll: {
    "@layer components": {
      position: "absolute",
      zIndex: 2,
      display: "none",
      width: "1rem",
      height: "1rem",
      cursor: "var(--cursor-interactive)",
      alignItems: "center",
      justifyContent: "center",
      borderRadius: "50%",
      borderWidth: 0,
      backgroundColor: "transparent",
      padding: 0,
      color: "var(--foreground)",
      outline: "none",
      transition: "opacity 150ms var(--ease-smooth)",
      opacity: {
        "@media (hover: hover)": {
          ":hover": 0.7,
        },
      },
      boxShadow: {
        ":focus-visible":
          "0 0 0 var(--ring-offset-width) var(--background), 0 0 0 calc(2px + var(--ring-offset-width)) var(--focus)",
      },
    },
  },
  scrollHorizontal: {
    "@layer components": {
      top: "50%",
      translate: "0 -50%",
      rotate: {
        ":dir(rtl)": "180deg",
      },
    },
  },
  scrollVertical: {
    "@layer components": {
      left: "50%",
      translate: "-50% 0",
    },
  },
  prevHorizontal: {
    "@layer components": {
      insetInlineStart: "0.25rem",
    },
  },
  nextHorizontal: {
    "@layer components": {
      insetInlineEnd: "0.25rem",
    },
  },
  prevVertical: {
    "@layer components": {
      top: "0.25rem",
    },
  },
  nextVertical: {
    "@layer components": {
      bottom: "0.25rem",
    },
  },
  list: {
    "@layer components": {
      display: "inline-flex",
      padding: "0.25rem",
    },
  },
  listHorizontal: {
    "@layer components": {
      width: "max-content",
      minWidth: "100%",
      flexDirection: "row",
    },
  },
  listVertical: {
    "@layer components": {
      flexDirection: "column",
      gap: "0.25rem",
    },
  },
  listUnderline: {
    "@layer components": {
      padding: 0,
    },
  },
  tab: {
    "@layer components": {
      position: "relative",
      display: "flex",
      width: "100%",
      height: "2rem",
      alignItems: "center",
      justifyContent: "center",
      borderRadius: "var(--radius-3xl)",
      paddingInline: "1rem",
      textAlign: "center",
      fontSize: "0.875rem",
      lineHeight: "var(--control-line-height-sm)",
      fontWeight: 500,
      color: "var(--muted)",
      outline: "none",
      WebkitTapHighlightColor: "transparent",
      zIndex: 1,
      cursor: "var(--cursor-interactive)",
      transition:
        "color 150ms var(--ease-smooth), background-color 150ms var(--ease-smooth), box-shadow 150ms var(--ease-out), opacity 150ms var(--ease-smooth)",
      boxShadow: {
        ":focus-visible":
          "0 0 0 var(--ring-offset-width) var(--background), 0 0 0 calc(2px + var(--ring-offset-width)) var(--focus)",
      },
    },
  },
  tabVertical: {
    "@layer components": {
      minWidth: "5rem",
    },
  },
  tabStart: {
    "@layer components": {
      justifyContent: "start",
      textAlign: "start",
    },
  },
  tabEnd: {
    "@layer components": {
      justifyContent: "end",
      textAlign: "end",
    },
  },
  tabUnderline: {
    "@layer components": {
      borderRadius: 0,
    },
  },
  // It holds the sliding indicator, which passes behind the names of the others.
  active: {
    "@layer components": {
      zIndex: 0,
      color: "var(--segment-foreground)",
    },
  },
  activeUnderline: {
    "@layer components": {
      color: "var(--foreground)",
    },
  },
  hover: {
    "@layer components": {
      opacity: {
        "@media (hover: hover)": {
          ":hover": 0.7,
        },
      },
    },
  },
  panel: {
    "@layer components": {
      width: "100%",
      padding: "0.5rem",
      outline: "none",
    },
  },
  panelVertical: {
    "@layer components": {
      marginInlineStart: "1rem",
    },
  },
  panelHorizontal: {
    "@layer components": {
      marginBlockStart: "1rem",
    },
  },
  panelEnding: {
    "@layer components": {
      position: "absolute",
      insetInlineStart: 0,
      top: 0,
    },
  },
  indicator: {
    "@layer components": {
      position: "absolute",
      insetInlineStart: 0,
      top: 0,
      width: "100%",
      height: "100%",
      borderRadius: "var(--radius-3xl)",
      backgroundColor: "var(--segment)",
      boxShadow: "var(--surface-shadow)",
      zIndex: -1,
      transitionDuration: "250ms",
      transitionProperty: "translate, width, height",
      transitionTimingFunction: "var(--ease-out-fluid)",
    },
  },
  indicatorUnderline: {
    "@layer components": {
      borderRadius: 0,
      backgroundColor: "var(--accent)",
      boxShadow: "none",
    },
  },
  indicatorHorizontal: {
    "@layer components": {
      top: "auto",
      bottom: 0,
      height: "0.125rem",
    },
  },
  indicatorVertical: {
    "@layer components": {
      width: "0.125rem",
    },
  },
});
export interface TabsVariants {
  align?: "start" | "center" | "end";
  variant?: "primary" | "secondary";
}
export function tabsVariants(
  { align = "center", variant }: TabsVariants,
  vertical: boolean,
) {
  const alignment =
    align === "start"
      ? styles.tabStart
      : align === "end"
        ? styles.tabEnd
        : undefined;
  const secondary = variant === "secondary";
  return {
    base: () =>
      stylex.props(styles.root, vertical ? styles.vertical : styles.horizontal)
        .className,
    tabList: (container: boolean) =>
      stylex.props(
        styles.list,
        vertical ? styles.listVertical : styles.listHorizontal,
        container && secondary && styles.listUnderline,
      ).className,
    tabListContainer: () =>
      stylex.props(
        styles.listContainer,
        secondary && styles.underlineContainer,
        secondary &&
          (vertical ? styles.underlineVertical : styles.underlineHorizontal),
      ).className,
    scroller: () =>
      stylex.props(
        vertical ? styles.scrollerVertical : styles.scrollerHorizontal,
      ).className,
    scrollPrev: () =>
      stylex.props(
        styles.scroll,
        vertical
          ? [styles.scrollVertical, styles.prevVertical]
          : [styles.scrollHorizontal, styles.prevHorizontal],
        controlStyles.reduceTransition,
      ).className,
    scrollNext: () =>
      stylex.props(
        styles.scroll,
        vertical
          ? [styles.scrollVertical, styles.nextVertical]
          : [styles.scrollHorizontal, styles.nextHorizontal],
        controlStyles.reduceTransition,
      ).className,
    tab: (
      {
        active,
        disabled,
      }: {
        active: boolean;
        disabled: boolean;
      },
      container: boolean,
    ) => {
      const underline = container && secondary;
      return stylex.props(
        styles.tab,
        alignment,
        vertical && styles.tabVertical,
        underline && styles.tabUnderline,
        active && (underline ? styles.activeUnderline : styles.active),
        !active && !disabled && styles.hover,
        disabled && controlStyles.disabled,
        controlStyles.reduceTransition,
      ).className;
    },
    tabPanel: (ending: boolean) =>
      stylex.props(
        styles.panel,
        vertical ? styles.panelVertical : styles.panelHorizontal,
        ending && styles.panelEnding,
      ).className,
    tabIndicator: (container: boolean) =>
      stylex.props(
        styles.indicator,
        container &&
          secondary && [
            styles.indicatorUnderline,
            vertical ? styles.indicatorVertical : styles.indicatorHorizontal,
          ],
        controlStyles.reduceTransition,
      ).className,
  };
}
