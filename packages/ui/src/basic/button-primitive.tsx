import { useState, type ComponentPropsWithRef } from "react";
import { Button as BaseButton } from "@base-ui/react/button";
import { useRender } from "@base-ui/react/use-render";

export type ButtonPrimitiveProps = ComponentPropsWithRef<typeof BaseButton> & {
  /** Marks the operation the button starts as running: focusable, inert and busy. */
  isPending?: boolean;
};

/** Base UI's button with Flame's focus retention; HeroUI's `Button` styles it. */
export function ButtonPrimitive({
  className,
  type = "button",
  children,
  isPending,
  disabled,
  onClick,
  onKeyDown,
  focusableWhenDisabled,
  onFocus,
  onBlur,
  render,
  ref,
  ...props
}: ButtonPrimitiveProps) {
  const [focused, setFocused] = useState(false);
  // A control disabled under the user's focus (its own command running, its
  // work done) keeps that focus until the user moves on, instead of dropping it
  // to the document. `focusableWhenDisabled` keeps a control tabbable as well.
  const tabbable = isPending || focusableWhenDisabled || (disabled && focused);
  // A popup gives the focus back to a button that its own choice disabled.
  const focusable = tabbable || (disabled && !!props["aria-haspopup"]);
  return (
    <BaseButton
      data-control="button"
      {...props}
      onFocus={(event) => {
        setFocused(true);
        onFocus?.(event);
      }}
      onBlur={(event) => {
        setFocused(false);
        onBlur?.(event);
      }}
      ref={ref}
      disabled={disabled || isPending}
      focusableWhenDisabled={focusable}
      tabIndex={focusable && !tabbable ? -1 : props.tabIndex}
      render={(elementProps, state) => (
        <ButtonElement
          {...elementProps}
          render={render}
          state={state}
          focusableWhenDisabled={focusable}
          nonActivationKeyDown={onKeyDown}
        />
      )}
      type={type}
      onClick={onClick}
      onKeyDown={onKeyDown}
      data-pending={isPending ? "" : undefined}
      aria-busy={isPending || props["aria-busy"]}
      className={className}
    >
      {children}
    </BaseButton>
  );
}

function ButtonElement({
  render,
  state,
  focusableWhenDisabled,
  nonActivationKeyDown,
  onKeyDown,
  ...props
}: useRender.ElementProps<"button"> & {
  render?: ButtonPrimitiveProps["render"];
  state: BaseButton.State;
  focusableWhenDisabled?: boolean;
  nonActivationKeyDown?: ButtonPrimitiveProps["onKeyDown"];
}) {
  return useRender({
    defaultTagName: "button",
    render,
    state: { disabled: state.disabled },
    props: {
      ...props,
      onKeyDown(
        event: Parameters<NonNullable<ButtonPrimitiveProps["onKeyDown"]>>[0],
      ) {
        // Base UI also cancels unrelated native commands while focusably disabled.
        // Keep its activation guard, leaving other keys with their existing owner.
        if (
          state.disabled &&
          focusableWhenDisabled &&
          event.key !== "Enter" &&
          event.key !== " "
        ) {
          nonActivationKeyDown?.(event);
          return;
        }
        onKeyDown?.(event);
      },
    },
  });
}
