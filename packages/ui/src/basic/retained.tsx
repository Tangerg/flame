import * as stylex from "@stylexjs/stylex";
import { clsx } from "clsx";
import type { ComponentPropsWithRef, RefObject } from "react";
import { ContentVisibility } from "../content-visibility";
import { motion } from "../tokens.stylex";

const skip = stylex.keyframes({
  from: { contentVisibility: "hidden" },
  to: { contentVisibility: "hidden" },
});

const styles = stylex.create({
  gone: {
    visibility: "hidden",
    transitionProperty: "visibility",
    animationName: skip,
    animationDuration: "1ms",
    animationFillMode: "forwards",
  },
});

// The browser passes over what is gone. Motions without an end have to rest by then, since
// nothing reaches them any more, and WebKit would drop what is still leaving.
const REST = "100ms";

const slides = stylex.create({
  none: { transitionDuration: "0s", animationDelay: REST },
  panel: {
    transitionDuration: motion.med,
    animationDelay: `calc(${motion.med} + ${REST})`,
  },
  drawer: {
    transitionDuration: "var(--dur-drawer)",
    animationDelay: `calc(var(--dur-drawer) + ${REST})`,
  },
});

/** How one part of a window makes room for another. */
export type Slide = keyof typeof slides;

export interface RetainedProps extends ComponentPropsWithRef<"div"> {
  shown: boolean;
  /** It stays in sight until what takes its place has arrived. */
  slide?: Slide;
  /** Takes the focus of a dialog that closes because its place went out of sight. */
  fallbackFocus?: RefObject<HTMLElement | null>;
}

/**
 * What a reader comes back to: out of sight it keeps its drafts and where it was scrolled to,
 * and costs next to nothing.
 */
export function Retained({
  shown,
  slide = "none",
  fallbackFocus,
  className,
  children,
  ...props
}: RetainedProps) {
  return (
    <div
      {...props}
      inert={!shown}
      aria-hidden={!shown || undefined}
      className={clsx(
        className,
        !shown && stylex.props(styles.gone, slides[slide]).className,
      )}
    >
      <ContentVisibility visible={shown} fallbackFocus={fallbackFocus}>
        {children}
      </ContentVisibility>
    </div>
  );
}
