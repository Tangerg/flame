import * as stylex from "@stylexjs/stylex";
import { type ReactNode } from "react";
import { clsx } from "clsx";
import { color, motion, radius, space, surface, type } from "@flame/ui/tokens.stylex";
import { ButtonPrimitive } from "@flame/ui";
import { type ButtonPrimitiveProps } from "@flame/ui";
import { vocab } from "@flame/ui/vocabulary";
type TextButtonShape = "inline" | "row" | "link";

const styles = stylex.create({
  base: {
    display: "inline-flex",
    alignItems: "center",
    gap: space.s1_5,
    transitionProperty: "color, background-color, text-decoration-color",
    transitionDuration: motion.color,
    transitionTimingFunction: motion.easeState,
  },
  muted: {
    color: {
      default: color.muted,
      ":hover:not(:disabled, [aria-disabled=true], [data-disabled])": color.foreground,
    },
  },
  faint: {
    color: {
      default: color.foregroundFaint,
      ":hover:not(:disabled, [aria-disabled=true], [data-disabled])": color.foreground,
    },
  },
  danger: {
    color: color.dangerSoftForeground,
    textDecorationLine: "underline",
    textDecorationColor: {
      default: "transparent",
      ":hover:not(:disabled, [aria-disabled=true], [data-disabled])": "currentColor",
    },
  },
  inline: { borderRadius: radius.sm },
  row: {
    width: "100%",
    minHeight: "var(--control-height-sm)",
    borderRadius: radius.row,
    backgroundColor: {
      default: "transparent",
      ":hover:not(:disabled, [aria-disabled=true], [data-disabled])": surface.hover,
    },
  },
  link: {
    display: "inline",
    textDecorationLine: "underline",
    textDecorationColor: {
      default: "transparent",
      ":hover:not(:disabled, [aria-disabled=true], [data-disabled])": "currentColor",
    },
  },
});

const TONE = {
  muted: styles.muted,
  faint: styles.faint,
  accent: vocab.accent,
  danger: styles.danger,
} as const;

const SIZE = { xs: type.uiSm, sm: type.uiMd, md: type.uiMd } as const;

type TextButtonProps = Omit<ButtonPrimitiveProps, "children"> & {
  tone?: keyof typeof TONE;
  size?: keyof typeof SIZE;
  shape?: TextButtonShape;
  children: ReactNode;
};

export function TextButton({
  tone = "muted",
  size = "md",
  shape = "inline",
  className,
  children,
  ...props
}: TextButtonProps) {
  const styled = stylex.props(styles.base, SIZE[size], TONE[tone], styles[shape]);
  return (
    <ButtonPrimitive {...props} {...styled} className={clsx(styled.className, className)}>
      {children}
    </ButtonPrimitive>
  );
}
