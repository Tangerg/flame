import * as stylex from "@stylexjs/stylex";
import { handoffFocus, ScrollRegion, useContentVisible } from "@flame/ui";
import { motion } from "motion/react";
import { useCallback, useLayoutEffect, useRef, useState, type ReactNode, type RefObject } from "react";
import { useT } from "@/lib/i18n/index";
import { useMotion } from "@/lib/motion";
import { Slot } from "@/extensions/host/Slot";
import { RuntimeConnectionNotice } from "@/features/shell/workbench/panel/RuntimeConnectionNotice";
import { AgentComposerTray } from "@/ui/agent/index";
import { space } from "@flame/ui/tokens.stylex";
import { readingColumn as rc } from "@/features/chat/public/message/rendering";
const fc = stylex.create({
  overlay: {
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
    display: { default: "flex", ":has([data-slot=composer-question])": "block" },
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
      <AgentComposerTray>
        <Slot name="composer.overlay.top" />
        {!waitingForInput && (
          <div ref={retainStatusFocus}>
            <Slot name="composer.status" />
          </div>
        )}
      </AgentComposerTray>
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
  jump,
  floating,
  waitingForInput,
  notices,
  children,
}: {
  overlayRef: RefObject<HTMLDivElement | null>;
  jump: ReactNode;
  floating: boolean;
  waitingForInput: boolean;
  notices: ReactNode;
  children: ReactNode;
}) {
  const { placementTransition } = useMotion();
  return (
    <div
      ref={overlayRef}
      data-slot="composer-overlay"
      data-floating={floating ? "" : undefined}
      {...stylex.props(rc.box, floating ? fc.overlay : fc.bounded)}
    >
      {/* The overlay settles at once so notification insets stay exact; only the floor glides. */}
      <motion.div
        layout="position"
        layoutDependency={floating}
        transition={placementTransition}
        {...stylex.props(rc.gutter, fc.floor, floating && fc.floatingFloor)}
      >
        {floating && jump}
        <div data-slot="composer-scrollport" {...stylex.props(fc.holder, floating && fc.scroll)}>
          <ComposerNotices floating={floating} waitingForInput={waitingForInput}>
            {notices}
          </ComposerNotices>
          {children}
        </div>
      </motion.div>
    </div>
  );
}
