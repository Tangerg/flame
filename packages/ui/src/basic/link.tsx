import { ArrowUpRight } from "@flame/icons/react";
import * as stylex from "@stylexjs/stylex";
import type { ReactNode } from "react";
import { clsx } from "clsx";
import { controlStyles } from "../control.styles";
import { color, motion, radius, space, weight } from "../tokens.stylex";
import { ButtonPrimitive, type ButtonPrimitiveProps } from "./button-primitive";
import { Icon } from "./font-scale";
import { usePressFeedback } from "./press-feedback";

const styles = stylex.create({
  // A long address wraps like any text, and what follows it stays with its last word.
  link: {
    "@layer components": {
      display: "inline",
      boxDecorationBreak: "clone",
      "-webkit-box-decoration-break": "clone",
      borderRadius: radius.sm,
      color: color.foreground,
      fontWeight: weight.medium,
      cursor: "var(--cursor-interactive)",
      textDecorationLine: "underline",
      textDecorationThickness: "1.5px",
      textUnderlineOffset: "4px",
      textDecorationColor: {
        default: "transparent",
        ":hover:not(:active)": {
          default: null,
          "@media (hover: hover)": `color-mix(in oklab, ${color.muted} 50%, transparent)`,
        },
        ":active": color.muted,
      },
      transitionProperty: "text-decoration-color",
      transitionDuration: motion.color,
      transitionTimingFunction: motion.easeState,
    },
  },
  quiet: { "@layer components": { color: "inherit", fontWeight: "inherit" } },
  pressed: { "@layer components": { textDecorationColor: color.muted } },
  arrow: {
    display: "inline",
    marginInlineStart: space.s1,
    verticalAlign: "0.05em",
    opacity: 0.6,
  },
});

const WORD_JOINER = "\u2060";

function linkClassName(quiet: boolean | undefined, isPressed: boolean) {
  return stylex.props(
    styles.link,
    controlStyles.ringOutside,
    quiet && styles.quiet,
    isPressed && styles.pressed,
  ).className;
}

export interface LinkProps extends ButtonPrimitiveProps {
  /** Reads like the text around it until it is pointed at. */
  quiet?: boolean;
}

/** A command among words. `Link.External` leads to a page of the web. */
function LinkRoot({ className, quiet, ...props }: LinkProps) {
  const press = usePressFeedback(props);
  return (
    <ButtonPrimitive
      data-slot="link"
      {...props}
      {...press.events}
      className={clsx(linkClassName(quiet, press.pressed), className)}
    />
  );
}

/** Says that the link leads somewhere else. */
function LinkIcon() {
  return (
    <>
      {WORD_JOINER}
      <Icon glyph={ArrowUpRight} size="xs" {...stylex.props(styles.arrow)} />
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
  const press = usePressFeedback({}, { allowSpace: false });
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
    <a
      data-slot="link"
      href={url.href}
      target="_blank"
      rel="noopener noreferrer"
      {...press.events}
      className={linkClassName(quiet, press.pressed)}
    >
      {text}
      <LinkIcon />
    </a>
  );
}

export const Link = Object.assign(LinkRoot, { Icon: LinkIcon, External });
