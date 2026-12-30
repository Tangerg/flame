import {
  Children,
  cloneElement,
  createContext,
  isValidElement,
  use,
  type ComponentPropsWithRef,
} from "react";
import { clsx } from "clsx";
import {
  buttonGroupVariants,
  type ButtonGroupVariants,
} from "./button-group.styles";
import type { ButtonVariants } from "./button.styles";

interface ButtonGroupContext {
  slots?: ReturnType<typeof buttonGroupVariants>;
  orientation?: "horizontal" | "vertical";
  size?: ButtonVariants["size"];
  variant?: ButtonVariants["variant"];
  fullWidth?: boolean;
  disabled?: boolean;
  isPending?: boolean;
}

export const ButtonGroupContext = createContext<ButtonGroupContext>({});

/**
 * Only direct children inherit the group's dress; a button inside a child's popup keeps its own.
 */
export const BUTTON_GROUP_CHILD = "__button_group_child";

export interface ButtonGroupProps
  extends ComponentPropsWithRef<"div">, ButtonGroupVariants {
  orientation?: "horizontal" | "vertical";
  size?: ButtonVariants["size"];
  variant?: ButtonVariants["variant"];
  disabled?: boolean;
  /** One of them is at work: the others wait for it without looking disabled. */
  isPending?: boolean;
}

function ButtonGroupRoot({
  children,
  className,
  fullWidth,
  orientation = "horizontal",
  size,
  variant,
  disabled,
  isPending,
  ...props
}: ButtonGroupProps) {
  const slots = buttonGroupVariants({ fullWidth, orientation });
  return (
    <ButtonGroupContext
      value={{
        slots,
        size,
        variant,
        orientation,
        fullWidth: fullWidth ?? undefined,
        disabled,
        isPending,
      }}
    >
      <div
        role="group"
        aria-disabled={disabled || isPending || undefined}
        aria-orientation={orientation ?? undefined}
        data-slot="button-group"
        {...props}
        className={clsx(slots.base(), className)}
      >
        {Children.map(children, (child) =>
          isValidElement(child)
            ? cloneElement(child, { [BUTTON_GROUP_CHILD]: true } as object)
            : child,
        )}
      </div>
    </ButtonGroupContext>
  );
}

function ButtonGroupSeparator({
  className,
  ...props
}: ComponentPropsWithRef<"span">) {
  const { slots } = use(ButtonGroupContext);
  return (
    <span
      aria-hidden="true"
      data-slot="button-group-separator"
      {...props}
      className={clsx(slots?.separator(), className)}
    />
  );
}

export const ButtonGroup = Object.assign(ButtonGroupRoot, {
  Separator: ButtonGroupSeparator,
});
