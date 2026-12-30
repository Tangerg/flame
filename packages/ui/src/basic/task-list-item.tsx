import { Check } from "@flame/icons/react";
import * as stylex from "@stylexjs/stylex";
import { clsx } from "clsx";
import type { ComponentPropsWithRef, ReactNode } from "react";
import { color, radius } from "../tokens.stylex";
import { Icon } from "./font-scale";

const styles = stylex.create({
  // Stands where a bullet would, in the middle of the first line.
  mark: {
    position: "absolute",
    insetBlockStart: "calc((1lh - 1em) / 2)",
    insetInlineStart: 0,
    display: "flex",
    alignItems: "center",
    justifyContent: "center",
    inlineSize: "1em",
    blockSize: "1em",
    borderWidth: 1.5,
    borderStyle: "solid",
    borderColor: "color-mix(in oklab, var(--foreground) 22%, transparent)",
    borderRadius: radius.step2xs,
    color: "var(--background)",
    backgroundColor: "color-mix(in oklab, var(--foreground) 4%, transparent)",
    userSelect: "none",
  },
  done: { borderColor: "transparent", backgroundColor: color.muted },
});

export function TaskListItem({
  checked,
  label,
  children,
  className,
  ...props
}: ComponentPropsWithRef<"li"> & {
  checked: boolean;
  label: string;
  children: ReactNode;
}) {
  return (
    <li {...props} className={clsx("task-list-item", className)}>
      <span
        role="checkbox"
        aria-checked={checked}
        aria-disabled="true"
        aria-label={label}
        {...stylex.props(styles.mark, checked && styles.done)}
      >
        {checked && <Icon glyph={Check} size="sm" />}
      </span>
      {children}
    </li>
  );
}
