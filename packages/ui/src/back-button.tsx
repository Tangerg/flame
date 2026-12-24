import { ChevronLeft } from "@flame/icons/react";
import type { ButtonProps } from "./button";
import { Icon } from "./font-scale";
import { Tooltip } from "./tooltip";

/** Leads from one entry back to the list it was opened from. */
export function BackButton({
  label,
  ...props
}: Pick<ButtonProps, "ref" | "onClick" | "disabled"> & { label: string }) {
  return (
    <Tooltip.Button
      {...props}
      aria-label={label}
      data-chrome-focus=""
      variant="ghost"
      size="sm"
      isIconOnly
    >
      <Icon glyph={ChevronLeft} />
    </Tooltip.Button>
  );
}
