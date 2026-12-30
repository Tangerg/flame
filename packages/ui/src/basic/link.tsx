import { ArrowUpRight } from "@flame/icons/react";
import { useRender } from "@base-ui/react/use-render";
import * as stylex from "@stylexjs/stylex";
import type { ComponentPropsWithRef, ReactNode } from "react";
import { clsx } from "clsx";
import { usePressFeedback } from "./press-feedback";
import { linkVariants } from "./link.styles";

const slots = linkVariants();

const styles = stylex.create({
  // A long address wraps like any text, and what follows it stays with its last word.
  root: {
    display: "inline",
    boxDecorationBreak: "clone",
    "-webkit-box-decoration-break": "clone",
  },
  icon: { verticalAlign: "middle" },
  quiet: { color: "inherit", fontWeight: "inherit" },
});

const WORD_JOINER = "\u2060";

export interface LinkProps extends ComponentPropsWithRef<"a"> {
  render?: useRender.RenderProp;
}

function LinkRoot({ className, render, ...props }: LinkProps) {
  const press = usePressFeedback(props, { allowSpace: false });
  const disabled =
    props["aria-disabled"] === true || props["aria-disabled"] === "true";
  return useRender({
    defaultTagName: "a",
    render,
    props: {
      "data-slot": "link",
      ...props,
      ...press.events,
      className: clsx(
        slots.base(press.pressed && !disabled),
        stylex.props(styles.root).className,
        className,
      ),
    },
  });
}

function LinkIcon({
  children,
  className,
  ...props
}: ComponentPropsWithRef<"span">) {
  return (
    <>
      {WORD_JOINER}
      <span
        data-slot="link-icon"
        {...props}
        className={clsx(
          slots.icon(children == null),
          stylex.props(styles.icon).className,
          className,
        )}
      >
        {children ?? <ArrowUpRight size={12} data-slot="link-default-icon" />}
      </span>
    </>
  );
}

function External({
  href,
  quiet,
  children,
}: {
  href: string;
  quiet?: boolean;
  children?: ReactNode;
}) {
  const url = URL.parse(href);
  const text = children ?? href;
  if (
    !url ||
    (url.protocol !== "https:" && url.protocol !== "http:") ||
    url.username ||
    url.password
  ) {
    return <>{text}</>;
  }
  return (
    <LinkRoot
      href={url.href}
      target="_blank"
      rel="noopener noreferrer"
      {...stylex.props(quiet && styles.quiet)}
    >
      {text}
      <LinkIcon />
    </LinkRoot>
  );
}

export const Link = Object.assign(LinkRoot, {
  Root: LinkRoot,
  Icon: LinkIcon,
  External,
});
