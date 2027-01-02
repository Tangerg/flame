import * as stylex from "@stylexjs/stylex";
import { NoticeTray, useToastsPresent } from "@flame/ui";
import { useRef, type FocusEvent, type ReactNode, type RefObject } from "react";
import { retainDraftFocus } from "@/ui/agent/index";
import { conversationEnd, lowWindow } from "@/ui/agent/shell.stylex";
import { useT } from "@/lib/i18n/index";
import { Slot } from "@/extensions/host/Slot";
import { ClosedSessionRow } from "@/features/shell/workbench/panel/ClosedSessionRow";
import { ComposerEnvironment } from "@/features/shell/workbench/panel/ComposerEnvironment";
import { composerRoom } from "@/features/shell/workbench/panel/composerRoom.stylex";
import { ConnectionRow } from "@/features/shell/workbench/panel/ConnectionRow";
import { SessionProblemRow } from "@/features/shell/workbench/panel/SessionProblemRow";
import { UnknownOutcomesRow } from "@/features/shell/workbench/panel/UnknownOutcomesRow";
import { useComposer } from "@/features/composer/public/composer";
import { draftRoom } from "@/features/composer/public/draftRoom.stylex";
import { UnansweredInputRows, UnfinishedHistoryRows } from "@/features/composer/public/ui";
import { draft, fontSize, layout, leading, space, toast } from "@flame/ui/tokens.stylex";
import { MarkdownNotice, readingColumn as rc } from "@/features/chat/public/message/rendering";

const LINE = `${fontSize.prose} * ${leading.body}`;
const FRAME = "var(--composer-frame-height, 100dvh)";
const AVAILABLE = "var(--composer-available-height)";
const RESTING = "var(--composer-resting-height)";
const TRAY_LIMIT = `min(${FRAME} * 0.4, max(${layout.targetMin}, ${AVAILABLE} - ${RESTING}))`;

/** Marks what asks for an answer above the draft. */
export const composerRequestMark = { "data-slot": "composer-request" };

const fc = stylex.create({
  overlay: {
    "--composer-message-room": "0px",
    "--composer-available-height": `calc(${FRAME} - ${conversationEnd.room} - ${layout.controlHeight} - 1rem - var(--composer-message-room))`,
    [draftRoom.text]: {
      default: `calc(${LINE} * 1.5)`,
      [lowWindow.media]: `calc(${LINE})`,
    },
    "--composer-resting-height": `calc(${draftRoom.text} + ${draft.above} + ${draft.below} + var(--composer-footer-height, 0px) + ${space.s4})`,
    [composerRoom.draftLeast]: `max(0px, min(${RESTING}, ${AVAILABLE}) - ${space.s4})`,
    // Reading can shorten the draft's scrolling area while keeping the wrapped toolbar in view.
    [composerRoom.draftMost]: `max(0px, min(${AVAILABLE}, max(${RESTING}, ${FRAME} * var(--composer-height-share, 1))) - ${space.s4})`,
    [composerRoom.request]: `min(${AVAILABLE} - ${space.s4}, max(15rem, ${FRAME} * 0.56))`,
    pointerEvents: "none",
    position: "relative",
    flexShrink: 0,
    zIndex: 2,
    display: "flex",
    maxHeight: AVAILABLE,
    flexDirection: "column",
  },
  // Messages over the window can still be read above a long draft.
  belowMessages: { "--composer-message-room": toast.room },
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
  notices: { display: "contents" },
  floor: {
    position: "relative",
    display: "flex",
    minHeight: 0,
    flexDirection: "column",
    paddingBottom: space.s4,
  },
});

function ComposerNotices({ newSession }: { newSession: boolean }) {
  const t = useT();
  const { captureEditorFocusReturn } = useComposer();
  const draftReturn = useRef<(() => boolean) | null>(null);
  return (
    <div data-slot="composer-notices" {...stylex.props(fc.notices)}>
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
        <Slot name="composer.status" />
        <ComposerEnvironment shown={newSession} />
      </NoticeTray>
    </div>
  );
}

const OVERLAY = "[data-slot=composer-overlay]";

function composerPart(target: Element): "editing" | "overlay" | null {
  if (target.closest("[data-slot=composer-request], [data-slot=composer-notices]")) {
    return "overlay";
  }
  if (target.closest("[data-slot=composer-scrollport]")) return "editing";
  return target.closest(OVERLAY) ? "overlay" : null;
}

/** For the work area: a long draft gives way while the focus is on something beside it. */
export function yieldDraftToReading({ currentTarget, target }: FocusEvent<HTMLElement>) {
  // Portaled menus keep their opener's reading context through native focus handoffs.
  if (!currentTarget.contains(target)) return;
  const part = composerPart(target);
  // Jump and the notices act on the current frame without changing its editing or reading budget.
  if (part === "overlay") return;
  currentTarget
    .querySelector<HTMLElement>(OVERLAY)
    ?.style.setProperty("--composer-height-share", part === "editing" ? "1" : "calc(1 / 3)");
}

/** Tells the composer how high its pane and its own row of buttons were measured. */
export function fitComposer(overlay: HTMLElement, pane: number, footer: number | undefined): void {
  // Set on the pane, an inherited property would restyle every transcript row whenever it changes.
  overlay.style.setProperty("--composer-frame-height", `${pane}px`);
  if (footer !== undefined) overlay.style.setProperty("--composer-footer-height", `${footer}px`);
}

export function FloatingComposer({
  overlayRef,
  scrollbarRoom,
  jump,
  newSession,
  children,
}: {
  overlayRef: RefObject<HTMLDivElement | null>;
  /** What the rows above leave to their scrollbars. It stands in line with them. */
  scrollbarRoom: number;
  jump: ReactNode;
  newSession: boolean;
  children: ReactNode;
}) {
  const messages = useToastsPresent();
  return (
    <div
      ref={overlayRef}
      data-slot="composer-overlay"
      {...stylex.props(rc.box, fc.overlay, messages && fc.belowMessages)}
      style={{ width: `calc(100% - ${scrollbarRoom}px)` }}
    >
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
