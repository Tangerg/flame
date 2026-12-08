import * as stylex from "@stylexjs/stylex";
const styles = stylex.create({
  base: {
    "@layer components": {
      position: "relative",
    },
  },
  body: {
    "@layer components": {
      padding: "0.5rem",
    },
  },
  content: {
    "@layer components": {
      opacity: 0,
      height: "var(--collapsible-panel-height)",
      overflow: "clip",
      transition:
        "height 200ms var(--ease-out-quad), opacity 200ms var(--ease-out)",
      transitionProperty: {
        ':is([data-motion="off"], [data-motion="off"] *, [data-reduce-motion="true"], [data-reduce-motion="true"] *)':
          "none",
        "@media (prefers-reduced-motion: reduce)": "none",
      },
    },
  },
  indicator: {
    "@layer components": {
      marginInlineStart: "auto",
      width: "1rem",
      height: "1rem",
      flexShrink: 0,
      color: "inherit",
      transitionProperty: {
        ':is([data-motion="off"], [data-motion="off"] *, [data-reduce-motion="true"], [data-reduce-motion="true"] *)':
          "none",
        "@media (prefers-reduced-motion: reduce)": "none",
      },
      transitionTimingFunction: "cubic-bezier(0.4, 0, 0.2, 1)",
      transitionDuration: "250ms",
    },
  },
  trigger: {
    "@layer components": {
      cursor: {
        default: "var(--cursor-interactive)",
        ":disabled": "var(--cursor-disabled)",
        ':is([aria-disabled="true"])': "var(--cursor-disabled)",
      },
      display: "inline-block",
      "-webkit-tap-highlight-color": "transparent",
      boxShadow: {
        ":focus-visible":
          "0 0 0 var(--ring-offset-width) var(--background), 0 0 0 calc(2px + var(--ring-offset-width)) var(--focus)",
      },
      outlineStyle: {
        ":focus-visible": "none",
      },
      opacity: {
        ":disabled": "var(--disabled-opacity)",
        ':is([aria-disabled="true"])': "var(--disabled-opacity)",
      },
      pointerEvents: {
        ":disabled": "none",
        ':is([aria-disabled="true"])': "none",
      },
    },
  },
  expanded: {
    "@layer components": {
      willChange: "height, opacity",
      opacity: 1,
    },
  },
  collapsed: {
    "@layer components": {
      height: 0,
      opacity: 0,
    },
  },
  rotated: {
    "@layer components": {
      rotate: "-180deg",
    },
  },
});
export function disclosureVariants() {
  return {
    base: () => stylex.props(styles.base).className,
    body: () => stylex.props(styles.body).className,
    bodyInner: () => stylex.props().className,
    content: (state: {
      open: boolean;
      transitionStatus?: "starting" | "ending" | "idle";
    }) =>
      stylex.props(
        styles.content,
        state.open && state.transitionStatus !== "starting" && styles.expanded,
        state.transitionStatus === "starting" ||
          (state.transitionStatus === "ending" && styles.collapsed),
      ).className,
    heading: () => stylex.props().className,
    indicator: (open?: boolean) =>
      stylex.props(styles.indicator, open && styles.rotated).className,
    trigger: () => stylex.props(styles.trigger).className,
  };
}
