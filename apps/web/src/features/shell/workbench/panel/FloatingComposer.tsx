import * as stylex from "@stylexjs/stylex";
import { type ReactNode, type Ref, type RefObject } from "react";
import { Slot } from "@/extensions/host/Slot";
import { JumpToBottomButton } from "@/features/shell/workbench/panel/JumpToBottomButton";
import { RuntimeConnectionNotice } from "@/features/shell/workbench/panel/RuntimeConnectionNotice";
import { space } from "@flame/ui/tokens.stylex";
import { readingColumn as rc } from "@/features/chat/public/message/rendering";
const fc = stylex.create({
  tray: {
    display: "flex",
    width: "100%",
    flexShrink: 0,
    flexDirection: "column",
    alignItems: "center",
    paddingTop: { default: null, ":has([data-slot=composer-top-tray-surface])": "1px" },
  },
  overlay: {
    // Keep the reading frame steady as the Jump control appears and disappears.
    "--transcript-jump-clearance":
      "calc(max(var(--control-height-md), var(--control-target-min)) + var(--transcript-jump-gap) + var(--layout-control-gap))",
    "--composer-available-height":
      "calc(var(--composer-frame-height, 100cqh) - var(--transcript-jump-clearance) - max(var(--control-height-md), var(--control-target-min)) - 1rem - var(--notification-composer-clearance, 0px))",
    "--composer-floor-padding": {
      default: space.s3,
      "@container conversation (min-width: 640px)": space.s4,
    },
    "--composer-resting-height":
      "calc(var(--composer-editor-min-height) + var(--composer-editor-top) + var(--composer-editor-bottom) + var(--composer-footer-height, 0px) + var(--composer-floor-padding))",
    // Reading can shorten the draft's scrolling area while keeping the wrapped toolbar in view.
    "--composer-height-limit": {
      default:
        "min(var(--composer-available-height), max(var(--composer-resting-height), var(--composer-frame-height, 100cqh) * var(--composer-height-share, 1)))",
      ":has([data-slot=composer-question][data-open])": "var(--composer-available-height)",
    },
    marginBlockStart: "var(--transcript-jump-clearance)",
    pointerEvents: "none",
    position: "relative",
    flexShrink: 0,
    zIndex: 2,
    display: "flex",
    maxHeight: "var(--composer-height-limit)",
    flexDirection: "column",
  },
  bounded: {
    display: "flex",
    minHeight: 0,
    maxHeight: "var(--notification-empty-composer-limit, none)",
    flexShrink: 0,
    flexDirection: "column",
  },
  // A capped child bounds this item's flex basis, so notices and the scrollport shrink in proportion.
  notices: {
    pointerEvents: "auto",
    display: "flex",
    minHeight: 0,
    flexDirection: "column",
  },
  holder: {
    pointerEvents: "auto",
    position: "relative",
    display: "flex",
    minHeight: 0,
    flexDirection: "column",
  },
  scroll: {
    // An open answer card and the draft share the available height. The card's
    // body can then scroll without taking its footer outside the visible frame.
    display: { default: "block", ":has([data-slot=composer-question][data-open])": "flex" },
    overflowY: "auto",
    overscrollBehavior: "contain",
    // Keep the composer perimeter inside the scrollport without shifting its reading edges.
    padding: "2px",
    margin: "-2px",
    scrollPaddingBlock: "2px",
  },
  floor: {
    position: "relative",
    display: "flex",
    minHeight: 0,
    flexDirection: "column",
  },
  floatingFloor: {
    "--composer-surface-limit":
      "max(0px, calc(var(--composer-height-limit) - var(--composer-floor-padding)))",
    paddingBottom: "var(--composer-floor-padding)",
  },
});

function ComposerOverlayTop() {
  return <Slot name="composer.overlay.top" wrapper className={stylex.props(fc.tray).className} />;
}

function ComposerStack({ children }: { children: ReactNode }) {
  return (
    <>
      <RuntimeConnectionNotice />
      <ComposerOverlayTop />
      {children}
    </>
  );
}

export function composerFocusRegion(target: Element): "editing" | "overlay" | null {
  // Focusing the closed question's opener must not resize the frame beneath the pointer.
  if (target.closest('[data-slot="composer-question"]:not([data-open])')) return "overlay";
  if (target.closest('[data-slot="composer-scrollport"]')) return "editing";
  return target.closest('[data-slot="composer-overlay"]') ? "overlay" : null;
}

export function FloatingComposer({
  overlayRef,
  jumpRef,
  floating,
  notices,
  children,
}: {
  overlayRef: RefObject<HTMLDivElement | null>;
  jumpRef?: Ref<HTMLDivElement>;
  floating: boolean;
  notices: ReactNode;
  children: ReactNode;
}) {
  return (
    <div
      ref={overlayRef}
      data-slot="composer-overlay"
      data-floating={floating ? "" : undefined}
      {...stylex.props(rc.box, floating ? fc.overlay : fc.bounded)}
    >
      <div {...stylex.props(rc.gutter, fc.floor, floating && fc.floatingFloor)}>
        {floating && <JumpToBottomButton dockRef={jumpRef} />}
        <div {...stylex.props(fc.notices)}>{notices}</div>
        <div data-slot="composer-scrollport" {...stylex.props(fc.holder, floating && fc.scroll)}>
          <ComposerStack>{children}</ComposerStack>
        </div>
      </div>
    </div>
  );
}
