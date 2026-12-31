import * as stylex from "@stylexjs/stylex";
import { clsx } from "clsx";
import { use, type ComponentPropsWithRef } from "react";
import { actionVisibility } from "../action-visibility";
import { CARD_SURFACE } from "../control-surface";
import { bequeathFocus } from "./record-focus";
import { useSharedRef } from "../shared-ref";
import { DetailContext, SurfaceContext } from "../surface-context";
import { layout, radius, room } from "../tokens.stylex";

const styles = stylex.create({
  row: {
    display: "grid",
    gridTemplateColumns: "minmax(0,1fr)",
    alignContent: "start",
    gap: layout.contentGap,
    borderRadius: radius.row,
    paddingInline: room.rowInset,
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
  const isCard = variant === "card";
  const onSurface = use(SurfaceContext) || isCard;
  return (
    <article
      {...props}
      ref={useSharedRef(bequeathFocus, ref)}
      className={clsx(
        stylex.props(
          styles.row,
          actionVisibility.host,
          isCard && CARD_SURFACE.face,
        ).className,
        className,
      )}
    >
      <SurfaceContext value={onSurface}>
        <DetailContext value>{children}</DetailContext>
      </SurfaceContext>
    </article>
  );
}
