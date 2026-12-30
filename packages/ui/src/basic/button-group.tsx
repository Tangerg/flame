import * as stylex from "@stylexjs/stylex";
import { createContext, type ComponentPropsWithRef } from "react";
import { clsx } from "clsx";

const styles = stylex.create({
  group: { "@layer components": { display: "inline-flex" } },
});

/** Set for the buttons of a group. */
export const ButtonGroupContext = createContext<{ isPending: boolean } | null>(
  null,
);

export interface ButtonGroupProps extends ComponentPropsWithRef<"div"> {
  /** One of them is at work: the others wait for it without looking disabled. */
  isPending?: boolean;
}

/** Buttons joined into one. */
export function ButtonGroup({
  isPending = false,
  className,
  ...props
}: ButtonGroupProps) {
  return (
    <ButtonGroupContext value={{ isPending }}>
      <div
        role="group"
        aria-disabled={isPending || undefined}
        data-slot="button-group"
        {...props}
        className={clsx(stylex.props(styles.group).className, className)}
      />
    </ButtonGroupContext>
  );
}
