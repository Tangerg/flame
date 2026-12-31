import * as stylex from "@stylexjs/stylex";
import { clsx } from "clsx";
import type { ComponentPropsWithRef } from "react";
import { actionVisibility } from "../action-visibility";
import { focusBar, focusBarAlong } from "../focus-bar";
import { layout, space } from "../tokens.stylex";

const GAP = space.s2;

const styles = stylex.create({
  frame: {
    position: "relative",
    display: "flex",
    flexDirection: "column",
    gap: GAP,
    minWidth: 0,
    "::before": {
      insetBlockStart: layout.readingFade,
      marginBlockEnd: `calc(-1 * (var(--control-height-sm) + ${GAP}))`,
      marginInlineStart: `calc(-1 * ${space.s4})`,
    },
  },
  sent: {
    alignItems: "flex-end",
    containerType: "inline-size",
    "::before": {
      marginInlineEnd: `calc(-1 * ${space.s2_5})`,
      translate: `0 ${space.s2}`,
    },
  },
  awaiting: {
    paddingBlockEnd: `calc(${GAP} + var(--control-height-sm))`,
  },
});

/**
 * Holds one message of a conversation. The keyboard reaches it as a whole, which a bar beside
 * it shows, and the `MessageActions` in it come in on approach.
 */
export function MessageFrame({
  sent = false,
  awaitsActions = false,
  className,
  ...props
}: Omit<ComponentPropsWithRef<"div">, "style"> & {
  /** What the reader said stands at the end. */
  sent?: boolean;
  /** Keeps the room of actions that are yet to come, so that the end stays where it is. */
  awaitsActions?: boolean;
}) {
  return (
    <div
      tabIndex={-1}
      {...props}
      data-slot="message-frame"
      className={clsx(
        stylex.props(
          !sent && actionVisibility.host,
          focusBar.pane,
          focusBarAlong.self,
          focusBarAlong.passages,
          styles.frame,
          sent && styles.sent,
          awaitsActions && styles.awaiting,
        ).className,
        className,
      )}
    />
  );
}
