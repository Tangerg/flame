import * as stylex from "@stylexjs/stylex";
import { color, radius } from "@flame/ui/tokens.stylex";
import { type ReactNode } from "react";

const styles = stylex.create({
  tray: {
    display: "flex",
    flexDirection: "column",
    minWidth: 0,
    // Its sides land where the composer's top edge is already straight.
    marginInline: radius.composer,
    overflow: "clip",
    borderTopLeftRadius: radius.card,
    borderTopRightRadius: radius.card,
    backgroundColor: "var(--app-composer-tray-surface)",
    color: color.foreground,
    WebkitBackdropFilter: "var(--composer-tray-backdrop)",
    backdropFilter: "var(--composer-tray-backdrop)",
  },
});

export function AgentComposerTray({ children }: { children: ReactNode }) {
  return (
    <div data-slot="composer-top-tray-surface" {...stylex.props(styles.tray)}>
      {children}
    </div>
  );
}
