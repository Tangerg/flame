import * as stylex from "@stylexjs/stylex";
import { layout, motion, radius, space } from "../tokens.stylex";

const sweep = stylex.keyframes({
  to: {
    transform: "translateX(calc(var(--skeleton-direction) * 200%))",
  },
});
const appear = stylex.keyframes({ from: { opacity: 0 } });
const motionOff =
  ':is([data-motion="off"], [data-motion="off"] *, [data-reduce-motion="true"], [data-reduce-motion="true"] *)';

export const skeleton = stylex.create({
  block: {
    "@layer components": {
      pointerEvents: "none",
      position: "relative",
      overflow: "hidden",
      borderRadius: "calc(var(--radius) * 0.5)",
      backgroundColor:
        "color-mix(in oklab, var(--surface-tertiary) 70%, transparent)",
      "--skeleton-direction": { default: 1, ":dir(rtl)": -1 },
      "--skeleton-sweep": {
        default: sweep,
        [motionOff]: "none",
        "@media (prefers-reduced-motion: reduce)": "none",
      },
      "::after": {
        content: '""',
        position: "absolute",
        inset: 0,
        translate: "calc(var(--skeleton-direction) * -100%) 0",
        animationName: "var(--skeleton-sweep)",
        animationDuration: "2s",
        animationTimingFunction: "linear",
        animationIterationCount: "infinite",
        backgroundImage:
          "linear-gradient(90deg, transparent, var(--surface-tertiary), transparent)",
      },
    },
  },

  // What arrives at once is not announced by a flash of placeholders.
  group: {
    position: "relative",
    animationName: appear,
    animationDuration: motion.med,
    animationDelay: "200ms",
    animationFillMode: "backwards",
  },
  form: {
    display: "grid",
    gridTemplateColumns: "minmax(0,1fr)",
    minWidth: 0,
    maxWidth: "100%",
  },
  dialog: { gap: layout.sectionGap },
  field: {
    height: layout.labeledFieldHeight,
    gridTemplateRows: "1fr auto",
    gap: layout.labelGap,
  },
  fieldLabel: {
    height: "0.625rem",
    width: "min(45%,8rem)",
    alignSelf: "center",
    borderRadius: radius.xs,
  },
  control: { height: layout.controlHeight, borderRadius: radius.field },
  actions: {
    display: "flex",
    justifyContent: "flex-end",
    gap: layout.controlGap,
  },
  button: {
    height: layout.controlHeight,
    width: "3.75rem",
    borderRadius: radius.button,
  },
  text: {
    display: "flex",
    flexDirection: "column",
    gap: space.s2,
    width: "32ch",
    maxWidth: "100%",
    paddingBlock: space.s1_5,
  },
  textLine: { height: "0.65em", borderRadius: radius.xs },
  list: { display: "flex", flexDirection: "column" },
  stackedList: { gap: space.s2, paddingBlock: space.s2 },
  stackedRow: {
    display: "flex",
    flexDirection: "column",
    gap: space.s1_5,
    paddingBlock: space.s2,
  },
  row: {
    display: "flex",
    alignItems: "center",
    gap: "var(--density-row-gap, 0.5rem)",
    height:
      "max(var(--density-row-height, var(--control-height-sm)), var(--control-target-min, 0px))",
    paddingInline: space.s2,
  },
  icon: { flexShrink: 0, width: 16, height: 16, borderRadius: radius.xs },
  line: { height: 8, borderRadius: radius.xs },
  title: { height: 10 },
});
