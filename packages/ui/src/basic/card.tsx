import * as stylex from "@stylexjs/stylex";
import type { ComponentPropsWithRef } from "react";
import { clsx } from "clsx";
import { CARD_SURFACE } from "../control-surface";
import { SurfaceContext } from "../surface-context";
import { layout, space } from "../tokens.stylex";

const styles = stylex.create({
  card: {
    display: "flex",
    flexDirection: "column",
    gap: layout.contentGap,
    minWidth: 0,
    maxWidth: "100%",
    padding: space.s4,
  },
});

export type CardProps = ComponentPropsWithRef<"div">;

/** Sets a group apart from the page. */
export function Card({ className, ...props }: CardProps) {
  return (
    <SurfaceContext value>
      <div
        data-slot="card"
        {...props}
        className={clsx(
          stylex.props(CARD_SURFACE.face, styles.card).className,
          className,
        )}
      />
    </SurfaceContext>
  );
}
