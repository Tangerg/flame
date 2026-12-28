import * as stylex from "@stylexjs/stylex";

export const controlStyles = stylex.create({
  buttonFocus: {
    "@layer components": {
      scrollMarginInline: {
        ":focus-visible": "calc(2px + var(--ring-offset-width))",
      },
      boxShadow: {
        ":focus-visible":
          "0 0 0 var(--ring-offset-width) var(--background), 0 0 0 calc(2px + var(--ring-offset-width)) var(--focus)",
      },
    },
  },
  disabled: {
    "@layer components": {
      opacity: "var(--disabled-opacity)",
      cursor: "var(--cursor-disabled)",
      pointerEvents: "none",
      // The control dims as a whole, so its parts must not dim again.
      ":where(*) *": { "--disabled-opacity": 1 },
    },
  },
  inert: { "@layer components": { pointerEvents: "none" } },
  checkmark: {
    "@layer components": {
      clipPath: "inset(0 100% 0 0)",
      transition: "clip-path 100ms var(--ease-out)",
    },
  },
  checked: {
    "@layer components": {
      clipPath: "inset(0)",
      transition: "clip-path 150ms var(--ease-out)",
    },
  },
  reduceTransition: {
    "@layer components": {
      transitionProperty: {
        ':is([data-reduce-motion="true"], [data-reduce-motion="true"] *, [data-motion="off"], [data-motion="off"] *)':
          "none",
        "@media (prefers-reduced-motion: reduce)": "none",
      },
    },
  },
});

export function checkmarkClass(checked: boolean) {
  return stylex.props(
    controlStyles.checkmark,
    checked && controlStyles.checked,
    controlStyles.reduceTransition,
  ).className;
}
