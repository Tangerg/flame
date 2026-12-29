import * as stylex from "@stylexjs/stylex";
import type { ReactNode } from "react";
import { clsx } from "clsx";
import { HoverTrack } from "@flame/ui";
import { ScrollArea } from "@/ui/atoms/scroll-area";
const styles = stylex.create({
  scroll: {
    paddingInline: "var(--density-navigation-gutter)",
    paddingBottom: "calc(var(--spacing) * 5)",
    paddingTop: "calc(var(--spacing) * 2)",
  },
  sections: { display: "flex", flexDirection: "column" },
  group: { display: "flex", flexDirection: "column", gap: "var(--density-navigation-group-gap)" },
  item: { minWidth: 0, display: { default: "block", ":empty": "none" } },
  footer: {
    display: "flex",
    alignItems: "center",
    gap: "calc(var(--spacing) * 1)",
    paddingInlineStart: "var(--density-navigation-gutter)",
    // The last button's icon falls on the same column as the marks in the rows above.
    paddingInlineEnd:
      "calc(var(--density-navigation-gutter) + var(--spacing) * 4 - var(--control-height-sm) / 2)",
    paddingBottom: "calc(var(--spacing) * 2.5)",
    paddingTop: "calc(var(--spacing) * 2)",
  },
});

export function AgentWorkIndexBody({ children }: { children: ReactNode }) {
  return (
    <ScrollArea className={clsx("agent-index-scroll", stylex.props(styles.scroll).className)}>
      <HoverTrack styles={styles.sections}>{children}</HoverTrack>
    </ScrollArea>
  );
}

export function AgentWorkIndexSection({ children }: { children: ReactNode }) {
  return (
    <div className={clsx("agent-index-section", stylex.props(styles.item).className)}>
      {children}
    </div>
  );
}

export function AgentWorkIndexGroupList({
  children,
  className,
}: {
  children: ReactNode;
  className?: string;
}) {
  return (
    <div
      data-slot="work-index-group"
      className={clsx(stylex.props(styles.group).className, className)}
    >
      {children}
    </div>
  );
}

export function AgentWorkIndexFooter({ children }: { children: ReactNode }) {
  return <div {...stylex.props(styles.footer)}>{children}</div>;
}
