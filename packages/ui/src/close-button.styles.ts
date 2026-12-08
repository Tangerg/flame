import * as stylex from "@stylexjs/stylex";
const styles = stylex.create({
  base: {
    "@layer components": {
      position: "var(--close-button-position, relative)",
      isolation: "isolate",
      display: "inline-flex",
      height: {
        default: "var(--close-button-size, 1.5rem)",
        ":where(*) svg": "var(--close-button-icon-size, 1rem)",
      },
      width: {
        default: "var(--close-button-size, 1.5rem)",
        ":where(*) svg": "var(--close-button-icon-size, 1rem)",
      },
      flexShrink: {
        default: 0,
        ":where(*) svg": 0,
      },
      transformOrigin: "center",
      alignItems: "center",
      justifyContent: "center",
      borderRadius: "calc(var(--radius) * 1.5)",
      padding: "0.25rem",
      userSelect: "none",
      "-webkit-tap-highlight-color": "transparent",
      cursor: "var(--cursor-interactive)",
      transition:
        "transform 250ms var(--ease-out-quart), color 150ms var(--ease-out), background-color 100ms var(--ease-out), box-shadow 150ms var(--ease-out)",
      transform: {
        default: "var(--close-button-transform, translateZ(0))",
        ':where(:not(:disabled, [aria-disabled="true"])):active': "scale(0.93)",
      },
      boxShadow: {
        ":focus-visible":
          "0 0 0 var(--ring-offset-width) var(--background), 0 0 0 calc(2px + var(--ring-offset-width)) var(--focus)",
      },
      outlineStyle: {
        ":focus-visible": "none",
      },
      pointerEvents: {
        ":where(*) svg": "none",
      },
      alignSelf: {
        ":where(*) svg": "center",
      },
      marginInline: {
        ":where(*) svg": "-0.125rem",
      },
      marginBlock: {
        ":where(*) svg": "0.125rem",
      },
      outline: "none",
      transitionProperty: {
        ':is([data-motion="off"], [data-motion="off"] *, [data-reduce-motion="true"], [data-reduce-motion="true"] *)':
          "none",
        "@media (prefers-reduced-motion: reduce)": "none",
      },
    },
  },
  default: {
    "@layer components": {
      backgroundColor: {
        default: "var(--default)",
        "@media (hover: hover)": {
          ":hover": "var(--default-hover)",
        },
      },
      color: "var(--muted)",
    },
  },
  pressed: {
    "@layer components": { "--close-button-transform": "scale(0.93)" },
  },
  disabled: {
    "@layer components": {
      opacity: "var(--close-button-disabled-opacity, var(--disabled-opacity))",
      cursor: "var(--cursor-disabled)",
      pointerEvents: "none",
    },
  },
});
export interface CloseButtonVariants {
  variant?: "default";
}
export function closeButtonVariants(
  { variant = "default" }: CloseButtonVariants = {},
  disabled?: boolean,
  pressed?: boolean,
) {
  return stylex.props(
    styles.base,
    variant === "default" && styles.default,
    variant === "default" && pressed && !disabled && styles.pressed,
    disabled && styles.disabled,
  ).className;
}
