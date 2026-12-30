import * as stylex from "@stylexjs/stylex";
import type { ComponentPropsWithRef } from "react";
import { clsx } from "clsx";
import {
  color,
  font,
  fontSize,
  radius,
  space,
  surface,
  weight,
} from "../tokens.stylex";

const styles = stylex.create({
  key: {
    "@layer components": {
      display: "inline-flex",
      alignItems: "center",
      justifyContent: "center",
      minWidth: space.s5,
      height: space.s5,
      paddingInline: space.s1,
      borderRadius: radius.step2xs,
      backgroundColor: surface.default,
      color: color.muted,
      fontFamily: font.sans,
      fontSize: fontSize.uiSm,
      fontWeight: weight.medium,
      lineHeight: 1,
      whiteSpace: "nowrap",
      wordSpacing: "-0.25rem",
    },
  },
  light: {
    "@layer components": {
      minWidth: 0,
      height: "auto",
      paddingInline: 0,
      backgroundColor: "transparent",
      color: "color-mix(in oklab, currentcolor 70%, transparent)",
      fontSize: fontSize.uiXs,
    },
  },
});

export interface KbdProps extends ComponentPropsWithRef<"kbd"> {
  /** The keys alone, beside the words that say what they do. */
  variant?: "light";
}

export function Kbd({ className, variant, ...props }: KbdProps) {
  return (
    <kbd
      data-slot="kbd"
      {...props}
      className={clsx(
        stylex.props(styles.key, variant && styles[variant]).className,
        className,
      )}
    />
  );
}
