import * as stylex from "@stylexjs/stylex";

export const controlStyles = stylex.create({
  disabled: {
    "@layer components": {
      opacity: "var(--disabled-opacity)",
      cursor: "var(--cursor-disabled)",
      pointerEvents: "none",
    },
  },
  inert: { "@layer components": { pointerEvents: "none" } },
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
