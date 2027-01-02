import * as stylex from "@stylexjs/stylex";
import { companion } from "@flame/brand-assets";
import type { ReactNode } from "react";
import { color, space, type as typeStep, weight } from "@flame/ui/tokens.stylex";
import { readingColumn as rc } from "@/features/chat/public/message/rendering";
import { lowWindow } from "@/ui/agent/shell.stylex";

export const openingStyles = stylex.create({
  /** Where a conversation will be. */
  stage: {
    position: "absolute",
    inset: 0,
    display: "flex",
    flexDirection: "column",
    alignItems: "center",
    justifyContent: "safe center",
    overflow: "hidden",
  },
});

const styles = stylex.create({
  content: {
    display: "flex",
    flexDirection: "column",
    alignItems: "center",
    gap: space.s4,
  },
  companion: {
    display: { default: "block", [lowWindow.media]: "none" },
    flexShrink: 0,
    width: space.s16,
    height: space.s16,
    objectFit: "contain",
  },
  heading: {
    maxWidth: "100%",
    margin: 0,
    textWrap: "balance",
    textAlign: "center",
    overflowWrap: "anywhere",
    color: color.foreground,
    fontWeight: weight.medium,
  },
});

/** What the window opens with while there is no conversation to read. */
export function OpeningPage({ title, children }: { title: ReactNode; children?: ReactNode }) {
  return (
    <div {...stylex.props(rc.box, rc.gutter, styles.content)}>
      <img
        src={companion}
        alt=""
        width={1024}
        height={1024}
        draggable={false}
        {...stylex.props(styles.companion)}
      />
      <h2 {...stylex.props(styles.heading, typeStep.displayLg)}>{title}</h2>
      {children}
    </div>
  );
}
