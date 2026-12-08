import * as stylex from "@stylexjs/stylex";
const styles = stylex.create({
  base: {
    "@layer components": {
      position: "relative",
      display: "inline-flex",
      height: "fit-content",
      width: "fit-content",
      alignItems: "center",
      borderRadius: "calc(var(--radius) * 1.5)",
      fontWeight: 500,
      color: "var(--link)",
      textDecorationLine: {
        default: "var(--link-press-underline, none)",
        "@media (hover: hover)": {
          ":hover": "underline",
        },
        ":active": "underline",
        ':is([data-slot="button"])': "none",
      },
      textDecorationColor: {
        default: "var(--link-press-color, var(--separator-tertiary))",
        "@media (hover: hover)": {
          ":hover": "var(--link-press-color, var(--muted))",
          "@supports (color: color-mix(in lab, red, red))": {
            ":hover":
              "var(--link-press-color, color-mix(in oklab, var(--muted) 50%, transparent))",
          },
        },
        ":active": "var(--muted)",
      },
      textDecorationThickness: "1.5px",
      textUnderlineOffset: "4px",
      "-webkit-tap-highlight-color": "transparent",
      transition:
        "color 100ms var(--ease-smooth), background-color 150ms var(--ease-smooth), box-shadow 150ms var(--ease-out), opacity 100ms var(--ease-out)",
      cursor: {
        default: "var(--cursor-interactive)",
        ':is([aria-disabled="true"])': "var(--cursor-disabled)",
      },
      opacity: {
        "@media (hover: hover)": {
          ':hover [data-slot="link-icon"]': 1,
        },
        ':active [data-slot="link-icon"]': 1,
        ':focus-visible [data-slot="link-icon"]': 1,
        ':is([aria-disabled="true"])': "var(--disabled-opacity)",
        ':where(*) [data-slot="link-icon"]': 0.6,
      },
      boxShadow: {
        ":focus-visible":
          "0 0 0 var(--ring-offset-width) var(--background), 0 0 0 calc(2px + var(--ring-offset-width)) var(--focus)",
      },
      outlineStyle: {
        ":focus-visible": "none",
      },
      pointerEvents: {
        ':is([aria-disabled="true"])': "none",
      },
      transform: {
        ':where(*) [data-slot="link-icon"] svg': "translateZ(0)",
      },
      marginInlineStart: {
        ':where(*) [data-slot="link-icon"][data-default-icon]': "0.25rem",
      },
      paddingBottom: {
        ':where(*) [data-slot="link-icon"][data-default-icon]': "0.375rem",
      },
      gap: {
        ':is([data-slot="button"])': 0,
      },
      transitionProperty: {
        ':is([data-motion="off"], [data-motion="off"] *, [data-reduce-motion="true"], [data-reduce-motion="true"] *)':
          "none",
        "@media (prefers-reduced-motion: reduce)": "none",
      },
    },
  },
  pressed: {
    "@layer components": {
      "--link-press-underline": "underline",
      "--link-press-color": "var(--muted)",
    },
  },
  icon: {
    "@layer components": {
      pointerEvents: "none",
      display: "inline-flex",
      width: "0.75em",
      height: "0.75em",
      flexShrink: 0,
      alignItems: "center",
      justifyContent: "center",
      color: "currentcolor",
      opacity: 0.6,
      transition: "opacity 150ms var(--ease-out)",
      transform: {
        ":where(*) svg": "translateZ(0)",
      },
      transitionProperty: {
        ':is([data-motion="off"], [data-motion="off"] *, [data-reduce-motion="true"], [data-reduce-motion="true"] *)':
          "none",
        "@media (prefers-reduced-motion: reduce)": "none",
      },
    },
  },
  defaultIcon: {
    "@layer components": {
      marginInlineStart: "0.25rem",
      paddingBottom: "0.375rem",
    },
  },
});
export function linkVariants() {
  return {
    base: (pressed: boolean) =>
      stylex.props(styles.base, pressed && styles.pressed).className,
    icon: (defaultIcon?: boolean) =>
      stylex.props(styles.icon, defaultIcon && styles.defaultIcon).className,
  };
}
