import { Separator as BaseSeparator } from "@base-ui/react/separator";
import * as stylex from "@stylexjs/stylex";
import { clsx } from "clsx";
import type { ComponentPropsWithRef } from "react";
import { space, surface } from "../tokens.stylex";

const styles = stylex.create({
  horizontal: {
    "@layer components": {
      flexShrink: 0,
      width: "100%",
      height: 1,
      backgroundColor: surface.separator,
    },
  },
  vertical: {
    "@layer components": {
      flexShrink: 0,
      alignSelf: "stretch",
      width: 1,
      minHeight: space.s2,
      backgroundColor: surface.separator,
    },
  },
});

export interface SeparatorProps extends ComponentPropsWithRef<"div"> {
  orientation?: "horizontal" | "vertical";
}

export function Separator({
  className,
  orientation = "horizontal",
  ...props
}: SeparatorProps) {
  return (
    <BaseSeparator
      data-slot="separator"
      orientation={orientation}
      {...props}
      className={clsx(stylex.props(styles[orientation]).className, className)}
    />
  );
}
