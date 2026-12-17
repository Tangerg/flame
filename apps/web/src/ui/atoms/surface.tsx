import * as stylex from "@stylexjs/stylex";
import { type ComponentPropsWithRef } from "react";
import { clsx } from "clsx";
import { CARD_SURFACE } from "@flame/ui";
import { layout, space } from "@flame/ui/tokens.stylex";

const styles = stylex.create({
  base: { minWidth: 0 },
  insetXs: { padding: space.s2 },
  insetSm: { padding: space.s3 },
  insetMd: { padding: layout.cardPadding },
});

const INSET = { none: null, xs: styles.insetXs, sm: styles.insetSm, md: styles.insetMd } as const;

type SurfaceProps = ComponentPropsWithRef<"div"> & {
  inset?: keyof typeof INSET;
};

export function Surface({ inset = "md", className, children, ...props }: SurfaceProps) {
  const styled = stylex.props(styles.base, CARD_SURFACE.face, INSET[inset]);
  return (
    <div {...props} {...styled} className={clsx(styled.className, className)}>
      {children}
    </div>
  );
}
