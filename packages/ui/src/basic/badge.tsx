import * as stylex from "@stylexjs/stylex";
import type { ReactNode } from "react";
import {
  color,
  fontSize,
  leading,
  radius,
  space,
  surface,
  weight,
} from "../tokens.stylex";

const styles = stylex.create({
  badge: {
    position: "absolute",
    top: 0,
    right: 0,
    display: "inline-flex",
    alignItems: "center",
    justifyContent: "center",
    minWidth: "1rem",
    minHeight: "1rem",
    paddingInline: space.s0_5,
    transform: "translate(25%, -25%)",
    borderWidth: 1,
    borderStyle: "solid",
    borderColor: "var(--background)",
    borderRadius: radius.sm,
    backgroundClip: "padding-box",
    backgroundColor: surface.accent,
    color: color.accentForeground,
    fontSize: fontSize.ui2xs,
    fontWeight: weight.medium,
    lineHeight: leading.snug,
  },
});

/** A count at the corner of the control whose name says it too. */
export function Badge({ children }: { children: ReactNode }) {
  return (
    <span aria-hidden {...stylex.props(styles.badge)}>
      {children}
    </span>
  );
}
