import * as stylex from "@stylexjs/stylex";
import type { ReactNode, Ref } from "react";
import { layout } from "../tokens.stylex";

const styles = stylex.create({
  root: {
    "--ghost-hang": 1,
    display: "flex",
    flexWrap: "wrap",
    alignItems: "center",
    gap: layout.controlGap,
    minWidth: 0,
  },
  withActions: { alignItems: "start" },
  // Wraps its own controls beside the actions, which move below it only when its
  // widest control no longer fits next to them. Growing, not an auto margin, puts the
  // actions on the trailing edge, so once below they start on the leading one.
  lead: {
    "--ghost-hang": 1,
    display: "flex",
    flexWrap: "wrap",
    alignItems: "center",
    gap: layout.controlGap,
    flex: "1 1 0",
    minWidth: "min-content",
    minHeight: "max(var(--control-height-md), var(--control-target-min))",
  },
  actions: {
    "--ghost-hang-end": 1,
    display: "flex",
    flexWrap: "wrap",
    alignItems: "center",
    gap: layout.controlGap,
    minWidth: 0,
    minHeight: "max(var(--control-height-md), var(--control-target-min))",
  },
});

export function Toolbar({
  children,
  label,
  actions,
  ref,
  tabIndex,
}: {
  children: ReactNode;
  label: string;
  actions?: ReactNode;
  ref?: Ref<HTMLDivElement>;
  tabIndex?: -1;
}) {
  return (
    <div
      ref={ref}
      tabIndex={tabIndex}
      role="group"
      aria-label={label}
      {...stylex.props(styles.root, !!actions && styles.withActions)}
    >
      {actions ? (
        <>
          <div {...stylex.props(styles.lead)}>{children}</div>
          <div {...stylex.props(styles.actions)}>{actions}</div>
        </>
      ) : (
        children
      )}
    </div>
  );
}
