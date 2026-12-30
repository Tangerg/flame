import * as stylex from "@stylexjs/stylex";
import { clsx } from "clsx";
import type { ComponentPropsWithRef } from "react";
import { CARD_SURFACE } from "../control-surface";
import { bequeathFocus } from "../focus";
import { useSharedRef } from "../shared-ref";
import { layout, radius, rowInset } from "../tokens.stylex";

const styles = stylex.create({
  row: {
    display: "grid",
    gridTemplateColumns: "minmax(0,1fr)",
    alignContent: "start",
    gap: layout.contentGap,
    borderRadius: radius.row,
    paddingInline: rowInset.inline,
    paddingBlock: layout.rowPadding,
    minWidth: 0,
    overflowWrap: "anywhere",
  },
});

export function ListRow({
  children,
  variant = "row",
  className,
  ref,
  ...props
}: ComponentPropsWithRef<"article"> & { variant?: "row" | "card" }) {
  const styled = stylex.props(
    styles.row,
    variant === "card" && CARD_SURFACE.face,
  );
  return (
    <article
      {...props}
      ref={useSharedRef(bequeathFocus, ref)}
      {...styled}
      className={clsx(styled.className, className)}
    >
      {children}
    </article>
  );
}
