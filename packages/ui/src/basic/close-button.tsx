import { X } from "@flame/icons/react";
import { Button, type ButtonProps } from "./button";
import { Icon } from "./font-scale";

export interface CloseButtonProps extends Omit<
  ButtonProps,
  | "children"
  | "variant"
  | "tone"
  | "size"
  | "shape"
  | "isIconOnly"
  | "fullWidth"
> {
  "aria-label": string;
}

/** Closes what it stands in, or empties it. */
export function CloseButton(props: CloseButtonProps) {
  return (
    <Button {...props} variant="ghost" tone="muted" size="xs" isIconOnly>
      <Icon glyph={X} size="sm" />
    </Button>
  );
}
