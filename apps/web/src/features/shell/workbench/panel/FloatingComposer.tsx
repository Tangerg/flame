import * as stylex from "@stylexjs/stylex";
import { NoticeTray, handoffFocus } from "@flame/ui";
import { useCallback, useRef, type ReactNode, type RefObject } from "react";
import { retainDraftFocus } from "@/ui/agent/index";
import { useT } from "@/lib/i18n/index";
import { Slot } from "@/extensions/host/Slot";
import { ClosedSessionRow } from "@/features/shell/workbench/panel/ClosedSessionRow";
import { ComposerEnvironment } from "@/features/shell/workbench/panel/ComposerEnvironment";
import { ConnectionRow } from "@/features/shell/workbench/panel/ConnectionRow";
import { SessionProblemRow } from "@/features/shell/workbench/panel/SessionProblemRow";
import { UnknownOutcomesRow } from "@/features/shell/workbench/panel/UnknownOutcomesRow";
import { useComposer } from "@/features/composer/public/composer";
import { UnansweredInputRows, UnfinishedHistoryRows } from "@/features/composer/public/ui";
import { draft, layout, space, toast } from "@flame/ui/tokens.stylex";
import { MarkdownNotice, readingColumn as rc } from "@/features/chat/public/message/rendering";

const TRAY_LIMIT =
  "min(var(--composer-frame-height, 100cqh) * 0.4, max(var(--control-target-min), var(--composer-available-height) - var(--composer-resting-height)))";
const LINE = "var(--fs-prose) * var(--leading-body)";

const fc = stylex.create({
  overlay: {
    "--composer-message-room": { default: "0px", ":is([data-toasts] *)": toast.room },
    "--composer-available-height": `calc(var(--composer-frame-height, 100cqh) - var(--composer-transcript-gap) - ${layout.controlHeight} - 1rem - var(--composer-message-room))`,
    "--composer-floor-padding": {
      default: space.s3,
      "@container conversation (min-width: 640px)": space.s4,
    },
    "--composer-text-height": {
      default: `calc(${LINE} * 1.5)`,
      "@container (max-height: 24rem)": `calc(${LINE})`,
    },
    "--composer-resting-height": `calc(var(--composer-text-height) + ${draft.above} + ${draft.below} + var(--composer-footer-height, 0px) + var(--composer-floor-padding))`,
    // Reading can shorten the draft's scrolling area while keeping the wrapped toolbar in view.
    "--composer-draft-height-limit":
      "min(var(--composer-available-height), max(var(--composer-resting-height), var(--composer-frame-height, 100cqh) * var(--composer-height-share, 1)))",
    pointerEvents: "none",
    position: "relative",
    flexShrink: 0,
    zIndex: 2,
    display: "flex",
    maxHeight: "var(--composer-available-height)",
    flexDirection: "column",
  },
  holder: {
    pointerEvents: "auto",
    position: "relative",
    // Keep the open form ahead of the draft even when only one fits in the viewport.
    display: { default: "flex", ":has([data-slot=composer-request])": "block" },
    minHeight: 0,
    flexDirection: "column",
    overflowY: "auto",
    overscrollBehavior: "contain",
    // Keep the composer perimeter inside the scrollport without shifting its reading edges.
    padding: `2px ${space.s3} ${space.s3}`,
    margin: `-2px calc(-1 * ${space.s3}) calc(-1 * ${space.s3})`,
    scrollPaddingBlock: space.s3,
  },
  floor: {
    position: "relative",
    display: "flex",
    minHeight: 0,
    flexDirection: "column",
    paddingBottom: "var(--composer-floor-padding)",
  },
});

function ComposerNotices({ newSession }: { newSession: boolean }) {
  const t = useT();
  const { captureEditorFocusReturn } = useComposer();
  const draftReturn = useRef<(() => boolean) | null>(null);
  const retainStatusFocus = useCallback((status: HTMLDivElement | null) => {
    if (!status) return;
    const conversation = status.closest<HTMLElement>(
      '[role="region"]:not([data-slot="notice-tray"])',
    );
    return () => {
      handoffFocus(status, conversation);
    };
  }, []);
  return (
    <NoticeTray label={t("chat.notices")} maxHeight={TRAY_LIMIT}>
      <ConnectionRow />
      <ClosedSessionRow />
      <UnknownOutcomesRow />
      <SessionProblemRow />
      <div
        onMouseDown={retainDraftFocus}
        onBlurCapture={() => {
          draftReturn.current = null;
        }}
        onFocusCapture={({ relatedTarget }) => {
          draftReturn.current =
            relatedTarget instanceof HTMLElement ? captureEditorFocusReturn(relatedTarget) : null;
        }}
      >
        <MarkdownNotice active={!newSession} onFocusExit={() => draftReturn.current?.()} />
      </div>
      <UnfinishedHistoryRows />
      <UnansweredInputRows />
      <Slot name="composer.overlay.top" />
      <div ref={retainStatusFocus}>
        <Slot name="composer.status" />
      </div>
      <ComposerEnvironment shown={newSession} />
    </NoticeTray>
  );
}

export function composerFocusRegion(target: Element): "editing" | "overlay" | null {
  if (target.closest('[data-slot="composer-request"], [data-slot="notice-tray"]')) return "overlay";
  if (target.closest('[data-slot="composer-scrollport"]')) return "editing";
  return target.closest('[data-slot="composer-overlay"]') ? "overlay" : null;
}

export function FloatingComposer({
  overlayRef,
  jump,
  newSession,
  children,
}: {
  overlayRef: RefObject<HTMLDivElement | null>;
  jump: ReactNode;
  newSession: boolean;
  children: ReactNode;
}) {
  return (
    <div ref={overlayRef} data-slot="composer-overlay" {...stylex.props(rc.box, fc.overlay)}>
      <div {...stylex.props(rc.gutter, fc.floor)}>
        {jump}
        <div data-slot="composer-scrollport" {...stylex.props(fc.holder)}>
          <ComposerNotices newSession={newSession} />
          {children}
        </div>
      </div>
    </div>
  );
}
