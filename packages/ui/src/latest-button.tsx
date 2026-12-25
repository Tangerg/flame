import * as stylex from "@stylexjs/stylex";
import { ArrowDown } from "@flame/icons/react";
import { useLayoutEffect, useRef } from "react";
import { handoffFocus } from "./focus";
import { Icon } from "./font-scale";
import type { ReadingListHandle } from "./reading-list";
import { selectionDurationMs } from "./selection-motion";
import { corner, motion, space, surface } from "./tokens.stylex";
import { Tooltip } from "./tooltip";

const styles = stylex.create({
  button: {
    "--button-bg": surface.floating,
    position: "absolute",
    zIndex: 1,
    insetBlockEnd: space.s2,
    insetInlineStart: "calc(50% - var(--button-size) / 2)",
    boxShadow: { ":not(:focus-visible)": "var(--surface-shadow)" },
    transitionProperty: "translate, opacity",
    transitionDuration: motion.fast,
    transitionTimingFunction: motion.easeOut,
  },
  atEnd: { translate: `0 ${space.s1_5}`, opacity: 0 },
});

/**
 * The way back to the end of a list for a reader who went up. It floats over
 * the last lines of the positioned box that holds the list.
 */
export function LatestButton({
  label,
  list,
  atEnd,
  isInstant,
}: {
  label: string;
  list: ReadingListHandle | undefined;
  atEnd: boolean;
  /** A list that grows by many lines a second runs away from a glide. */
  isInstant?: boolean;
}) {
  const button = useRef<HTMLButtonElement>(null);
  useLayoutEffect(() => {
    if (atEnd && button.current)
      handoffFocus(button.current, list?.getScrollableNode());
  }, [atEnd, list]);
  return (
    <Tooltip.Button
      ref={button}
      aria-label={label}
      variant="tertiary"
      isIconOnly
      inert={atEnd}
      onClick={() => {
        list?.getScrollableNode()?.focus({ preventScroll: true });
        void list?.scrollToEnd({
          animated: !isInstant && selectionDurationMs() > 0,
        });
      }}
      {...stylex.props(corner.pill, styles.button, atEnd && styles.atEnd)}
    >
      <Icon glyph={ArrowDown} />
    </Tooltip.Button>
  );
}
