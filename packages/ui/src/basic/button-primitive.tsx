import {
  useState,
  type ComponentPropsWithRef,
  type MouseEvent,
  type Ref,
} from "react";
import { Button as BaseButton } from "@base-ui/react/button";

export interface ButtonPrimitiveProps extends Omit<
  ComponentPropsWithRef<"button">,
  "ref"
> {
  ref?: Ref<HTMLElement>;
  /** Marks the operation the button starts as running: focusable, inert and busy. */
  isPending?: boolean;
  /** Keeps its place in the order of the Tab key while it is disabled. */
  focusableWhenDisabled?: boolean;
  /** For content that no native button can hold, such as paragraphs. */
  as?: "button" | "div" | "span";
  /** A page that it leads to, in place of a command. */
  href?: string;
  /** Opens that page beside this one. */
  target?: "_blank";
}

/**
 * WebKit leaves the focus around a button that was pressed, and a dialog would
 * return it there.
 */
function takePressedFocus({ currentTarget, detail }: MouseEvent<HTMLElement>) {
  const { activeElement } = currentTarget.ownerDocument;
  if (
    detail > 0 &&
    activeElement !== currentTarget &&
    activeElement?.contains(currentTarget)
  ) {
    currentTarget.focus({ preventScroll: true, focusVisible: false });
  }
}

/** The behavior of a button, in the look of the component that draws it. */
export function ButtonPrimitive({
  as = "button",
  type = "button",
  children,
  isPending,
  disabled,
  onClick,
  onKeyDown,
  focusableWhenDisabled,
  onFocus,
  onBlur,
  href,
  target,
  ...props
}: ButtonPrimitiveProps) {
  const [focused, setFocused] = useState(false);
  // A control disabled under the user's focus (its own command running, its
  // work done) keeps that focus until the user moves on, instead of dropping it
  // to the document. `focusableWhenDisabled` keeps a control tabbable as well.
  const tabbable = isPending || focusableWhenDisabled || (disabled && focused);
  // A popup gives the focus back to a button that its own choice disabled.
  const focusable = tabbable || (disabled && !!props["aria-haspopup"]);
  const Element = (href === undefined ? as : "a") as "button";
  const link = href !== undefined && {
    role: "link",
    href,
    target,
    rel: target && "noopener noreferrer",
  };
  return (
    <BaseButton
      data-control="button"
      {...link}
      {...props}
      onClick={(event) => {
        if (props["aria-haspopup"] === "dialog") takePressedFocus(event);
        onClick?.(event);
      }}
      onFocus={(event) => {
        setFocused(true);
        onFocus?.(event);
      }}
      onBlur={(event) => {
        setFocused(false);
        onBlur?.(event);
      }}
      disabled={disabled || isPending}
      focusableWhenDisabled={focusable}
      tabIndex={focusable && !tabbable ? -1 : props.tabIndex}
      nativeButton={Element === "button"}
      render={(element, state) => (
        <Element
          {...element}
          onKeyDown={(event) => {
            // Base UI also cancels unrelated commands while focusably disabled.
            // Keep its activation guard and leave other keys with their owner.
            const isGuarded = event.key === "Enter" || event.key === " ";
            if (state.disabled && focusable && !isGuarded) {
              onKeyDown?.(event);
            } else {
              element.onKeyDown?.(event);
            }
          }}
        />
      )}
      type={Element === "button" ? type : undefined}
      onKeyDown={onKeyDown}
      data-pending={isPending ? "" : undefined}
      aria-busy={isPending || props["aria-busy"]}
    >
      {children}
    </BaseButton>
  );
}
