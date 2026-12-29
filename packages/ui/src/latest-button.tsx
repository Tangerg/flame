import * as stylex from "@stylexjs/stylex";
import { ArrowDown } from "@flame/icons/react";
import { useLayoutEffect, useRef } from "react";
import { Button } from "./button";
import { handoffFocus } from "./focus";
import { Icon } from "./font-scale";
import { readingViewport, type ReadingState } from "./reading-list";
import { selectionDurationMs } from "./selection-motion";
import { corner, motion, space, surface } from "./tokens.stylex";
import { Tooltip } from "./tooltip";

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
  button: {
    "--button-bg": surface.floating,
    boxShadow: {
      ":not(:focus-visible)": "var(--latest-shadow, var(--surface-shadow))",
    },
  },
  shown: { pointerEvents: "auto" },
  action: { gap: space.s1_5, paddingInline: space.s3, maxWidth: "100%" },
  label: { overflow: "hidden", textOverflow: "ellipsis", whiteSpace: "nowrap" },
});

export interface LatestButtonProps {
  reader: ReadingState | null;
  label: string;
  inline?: boolean;
  isInstant?: boolean;
  action?: { label: string; open(origin: HTMLButtonElement): void };
  preserveFocus?: (trigger: HTMLButtonElement) => boolean;
}

export function LatestButton({
  reader,
  label,
  inline = false,
  isInstant,
  action,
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
      <Tooltip disabled={!visible || !!action}>
        <Button
          ref={button}
          type="button"
          aria-label={action?.label ?? label}
          variant="tertiary"
          isIconOnly={!action}
          inert={!visible}
          onMouseDown={(event) => {
            if (
              !action &&
              event.button === 0 &&
              preserveFocus?.(event.currentTarget)
            ) {
              event.preventDefault();
            }
          }}
          onClick={({ currentTarget }) => {
            if (!visible || !list) return;
            if (action) return action.open(currentTarget);
            const viewport = readingViewport(list);
            if (!viewport) return;
            if (!preserveFocus?.(currentTarget)) {
              viewport.focus({ preventScroll: true });
            }
            const { data, distanceFromEnd, scrollLength, sizeAtIndex } =
              list.getState();
            const animated =
              !isInstant &&
              selectionDurationMs() > 0 &&
              distanceFromEnd <= scrollLength &&
              data.length > 0 &&
              sizeAtIndex(data.length - 1) > 0;
            void list.scrollToEnd({ animated });
          }}
          {...stylex.props(
            corner.pill,
            styles.button,
            visible && styles.shown,
            action && styles.action,
          )}
        >
          <Icon glyph={ArrowDown} size={action ? "md" : "lg"} />
          {action && (
            <span {...stylex.props(styles.label)}>{action.label}</span>
          )}
        </Button>
        <Tooltip.Content>{label}</Tooltip.Content>
      </Tooltip>
    </div>
  );
}
