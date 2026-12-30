import { Separator as BaseSeparator } from "@base-ui/react/separator";
import * as stylex from "@stylexjs/stylex";
import type { ComponentPropsWithRef } from "react";
import { composeClassName } from "../class-name";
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

export type SeparatorProps = ComponentPropsWithRef<typeof BaseSeparator>;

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
      className={composeClassName(
        stylex.props(styles[orientation]).className,
        className,
      )}
    />
  );
}
