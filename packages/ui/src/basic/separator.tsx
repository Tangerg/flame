import { Separator as BaseSeparator } from "@base-ui/react/separator";
import type { ComponentPropsWithRef } from "react";
import { composeClassName } from "../class-name";
import { separatorVariants, type SeparatorVariants } from "./separator.styles";

export interface SeparatorProps
  extends ComponentPropsWithRef<typeof BaseSeparator>, SeparatorVariants {
  /** Hides a purely visual rule from assistive technology. */
  isDecorative?: boolean;
}

export function Separator({
  className,
  isDecorative = false,
  orientation = "horizontal",
  variant,
  ...props
}: SeparatorProps) {
  const decorative = isDecorative
    ? {
        role: "presentation",
        "aria-hidden": true,
        "aria-orientation": undefined,
      }
    : undefined;
  return (
    <BaseSeparator
      data-slot="separator"
      orientation={orientation}
      {...props}
      {...decorative}
      className={composeClassName(
        separatorVariants({ orientation, variant }),
        className,
      )}
    />
  );
}
