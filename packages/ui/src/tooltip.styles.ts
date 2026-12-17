import * as stylex from "@stylexjs/stylex";
import { controlStyles } from "./control.styles";
import { overlayArrowPlacement, type OverlayState } from "./overlay.styles";
const styles = stylex.create({
  base: {
    "@layer components": {
      maxWidth: "min(20rem, var(--available-width))",
      transformOrigin: "var(--transform-origin)",
      backgroundColor: "var(--overlay)",
      color: "var(--overlay-foreground)",
      paddingBlock: "0.375rem",
      paddingInline: "0.625rem",
      fontSize: ".75rem",
      lineHeight: "var(--control-line-height-xs)",
      overflowWrap: "anywhere",
      borderRadius: "var(--radius)",
      boxShadow: "var(--overlay-shadow)",
      transitionProperty: {
        default: "opacity, scale",
        ':is([data-motion="off"] *, [data-reduce-motion="true"] *)': "none",
        "@media (prefers-reduced-motion: reduce)": "none",
      },
      transitionDuration: "var(--dur-fast, 140ms)",
      transitionTimingFunction: "var(--ease-out)",
      outline: { "@media (forced-colors: active)": "1px solid CanvasText" },
      stroke: {
        ':where(*) [data-slot="overlay-arrow"]': "var(--border)",
        "@supports (color: color-mix(in lab, red, red))": {
          ':where(*) [data-slot="overlay-arrow"]':
            "color-mix(in oklab, var(--border) 40%, transparent)",
        },
      },
      fill: {
        ':where(*) [data-slot="overlay-arrow"]': "var(--overlay)",
      },
      rotate: {
        ':where(*) [data-slot="overlay-arrow"]':
          "var(--overlay-arrow-rotation, none)",
      },
      display: {
        ':where(*) [data-slot="tooltip-arrow"]': "flex",
      },
      width: {
        ':where(*) [data-slot="tooltip-arrow"]': "0.75rem",
      },
      height: {
        ':where(*) [data-slot="tooltip-arrow"]': "0.75rem",
      },
      top: {
        ':where(*) [data-slot="tooltip-arrow"]':
          "var(--overlay-arrow-top, auto)",
      },
      bottom: {
        ':where(*) [data-slot="tooltip-arrow"]':
          "var(--overlay-arrow-bottom, auto)",
      },
      left: {
        ':where(*) [data-slot="tooltip-arrow"]':
          "var(--overlay-arrow-left, auto)",
      },
      right: {
        ':where(*) [data-slot="tooltip-arrow"]':
          "var(--overlay-arrow-right, auto)",
      },
    },
  },
  hidden: {
    "@layer components": {
      opacity: 0,
      scale: "0.97",
    },
  },
  closing: {
    "@layer components": { transitionDuration: "90ms" },
  },
  instant: {
    "@layer components": { transitionProperty: "none" },
  },
  command: {
    "@layer components": {
      display: "inline-flex",
      alignItems: "center",
      gap: "0.75rem",
    },
  },
  shortcut: {
    "@layer components": {
      fontSize: "inherit",
      height: "auto",
      paddingInline: 0,
      lineHeight: "inherit",
      color: "var(--muted)",
    },
  },
  trigger: {
    "@layer components": {
      display: "inline-block",
      transition:
        "color 150ms var(--ease-smooth), background-color 150ms var(--ease-smooth), box-shadow 150ms var(--ease-out)",
      transitionProperty: {
        ':is([data-reduce-motion="true"], [data-reduce-motion="true"] *)':
          "none",
        "@media (prefers-reduced-motion: reduce)": {
          ':not(:is([data-reduce-motion="true"], [data-reduce-motion="true"] *))':
            "none",
        },
      },
      boxShadow: {
        ":focus-visible":
          "0 0 0 var(--ring-offset-width) var(--background), 0 0 0 calc(2px + var(--ring-offset-width)) var(--focus)",
      },
      outlineStyle: {
        ":focus-visible": "none",
      },
    },
  },
});
export function tooltipVariants() {
  return {
    base: (state?: OverlayState) =>
      stylex.props(
        styles.base,
        overlayArrowPlacement(state?.side),
        !!state?.instant && styles.instant,
        !state?.instant &&
          state?.transitionStatus === "starting" &&
          styles.hidden,
        state?.transitionStatus === "ending" && [
          styles.hidden,
          styles.closing,
          controlStyles.inert,
        ],
        state?.instant === "focus" && controlStyles.inert,
      ).className,
    command: () => stylex.props(styles.command).className,
    shortcut: () => stylex.props(styles.shortcut).className,
    trigger: () => stylex.props(styles.trigger).className,
  };
}
