import { WELL_SURFACE } from "@flame/ui/well-surface";
import * as stylex from "@stylexjs/stylex";
import { type ReactNode } from "react";
import { clsx } from "clsx";
import { color, type, weight } from "@flame/ui/tokens.stylex";
import { useScrollReach } from "@/ui/atoms/use-scroll-reach";
const styles = stylex.create({
  base: { margin: 0 },
  block: { display: "block" },
  soft: { color: color.foregroundSoft },
  strong: { color: color.foreground, fontWeight: weight.medium },
  wrap: { whiteSpace: "pre-wrap", overflowWrap: "break-word" },
  anywhere: { whiteSpace: "pre-wrap", wordBreak: "break-all" },
  pre: { whiteSpace: "pre" },
  capSm: { maxHeight: "calc(var(--spacing) * 36)", overflow: "auto" },
  capMd: { maxHeight: "calc(var(--spacing) * 60)", overflow: "auto" },
  capLg: { maxHeight: "calc(var(--spacing) * 80)", overflow: "auto" },
});

const CAP = { none: null, sm: styles.capSm, md: styles.capMd, lg: styles.capLg } as const;

type WellProps = {
  ink?: "soft" | "strong";
  wrap?: "wrap" | "anywhere" | "pre";
  cap?: keyof typeof CAP;
  as?: "pre" | "code" | "div";
  children: ReactNode;
  className?: string;
  "aria-live"?: "polite" | "assertive";
};

export function Well({
  as: Element = "pre",
  ink = "soft",
  wrap = "wrap",
  cap = "none",
  className,
  ...props
}: WellProps) {
  const styled = stylex.props(
    styles.base,
    WELL_SURFACE.face,
    type.code,
    Element === "code" && styles.block,
    styles[ink],
    styles[wrap],
    CAP[cap],
  );
  return (
    <Element
      {...props}
      {...useScrollReach().props}
      {...styled}
      className={clsx(styled.className, className)}
    />
  );
}
