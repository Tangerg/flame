import * as stylex from "@stylexjs/stylex";
import { type Ref, useLayoutEffect, useRef } from "react";
import { Button, handoffFocus, Tooltip } from "@flame/ui";
import { corner, layout, motion, space, surface } from "@flame/ui/tokens.stylex";
import { useMotionScale } from "@/lib/appearance";
import { useT } from "@/lib/i18n/index";
import { Icon } from "@/ui/icons/index";
import type { TranscriptReader } from "./transcript-reader";

type JumpDockPlacement = "above-composer" | "reader-footer";

const styles = stylex.create({
  dock: { pointerEvents: "none" },
  aboveComposer: {
    position: "absolute",
    left: "50%",
    translate: "-50% 0",
    zIndex: 3,
    bottom: "calc(100% + var(--transcript-jump-gap))",
  },
  readerFooter: {
    display: "flex",
    justifyContent: "center",
    alignItems: "center",
    flexShrink: 0,
    paddingBlockStart: layout.controlGap,
    paddingBlockEnd: "var(--transcript-jump-gap)",
  },
  reveal: {
    display: "flex",
    transitionProperty: "translate, opacity",
    transitionTimingFunction: motion.easeOut,
    transitionDuration: motion.fast,
  },
  hidden: { translate: `0 ${space.s1_5}`, opacity: 0, transitionDuration: motion.instant },
  button: {
    "--button-bg": surface.floating,
    boxShadow: { ":not(:focus-visible)": "var(--surface-shadow)" },
  },
  floatingButton: {
    boxShadow: {
      ":not(:focus-visible)": "var(--surface-shadow), 0 0 6px 3px var(--app-content-surface)",
    },
  },
  shown: { pointerEvents: "auto" },
});

export function AgentJumpToBottom({
  reader,
  placement,
  dockRef,
}: {
  reader: Pick<TranscriptReader, "list" | "atEnd"> | null;
  placement: JumpDockPlacement;
  dockRef?: Ref<HTMLDivElement>;
}) {
  const t = useT();
  const motionScale = useMotionScale();
  const button = useRef<HTMLButtonElement>(null);
  const visible = reader?.atEnd === false;
  useLayoutEffect(() => {
    if (reader?.atEnd && button.current)
      handoffFocus(button.current, reader.list.getScrollableNode());
  }, [reader]);

  const label = t("chat.jumpToBottom");
  const aboveComposer = placement === "above-composer";
  return (
    <div
      ref={dockRef}
      data-slot={aboveComposer ? "composer-jump" : undefined}
      {...stylex.props(styles.dock, aboveComposer ? styles.aboveComposer : styles.readerFooter)}
    >
      <div {...stylex.props(styles.reveal, !visible && styles.hidden)}>
        <Tooltip>
          <Button
            ref={button}
            type="button"
            aria-label={label}
            aria-hidden={!visible}
            onClick={() => {
              if (!visible) return;
              reader.list.getScrollableNode()?.focus({ preventScroll: true });
              void reader.list.scrollToEnd({ animated: motionScale > 0 });
            }}
            tabIndex={visible ? 0 : -1}
            {...stylex.props(
              corner.pill,
              styles.button,
              aboveComposer && styles.floatingButton,
              visible && styles.shown,
            )}
            variant="tertiary"
            isIconOnly
            size="md"
          >
            <Icon name="arrow-down" size="lg" full />
          </Button>
          <Tooltip.Content>{label}</Tooltip.Content>
        </Tooltip>
      </div>
    </div>
  );
}
