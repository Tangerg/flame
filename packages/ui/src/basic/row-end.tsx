import * as stylex from "@stylexjs/stylex";
import type { ReactNode } from "react";
import { actionVisibility } from "../action-visibility";
import { layout, space } from "../tokens.stylex";

const styles = stylex.create({
  end: {
    "--ghost-hang-end": 1,
    // Above the button that covers its row.
    position: "relative",
    display: "flex",
    flexWrap: "wrap",
    alignItems: "center",
    justifyContent: "flex-end",
    columnGap: layout.controlGap,
    rowGap: space.s1,
    minWidth: 0,
    // A row holding a switch or a small button keeps the pitch of one holding a field.
    minHeight: layout.controlHeight,
    marginInlineStart: "auto",
  },
  actions: {
    "--ghost-hang-end": { default: 0, ":last-child": 1 },
    display: "flex",
    alignItems: "center",
    gap: space.s1,
  },
});

export interface RowEndProps {
  /** What else can be done with it. In the row of a list it comes in on approach. */
  actions?: ReactNode;
  /** What it is there to be worked with, such as its switch. It stays in view, at the end. */
  controls?: ReactNode;
}

export function RowEnd({ actions, controls }: RowEndProps) {
  if (!actions && !controls) return null;
  return (
    <div {...stylex.props(styles.end)}>
      {actions && (
        <div
          data-on-approach=""
          {...stylex.props(styles.actions, actionVisibility.shown)}
        >
          {actions}
        </div>
      )}
      {controls}
    </div>
  );
}
