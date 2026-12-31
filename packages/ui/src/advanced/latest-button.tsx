import * as stylex from "@stylexjs/stylex";
import { ArrowDown } from "@flame/icons/react";
import { useLayoutEffect, useRef } from "react";
import { Button } from "../basic/button";
import { handoffFocus } from "../focus";
import { Icon } from "../basic/font-scale";
import { readingViewport, takeToEnd } from "./reading-end";
import type { ReadingState } from "./reading-list";
import { corner, motion, room, space } from "../tokens.stylex";
import { Tooltip } from "../basic/tooltip";

const styles = stylex.create({
  reveal: {
    display: "flex",
    justifyContent: "center",
    minWidth: 0,
    pointerEvents: "none",
    transitionProperty: "translate, opacity",
    transitionDuration: motion.fast,
    transitionTimingFunction: motion.easeOut,
  },
  overlay: {
    position: "absolute",
    zIndex: 1,
    insetBlockEnd: space.s2,
    insetInline: space.s2,
  },
  hidden: {
    visibility: "hidden",
    translate: `0 ${space.s1_5}`,
    opacity: 0,
    transitionDuration: motion.instant,
  },
  // The text that runs on under the button stays clear of its edge.
  halo: { display: "flex", boxShadow: `0 0 6px 3px ${room.ground}` },
  shown: { pointerEvents: "auto" },
});

export interface LatestButtonProps {
  reader: ReadingState | null;
  label: string;
  inline?: boolean;
  isInstant?: boolean;
  preserveFocus?: (trigger: HTMLButtonElement) => boolean;
}

export function LatestButton({
  reader,
  label,
  inline = false,
  isInstant,
  preserveFocus,
}: LatestButtonProps) {
  const button = useRef<HTMLButtonElement>(null);
  const visible = reader?.atEnd === false;
  const list = reader?.list;
  useLayoutEffect(() => {
    if (!visible && button.current) {
      handoffFocus(button.current, readingViewport(list));
    }
  }, [visible, list]);

  return (
    <div
      {...stylex.props(
        styles.reveal,
        !inline && styles.overlay,
        !visible && styles.hidden,
      )}
    >
      <span
        {...stylex.props(corner.pill, styles.halo, visible && styles.shown)}
      >
        <Tooltip disabled={!visible}>
          <Button
            ref={button}
            type="button"
            aria-label={label}
            variant="raised"
            shape="pill"
            isIconOnly
            inert={!visible}
            onMouseDown={(event) => {
              if (event.button === 0 && preserveFocus?.(event.currentTarget)) {
                event.preventDefault();
              }
            }}
            onClick={({ currentTarget }) => {
              if (!visible || !list) return;
              const viewport = readingViewport(list);
              if (!viewport) return;
              if (!preserveFocus?.(currentTarget)) {
                viewport.focus({ preventScroll: true });
              }
              takeToEnd(list, { isInstant });
            }}
          >
            <Icon glyph={ArrowDown} size="lg" />
          </Button>
          <Tooltip.Content>{label}</Tooltip.Content>
        </Tooltip>
      </span>
    </div>
  );
}
