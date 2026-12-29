import * as stylex from "@stylexjs/stylex";
import type { ReactNode } from "react";
import { ActivityLine } from "@flame/ui";
import { color, leading, space, type as typeStep } from "@flame/ui/tokens.stylex";
import { type IconName } from "@/ui/index";
import { iconGlyph } from "@/ui/icons/index";

const styles = stylex.create({
  content: { display: "flex", flexDirection: "column", gap: space.s3 },
  answer: {
    whiteSpace: "pre-wrap",
    overflowWrap: "break-word",
    lineHeight: leading.body,
    color: color.foregroundFaint,
  },
});

/** A request that no longer waits: its end in words, and what was asked and answered inside. */
export function SettledRequest({
  icon,
  label,
  children,
}: {
  icon: IconName;
  label: string;
  children: ReactNode;
}) {
  return (
    <ActivityLine icon={iconGlyph(icon)} label={label}>
      <div {...stylex.props(styles.content)}>{children}</div>
    </ActivityLine>
  );
}

export function SettledAnswer({ children }: { children: string }) {
  return (
    <div data-settled-answer="" {...stylex.props(styles.answer, typeStep.uiSm)}>
      {children}
    </div>
  );
}
