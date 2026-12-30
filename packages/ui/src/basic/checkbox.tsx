import { Check, Minus } from "@flame/icons/react";
import { Checkbox as BaseCheckbox } from "@base-ui/react/checkbox";
import type { ComponentPropsWithRef, ReactNode } from "react";
import { checkboxClasses } from "./checkbox.stylex";
import { composeClassName } from "../class-name";

export interface CheckboxProps extends Omit<
  ComponentPropsWithRef<typeof BaseCheckbox.Root>,
  "children" | "nativeButton" | "render"
> {
  /** Names the checkbox beside it. Otherwise its field or `aria-label` does. */
  children?: ReactNode;
}

export function Checkbox({ children, className, ...props }: CheckboxProps) {
  return (
    <BaseCheckbox.Root
      data-slot="checkbox"
      {...props}
      className={composeClassName(checkboxClasses.root, className)}
      render={(root, state) => (
        <span {...root}>
          <span className={checkboxClasses.box(state)}>
            <Check
              aria-hidden="true"
              className={checkboxClasses.checkmark(
                state.checked && !state.indeterminate,
              )}
            />
            <Minus
              size={14}
              aria-hidden="true"
              className={checkboxClasses.partial(state.indeterminate)}
            />
          </span>
          {children}
        </span>
      )}
    />
  );
}
