import * as stylex from "@stylexjs/stylex";
import { color, edge, radius, space } from "@flame/ui/tokens.stylex";
import { type ComponentPropsWithoutRef } from "react";
import { clsx } from "clsx";
const styles = stylex.create({
  surface: {
    position: "relative",
    minWidth: 0,
    overflow: "clip",
    borderTopLeftRadius: radius.composer,
    borderTopRightRadius: radius.composer,
  },
  tray: {
    alignSelf: "stretch",
    marginInline: space.s3,
    marginBottom: `calc(-1 * ${space.s3})`,
    paddingBottom: space.s3,
    borderTopWidth: edge.control,
    borderLeftWidth: edge.control,
    borderRightWidth: edge.control,
    borderBottomWidth: 0,
    borderStyle: "solid",
    borderColor: "var(--composer-tray-edge-color)",
    backgroundColor: "var(--app-composer-tray-surface)",
    color: color.fg,
    WebkitBackdropFilter: "var(--composer-tray-backdrop)",
    backdropFilter: "var(--composer-tray-backdrop)",
  },
});

export function AgentComposerTopTraySurface({
  className,
  children,
  ...props
}: ComponentPropsWithoutRef<"div">) {
  const styled = stylex.props(styles.surface);
  return (
    <div
      {...props}
      data-slot="composer-top-tray-surface"
      className={clsx(styled.className, className)}
    >
      {children}
    </div>
  );
}

// Run-scoped rows (goal, steered input) share one translucent tray tucked under the composer.
export function AgentComposerTray({ className, ...props }: ComponentPropsWithoutRef<"div">) {
  return (
    <AgentComposerTopTraySurface
      {...props}
      className={clsx(stylex.props(styles.tray).className, className)}
    />
  );
}
