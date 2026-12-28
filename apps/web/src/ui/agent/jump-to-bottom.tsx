import * as stylex from "@stylexjs/stylex";
import { type Ref, useLayoutEffect, useRef } from "react";
import { Button, handoffFocus, Tooltip } from "@flame/ui";
import { corner, layout, motion, space, surface } from "@flame/ui/tokens.stylex";
import { useMotionScale } from "@/lib/appearance";
import { useT } from "@/lib/i18n/index";
import { Icon } from "@/ui/icons/index";
import { focusedDraft, retainDraftFocus } from "./composer-surface";
import { transcriptViewport, type TranscriptReader } from "./transcript-reader";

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
  controls: { position: "relative", display: "flex", alignItems: "center" },
  besideRequest: { position: "absolute", insetInlineStart: `calc(100% + ${space.s2})` },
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
  request: { gap: space.s1_5, paddingInline: space.s3 },
  requestOrigin: {
    position: "absolute",
    visibility: "hidden",
    pointerEvents: "none",
  },
});

export function AgentJumpToBottom({
  reader,
  placement,
  dockRef,
  pending,
  inspectingRequest = false,
}: {
  reader: Pick<TranscriptReader, "list" | "atEnd"> | null;
  placement: JumpDockPlacement;
  dockRef?: Ref<HTMLDivElement>;
  pending?: { label: string; childRunId: string | null; open: (origin: HTMLElement) => void };
  inspectingRequest?: boolean;
}) {
  const t = useT();
  const motionScale = useMotionScale();
  const button = useRef<HTMLButtonElement>(null);
  const visible = reader?.atEnd === false;
  useLayoutEffect(() => {
    if (reader?.atEnd && button.current)
      handoffFocus(button.current, transcriptViewport(reader.list));
  }, [reader]);

  const aboveComposer = placement === "above-composer";
  const child = aboveComposer && pending?.childRunId ? pending : undefined;
  const request = child ? undefined : pending;
  const label = request?.label ?? t("chat.jumpToBottom");
  const floating = aboveComposer && (!child || inspectingRequest);
  return (
    <div
      ref={dockRef}
      data-slot={aboveComposer ? "composer-jump" : undefined}
      {...stylex.props(styles.dock, floating ? styles.aboveComposer : styles.readerFooter)}
    >
      <div {...stylex.props(styles.controls)}>
        {/* Keep the inspection origin mounted for keyboard return. */}
        {child && (
          <Button
            variant="tertiary"
            size="md"
            type="button"
            onClick={({ currentTarget }) => child.open(currentTarget)}
            {...stylex.props(
              corner.pill,
              styles.button,
              styles.request,
              inspectingRequest ? styles.requestOrigin : styles.shown,
            )}
          >
            <Icon name="bot" full />
            {child.label}
          </Button>
        )}
        <div
          {...stylex.props(
            styles.reveal,
            child && !inspectingRequest && styles.besideRequest,
            !visible && styles.hidden,
          )}
        >
          <Tooltip disabled={!!request}>
            <Button
              ref={button}
              type="button"
              aria-label={label}
              aria-hidden={!visible}
              onMouseDown={request ? undefined : retainDraftFocus}
              onClick={({ currentTarget }) => {
                if (!visible) return;
                if (request) return request.open(currentTarget);
                if (!reader) return;
                const viewport = transcriptViewport(reader.list);
                if (!viewport) return;
                if (!focusedDraft(currentTarget)) viewport.focus({ preventScroll: true });
                const { data, distanceFromEnd, sizeAtIndex, scrollLength } = reader.list.getState();
                // A new reply off screen has only an estimated height. Gliding to
                // that estimate restarts the animation as its blocks appear.
                const animated =
                  motionScale > 0 &&
                  distanceFromEnd <= scrollLength &&
                  data.length > 0 &&
                  sizeAtIndex(data.length - 1) > 0;
                void reader.list.scrollToEnd({ animated });
              }}
              tabIndex={visible ? 0 : -1}
              {...stylex.props(
                corner.pill,
                styles.button,
                floating && styles.floatingButton,
                visible && styles.shown,
                request && styles.request,
              )}
              variant="tertiary"
              isIconOnly={!request}
              size="md"
            >
              <Icon name="arrow-down" size={request ? "md" : "lg"} full />
              {request?.label}
            </Button>
            <Tooltip.Content>{label}</Tooltip.Content>
          </Tooltip>
        </div>
      </div>
    </div>
  );
}
