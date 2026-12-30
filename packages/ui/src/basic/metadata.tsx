import * as stylex from "@stylexjs/stylex";
import { clsx } from "clsx";
import type { ComponentPropsWithRef } from "react";
import { color, type } from "../tokens.stylex";

const styles = stylex.create({
  text: {
    margin: 0,
    color: color.muted,
    minWidth: 0,
    overflowWrap: "anywhere",
    textWrap: "pretty",
  },
});

/** A quiet line about what stands beside it. */
export function Metadata({ className, ...props }: ComponentPropsWithRef<"p">) {
  const styled = stylex.props(styles.text, type.uiSm);
  return (
    <p {...props} {...styled} className={clsx(styled.className, className)} />
  );
}
