import * as stylex from "@stylexjs/stylex";
import { type ComponentPropsWithoutRef } from "react";
import { clsx } from "clsx";
import { color, font, radius, space, surface, type, weight } from "@flame/ui/tokens.stylex";
type KbdVariant = "cap" | "inline";

const styles = stylex.create({
  base: {
    display: "inline-flex",
    alignItems: "center",
    justifyContent: "center",
    pointerEvents: "none",
    userSelect: "none",
  },
  cap: {
    height: space.s5,
    minWidth: space.s5,
    paddingInline: space.s1,
    borderRadius: radius.step2xs,
    backgroundColor: surface.surfaceTertiary,
    color: color.muted,
    fontFamily: font.sans,
    fontWeight: weight.medium,
    lineHeight: 1,
  },
  inline: {
    color: color.foregroundFaint,
    fontFamily: font.mono,
    fontWeight: weight.regular,
    lineHeight: 1,
  },
});

const SIZE: Record<KbdVariant, ReturnType<typeof stylex.create>[string]> = {
  cap: type.uiSm,
  inline: type.uiXs,
};

export function Kbd({
  variant = "cap",
  className,
  ...props
}: ComponentPropsWithoutRef<"kbd"> & { variant?: KbdVariant }) {
  const styled = stylex.props(styles.base, styles[variant], SIZE[variant]);
  return <kbd {...props} {...styled} className={clsx(styled.className, className)} />;
}
