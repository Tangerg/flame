import * as stylex from "@stylexjs/stylex";
import { handoffFocus, ScrollRegion, useContentVisible } from "@flame/ui";
import { useCallback, useLayoutEffect, useRef, useState, type ReactNode, type RefObject } from "react";
import { useT } from "@/lib/i18n/index";
import { Slot } from "@/extensions/host/Slot";
import { JumpToBottomButton } from "@/features/shell/workbench/panel/JumpToBottomButton";
import { RuntimeConnectionNotice } from "@/features/shell/workbench/panel/RuntimeConnectionNotice";
import { layout, space } from "@flame/ui/tokens.stylex";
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
  clippedTray: { overflow: "clip" },
  overlay: {
    "--composer-transcript-gap": `calc(var(--transcript-jump-gap) + ${layout.controlGap})`,
    "--composer-available-height":
      "calc(var(--composer-frame-height, 100cqh) - var(--composer-transcript-gap) - max(var(--control-height-md), var(--control-target-min)) - 1rem - var(--notification-composer-clearance, 0px))",
    "--composer-floor-padding": {
      default: space.s3,
      "@container conversation (min-width: 640px)": space.s4,
    },
    "--composer-editor-min-height": {
      default: null,
      "@container (max-height: 24rem)": "var(--composer-editor-line-height)",
    },
    "--composer-resting-height":
      "calc(var(--composer-editor-min-height) + var(--composer-editor-top) + var(--composer-editor-bottom) + var(--composer-footer-height, 0px) + var(--composer-floor-padding))",
    // Reading can shorten the draft's scrolling area while keeping the wrapped toolbar in view.
    "--composer-draft-height-limit":
      "min(var(--composer-available-height), max(var(--composer-resting-height), var(--composer-frame-height, 100cqh) * var(--composer-height-share, 1)))",
    marginBlockStart: "var(--composer-transcript-gap)",
    pointerEvents: "none",
    position: "relative",
    flexShrink: 0,
    zIndex: 2,
    display: "flex",
    maxHeight: "var(--composer-available-height)",
    flexDirection: "column",
  },
  bounded: {
    display: "flex",
    minHeight: 0,
    maxHeight: "var(--notification-empty-composer-limit, none)",
    flexShrink: 0,
    flexDirection: "column",
  },
  notices: {
    flexShrink: 0,
    maxHeight: "calc(var(--composer-frame-height, 100cqh) * 0.4)",
    paddingBlock: 0,
    scrollPaddingBlock: space.s0_5,
  },
  floatingNotices: {
    maxHeight:
      "min(calc(var(--composer-frame-height, 100cqh) * 0.4), max(var(--control-target-min), var(--composer-available-height) - var(--composer-resting-height)))",
    overscrollBehavior: "contain",
  },
  holder: {
    pointerEvents: "auto",
    position: "relative",
    display: "flex",
    minHeight: 0,
    flexDirection: "column",
  },
  scroll: {
    // Keep the open form ahead of the draft even when only one fits in the viewport.
    display: { default: "flex", ":has([data-slot=composer-question][data-open])": "block" },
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
    "--composer-surface-min":
      "max(0px, calc(min(var(--composer-resting-height), var(--composer-available-height)) - var(--composer-floor-padding)))",
    "--composer-surface-limit":
      "max(0px, calc(var(--composer-draft-height-limit) - var(--composer-floor-padding)))",
    paddingBottom: "var(--composer-floor-padding)",
  },
});

function ComposerNotices({
  floating,
  waitingForInput,
  children,
}: {
  floating: boolean;
  waitingForInput: boolean;
  children: ReactNode;
}) {
  const t = useT();
  const visible = useContentVisible();
  const regionRef = useRef<HTMLDivElement>(null);
  const [hasNotices, setHasNotices] = useState(false);
  const retainStatusFocus = useCallback((status: HTMLDivElement | null) => {
    if (!status) return;
    const conversation = status.closest<HTMLElement>(
      '[role="region"]:not([data-slot="composer-notices"])',
    );
    return () => {
      handoffFocus(status, conversation);
    };
  }, []);
  useLayoutEffect(() => {
    const region = regionRef.current;
    if (!region || !visible) return;
    const measure = () => {
      // Slot wrappers can outlive their last visible notice.
      const present = region.clientHeight > 0;
      if (!present)
        handoffFocus(region, region.parentElement?.closest<HTMLElement>('[role="region"]'));
      setHasNotices(present);
    };
    const observer = new ResizeObserver(measure);
    observer.observe(region);
    measure();
    return () => observer.disconnect();
  }, [visible]);

  const tray = stylex.props(fc.tray, floating && fc.clippedTray);
  return (
    <ScrollRegion
      ref={regionRef}
      label={t("chat.notices")}
      aria-hidden={!hasNotices || undefined}
      tabIndex={hasNotices ? 0 : -1}
      data-slot="composer-notices"
      data-focus-inset=""
      styles={[fc.notices, floating && fc.floatingNotices]}
    >
      {children}
      <RuntimeConnectionNotice />
      <Slot
        name="composer.overlay.top"
        wrapper
        className={tray.className}
      />
      {!waitingForInput && (
        <div ref={retainStatusFocus} {...tray}>
          <Slot name="composer.status" />
        </div>
      )}
    </ScrollRegion>
  );
}

export function composerFocusRegion(target: Element): "editing" | "overlay" | null {
  if (target.closest('[data-slot="composer-question"], [data-slot="composer-notices"]'))
    return "overlay";
  if (target.closest('[data-slot="composer-scrollport"]')) return "editing";
  return target.closest('[data-slot="composer-overlay"]') ? "overlay" : null;
}

export function FloatingComposer({
  overlayRef,
  jumpRef,
  floating,
  waitingForInput,
  notices,
  children,
}: {
  overlayRef: RefObject<HTMLDivElement | null>;
  jumpRef: RefObject<HTMLDivElement | null>;
  floating: boolean;
  waitingForInput: boolean;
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
        <div data-slot="composer-scrollport" {...stylex.props(fc.holder, floating && fc.scroll)}>
          <ComposerNotices floating={floating} waitingForInput={waitingForInput}>
            {notices}
          </ComposerNotices>
          {children}
        </div>
      </div>
    </div>
  );
}
