import * as stylex from "@stylexjs/stylex";
import { color, radius, space } from "@flame/ui/tokens.stylex";
import { type ComponentPropsWithoutRef } from "react";
import { clsx } from "clsx";
const styles = stylex.create({
  surface: {
    display: "flex",
    flexDirection: "column",
    minWidth: 0,
    overflow: "clip",
    borderTopLeftRadius: radius.composer,
    borderTopRightRadius: radius.composer,
    marginInline: space.s3,
    backgroundColor: "var(--app-composer-tray-surface)",
    color: color.foreground,
    WebkitBackdropFilter: "var(--composer-tray-backdrop)",
    backdropFilter: "var(--composer-tray-backdrop)",
  },
});

export function AgentComposerTray({ className, ...props }: ComponentPropsWithoutRef<"div">) {
  return (
    <div
      {...props}
      data-slot="composer-top-tray-surface"
      className={clsx(stylex.props(styles.surface).className, className)}
    />
  );
}
