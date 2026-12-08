import { useRender } from "@base-ui/react/use-render";
import type { ComponentPropsWithRef } from "react";
import { clsx } from "clsx";
import { ExternalLinkIcon } from "./icons";
import { linkVariants } from "./link.styles";

const slots = linkVariants();

export interface LinkProps extends ComponentPropsWithRef<"a"> {
  render?: useRender.RenderProp;
}

function LinkRoot({ className, render, ...props }: LinkProps) {
  return useRender({
    defaultTagName: "a",
    render,
    props: {
      "data-slot": "link",
      ...props,
      className: clsx(slots.base(), className),
    },
  });
}

function LinkIcon({
  children,
  className,
  ...props
}: ComponentPropsWithRef<"span">) {
  return (
    <span
      data-slot="link-icon"
      {...props}
      className={clsx(slots.icon(children == null), className)}
    >
      {children ?? <ExternalLinkIcon data-slot="link-default-icon" />}
    </span>
  );
}

export const Link = Object.assign(LinkRoot, { Root: LinkRoot, Icon: LinkIcon });
