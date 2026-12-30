import * as stylex from "@stylexjs/stylex";
import type { ReactNode } from "react";
import { space } from "../tokens.stylex";

const styles = stylex.create({
  root: {
    display: "flex",
    minWidth: 0,
    marginInlineStart: `calc(-1 * ${space.s3})`,
  },
});

/**
 * Starts a column with a filled control (segmented, select) so its text, not its
 * fill, sits on the column edge; the fill bleeds by the list rows' inset.
 */
export function Hang({ children }: { children: ReactNode }) {
  return <div {...stylex.props(styles.root)}>{children}</div>;
}
