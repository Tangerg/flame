import * as stylex from "@stylexjs/stylex";
import type { ComponentPropsWithRef } from "react";
import { clsx } from "clsx";
import { color, font, space, type } from "../tokens.stylex";

const styles = stylex.create({
  row: {
    display: "inline-flex",
    alignItems: "baseline",
    flexShrink: 0,
    flexWrap: "wrap",
    maxWidth: "100%",
    columnGap: space.s1_5,
    rowGap: space.s1,
    fontFamily: font.sans,
    fontVariantNumeric: "tabular-nums",
    color: color.muted,
  },
  count: { whiteSpace: "nowrap" },
  added: { color: color.successSoftForeground },
  removed: { color: color.dangerSoftForeground },
});

export function DiffStat({
  added,
  removed,
  size,
  className,
  ...props
}: Omit<ComponentPropsWithRef<"span">, "children"> & {
  added: number | undefined;
  removed: number | undefined;
  /** As large as the text around it unless this is set. */
  size?: "sm";
}) {
  const styled = stylex.props(styles.row, size && type.uiSm);
  return (
    <span
      {...props}
      data-slot="diff-stat"
      {...styled}
      className={clsx(styled.className, className)}
    >
      <span
        {...stylex.props(
          styles.count,
          added !== undefined && added > 0 && styles.added,
        )}
      >
        {`+${added ?? "?"}`}
      </span>{" "}
      <span
        {...stylex.props(
          styles.count,
          removed !== undefined && removed > 0 && styles.removed,
        )}
      >
        {`−${removed ?? "?"}`}
      </span>
    </span>
  );
}
