import * as stylex from "@stylexjs/stylex";
const styles = stylex.create({
  base: {
    "@layer components": {
      position: "relative",
    },
  },
  body: {
    "@layer components": {
      // The heading above has no inline padding either, so both start on one edge.
      paddingBlock: "0.5rem",
    },
  },
  content: {
    "@layer components": {
      opacity: 1,
      height: "var(--collapsible-panel-height)",
      // Only the animated axis clips, so rows inside can still bleed their fills sideways.
      overflowX: "visible",
      overflowY: "clip",
      transition: {
        default:
          "height var(--dur-med) var(--ease-state), opacity var(--dur-fast) var(--ease-out)",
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
      color: "var(--disclosure-indicator, inherit)",
      transition: {
        default:
          "rotate var(--dur-fast) var(--ease-state), color var(--dur-color) var(--ease-state)",
        ':is([data-motion="off"], [data-motion="off"] *, [data-reduce-motion="true"], [data-reduce-motion="true"] *)':
          "none",
        "@media (prefers-reduced-motion: reduce)": "none",
      },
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
    // Base UI measures the open height after open becomes false, before ending.
    content: ({
      transitionStatus,
    }: {
      transitionStatus?: "starting" | "ending" | "idle";
    }) =>
      stylex.props(
        styles.content,
        (transitionStatus === "starting" || transitionStatus === "ending") &&
          styles.collapsed,
      ).className,
    heading: () => stylex.props().className,
    indicator: (open?: boolean) =>
      stylex.props(styles.indicator, open && styles.rotated).className,
    trigger: () => stylex.props(styles.trigger).className,
  };
}
