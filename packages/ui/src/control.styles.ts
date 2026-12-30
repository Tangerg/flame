import * as stylex from "@stylexjs/stylex";

// An open popup inserts focus guards around its trigger; they do not take its place in the row.
const first = ":nth-child(1 of :not([data-base-ui-focus-guard]))";
const last = ":nth-last-child(1 of :not([data-base-ui-focus-guard]))";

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
  toggleFocus: {
    "@layer components": {
      outline: {
        default: "none",
        "@media (forced-colors: active)": {
          ":focus-visible": "var(--focus-ring)",
        },
      },
      outlineOffset: { "@media (forced-colors: active)": 2 },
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
  // In a row that asks for it, the label of a borderless control at either end keeps the edge
  // of the text, and only its fill reaches past it.
  hangingGhost: {
    "@layer components": {
      "--ghost-hang": "inherit",
      "--ghost-hang-end": "inherit",
      "--hang-start": {
        default: "0px",
        [first]: "calc(var(--ghost-hang) * var(--button-inset))",
      },
      "--hang-end": {
        default: "0px",
        [last]: "calc(var(--ghost-hang-end) * var(--button-inset))",
      },
      marginInlineStart: "calc(-1 * var(--hang-start))",
      marginInlineEnd: "calc(-1 * var(--hang-end))",
      maxWidth: "calc(100% + var(--hang-start) + var(--hang-end))",
    },
  },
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
