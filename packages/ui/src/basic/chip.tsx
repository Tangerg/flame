import * as stylex from "@stylexjs/stylex";
import type { ReactNode } from "react";
import type { Tone } from "../tone";
import { color, fontSize, radius, space, weight } from "../tokens.stylex";
import { toneFill } from "./tone-fill";

const styles = stylex.create({
  chip: {
    display: "inline-block",
    flexShrink: 0,
    maxWidth: "100%",
    paddingInline: space.s1_5,
    borderRadius: radius.md,
    fontSize: fontSize.uiXs,
    fontWeight: weight.medium,
    lineHeight: "var(--control-line-height-xs)",
    overflowWrap: "anywhere",
  },
  default: { backgroundColor: "var(--default-soft)", color: color.foreground },
});

export interface ChipProps {
  tone?: Tone;
  children: ReactNode;
}

/** A word that sorts what it stands beside. */
export function Chip({ tone = "default", children }: ChipProps) {
  return (
    <span
      data-slot="chip"
      {...stylex.props(
        styles.chip,
        tone === "default" ? styles.default : toneFill[tone],
      )}
    >
      {children}
    </span>
  );
}
