import * as stylex from "@stylexjs/stylex";
import type { ReactNode } from "react";
import { HoverTrack, vocab } from "@flame/ui";
import { layout, space } from "@flame/ui/tokens.stylex";
const styles = stylex.create({
  scroll: {
    paddingInline: layout.navigationGutter,
    paddingBottom: space.s5,
    paddingTop: space.s2,
    maskImage: "linear-gradient(to bottom, #000 calc(100% - 20px), transparent)",
  },
  group: {
    display: "flex",
    flexDirection: "column",
    gap: space.s0_5,
  },
  footer: {
    display: "flex",
    alignItems: "center",
    gap: space.s1,
    paddingInlineStart: layout.navigationGutter,
    // The last button's icon falls on the same column as the marks in the rows above.
    paddingInlineEnd: `calc(${layout.navigationGutter} + ${space.s4} - ${layout.controlHeightSm} / 2)`,
    paddingBottom: space.s2_5,
    paddingTop: space.s2,
  },
});

export function AgentWorkIndexBody({ children }: { children: ReactNode }) {
  return (
    <div {...stylex.props(vocab.scroller, styles.scroll)}>
      <HoverTrack>
        <div {...stylex.props(vocab.column)}>{children}</div>
      </HoverTrack>
    </div>
  );
}

export function AgentWorkIndexGroupList({ children }: { children: ReactNode }) {
  return <div {...stylex.props(styles.group)}>{children}</div>;
}

export function AgentWorkIndexFooter({ children }: { children: ReactNode }) {
  return <div {...stylex.props(styles.footer)}>{children}</div>;
}
