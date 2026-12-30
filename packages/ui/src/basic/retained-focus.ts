import type { Field } from "@base-ui/react/field";
import { useState, type ComponentPropsWithRef } from "react";

export type ControlProps = ComponentPropsWithRef<typeof Field.Control>;

/**
 * A field disabled under the user's focus, usually by the command it submitted,
 * keeps that focus for a command that is refused, as `ButtonPrimitive` does.
 */
export function useRetainedFocus<Props extends ControlProps>({
  disabled,
  readOnly,
  onFocus,
  onBlur,
  ...props
}: Props) {
  const [focused, setFocused] = useState(false);
  const retained = disabled && focused;
  return {
    ...props,
    disabled: disabled && !focused,
    readOnly: readOnly || retained,
    "aria-disabled": retained || props["aria-disabled"],
    onFocus(event: Parameters<NonNullable<typeof onFocus>>[0]) {
      setFocused(true);
      onFocus?.(event);
    },
    onBlur(event: Parameters<NonNullable<typeof onBlur>>[0]) {
      setFocused(false);
      onBlur?.(event);
    },
  };
}
