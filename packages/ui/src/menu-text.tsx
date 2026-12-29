import * as stylex from "@stylexjs/stylex";
import {
  createContext,
  use,
  type ComponentPropsWithRef,
  type ReactNode,
} from "react";
import { clsx } from "clsx";

const styles = stylex.create({
  label: {
    "@layer components": {
      fontSize: "0.875rem",
      lineHeight: "var(--control-line-height-sm)",
      color: "var(--foreground)",
    },
  },
  header: {
    "@layer components": {
      width: "100%",
      paddingInline: "0.5rem",
      paddingTop: "0.375rem",
      paddingBottom: "0.25rem",
      textAlign: "start",
      fontSize: "0.75rem",
      lineHeight: "var(--control-line-height-xs)",
      fontWeight: 500,
      color: "var(--muted)",
    },
  },
});

/** Set by a menu section, whose heading then names the group. */
export const HeaderContext = createContext<
  ((props: ComponentPropsWithRef<"div">) => ReactNode) | null
>(null);

/** The words of a menu item that also holds a glyph or a mark. */
export function Label({ className, ...props }: ComponentPropsWithRef<"span">) {
  return (
    <span
      data-slot="label"
      {...props}
      className={clsx(stylex.props(styles.label).className, className)}
    />
  );
}

export function Header({ className, ...props }: ComponentPropsWithRef<"div">) {
  const GroupLabel = use(HeaderContext);
  const classes = clsx(stylex.props(styles.header).className, className);
  if (GroupLabel) {
    return <GroupLabel data-slot="header" {...props} className={classes} />;
  }
  return (
    <header
      data-slot="header"
      {...(props as ComponentPropsWithRef<"header">)}
      className={classes}
    />
  );
}
