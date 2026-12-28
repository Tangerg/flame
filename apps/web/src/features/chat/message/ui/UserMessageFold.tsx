import * as stylex from "@stylexjs/stylex";
import { type ReactNode, use, useId, useLayoutEffect, useRef, useState } from "react";
import { flushSync } from "react-dom";
import { useAppearanceProjection } from "@/lib/appearance";
import { useT } from "@/lib/i18n/index";
import { Icon, TextButton } from "@/ui/index";
import { motion } from "@flame/ui/tokens.stylex";
import { TranscriptReaders } from "./TranscriptReaders";

// Use the last line for the trigger. Finding overflow must not resize the
// transcript row while the list is measuring that same row.
const FOLDED_LINES = 8;
const FOLDED_HEIGHT = `${FOLDED_LINES}lh`;
const FADE_LINES = 3;
const FADE_MASK = `linear-gradient(to bottom, #000 calc(100% - ${FADE_LINES}lh), transparent calc(100% - 1lh))`;

const styles = stylex.create({
  frame: { position: "relative" },
  content: { display: "flow-root" },
  original: { height: 0, overflow: "hidden", contain: "inline-size", userSelect: "none" },
  folded: { maxHeight: FOLDED_HEIGHT, overflow: "hidden" },
  fade: {
    maskImage: FADE_MASK,
    WebkitMaskImage: FADE_MASK,
    clipPath: "inset(0 0 1lh)",
    marginBlockEnd: "-1lh",
  },
  toggle: {
    display: "flex",
    alignItems: "center",
    position: "relative",
    height: "1lh",
  },
  caret: {
    display: "inline-flex",
    transitionProperty: "rotate",
    transitionDuration: motion.fast,
    transitionTimingFunction: motion.easeState,
  },
  up: { rotate: "180deg" },
});

const revealFold = Symbol();
type FoldFrame = HTMLDivElement & { [revealFold]?: (range: Range) => void };

function containsRange(frame: HTMLElement, range: Range): boolean {
  let content = range.commonAncestorContainer;
  while (!frame.contains(content)) {
    const root = content.getRootNode();
    if (!(root instanceof ShadowRoot)) return false;
    content = root.host;
  }
  return true;
}

export function revealUserMessageFold(element: HTMLElement, range?: Range): boolean {
  const reveal = (element as FoldFrame)[revealFold];
  if (!reveal) return false;
  if (range) reveal(range);
  return true;
}

function resizeFold(
  element: HTMLElement,
  closing: boolean,
  duration: number,
  running: Animation | null,
): Animation | null {
  const start = element.getBoundingClientRect();
  const reader = element.closest<HTMLElement>(".transcript-edges");
  const viewport = reader?.getBoundingClientRect();
  const style = getComputedStyle(element);
  const timing = { duration, easing: style.getPropertyValue("--ease-state").trim() };
  let from = start.height;
  let margin = style.marginBlockEnd;
  running?.cancel();

  // Bring the first page back under the button. Rewinding every page of a
  // long log would carry the button off screen. Only animate the distance
  // left after the reader has reached its scroll limit.
  if (closing && reader && viewport && start.top < viewport.top) {
    const line = parseFloat(style.lineHeight);
    const limit = FOLDED_LINES * line;
    const travel = Math.min(reader.scrollTop, start.height - limit + line);
    reader.scrollBy({ top: -travel, behavior: "instant" });
    from = start.height - travel + line;
    margin = "-1lh";
    if (from <= limit + 1) return duration ? element.animate({ opacity: [0.65, 1] }, timing) : null;
  }
  if (!duration) return null;
  const visible = viewport ? viewport.bottom - start.top : element.scrollHeight;
  const end = Math.min(element.scrollHeight, Math.max(start.height, visible));
  return element.animate(
    {
      maxHeight: [`${from}px`, closing ? FOLDED_HEIGHT : `${end}px`],
      marginBlockEnd: [margin, closing ? "-1lh" : "0px"],
      overflow: ["clip", "clip"],
    },
    timing,
  );
}

export function UserMessageFold({
  rowKey,
  children,
  preview,
}: {
  rowKey: string;
  children: ReactNode;
  preview?: ReactNode;
}) {
  const t = useT();
  const appearance = useAppearanceProjection();
  const frameId = useId();
  const frame = useRef<FoldFrame>(null);
  const content = useRef<HTMLDivElement>(null);
  const toggle = useRef<HTMLButtonElement>(null);
  const transition = useRef<Animation | null>(null);
  const [long, setLong] = useState(false);
  const hasPreview = preview != null;
  const overflows = hasPreview || long;
  const prompts = use(TranscriptReaders)?.expandedPrompts;
  const [expanded, setExpanded] = useState(() => prompts?.has(rowKey) ?? false);
  const wasExpanded = useRef(expanded);
  useLayoutEffect(() => {
    if (expanded) prompts?.add(rowKey);
    else prompts?.delete(rowKey);
  }, [expanded, prompts, rowKey]);

  function toggleMessage() {
    const element = frame.current;
    if (!element) return;
    // The trigger follows the last line. Leave focus on the first page when opening.
    if (!expanded) element.closest<HTMLElement>("[tabindex]")?.focus({ preventScroll: true });
    const { motion, motionScale } = appearance.read();
    if (!hasPreview) {
      transition.current = resizeFold(
        element,
        expanded,
        motion.mediumMs * motionScale,
        transition.current,
      );
    }
    setExpanded(!expanded);
  }

  useLayoutEffect(() => {
    const element = frame.current;
    const body = content.current;
    if (!element || !body || hasPreview) return;
    // The Dock can reflow a message even while it's open. Measure its full
    // text independently of the frame's animated clipping height.
    const observer = new ResizeObserver(([entry]) => {
      const limit = FOLDED_LINES * parseFloat(getComputedStyle(element).lineHeight);
      const nextOverflows = entry!.contentRect.height > limit + 1;
      const retiring = toggle.current;
      if (!nextOverflows && retiring && retiring === retiring.ownerDocument.activeElement) {
        element.closest<HTMLElement>("[tabindex]")?.focus({ preventScroll: true });
      }
      flushSync(() => setLong(nextOverflows));
    });
    observer.observe(body);
    return () => observer.disconnect();
  }, [hasPreview]);

  useLayoutEffect(() => {
    const element = frame.current;
    const collapsed = wasExpanded.current && !expanded;
    wasExpanded.current = expanded;
    if (!element) return;
    if (!expanded) {
      // Writing scrollTop forces a layout, so only a collapse rewinds the frame.
      if (collapsed) element.scrollTop = 0;
      return;
    }
    const focused = element.ownerDocument.activeElement;
    if (focused && element.contains(focused)) focused.scrollIntoView({ block: "nearest" });
  }, [expanded]);

  useLayoutEffect(() => {
    const element = frame.current;
    if (!element) return;
    element[revealFold] = (range) => {
      if (!overflows || !containsRange(element, range)) return;
      transition.current?.cancel();
      if (expanded) return;
      if (hasPreview) {
        flushSync(() => setExpanded(true));
        return;
      }
      const clip = element.getBoundingClientRect();
      const clearBottom = clip.bottom - (FADE_LINES * clip.height) / FOLDED_LINES;
      const obscured = [...range.getClientRects()].some(
        (box) =>
          box.width > 0 &&
          box.height > 0 &&
          (box.left < clip.left - 0.5 ||
            box.right > clip.right + 0.5 ||
            box.top < clip.top - 0.5 ||
            box.bottom > clearBottom + 0.5),
      );
      // Find measures the transcript row immediately after this explicit reveal.
      if (obscured) flushSync(() => setExpanded(true));
    };
    return () => {
      delete element[revealFold];
    };
  }, [expanded, overflows, hasPreview]);

  const folded = !expanded;
  return (
    <>
      {folded && hasPreview && <div data-reading-preview="">{preview}</div>}
      <div
        ref={frame}
        aria-hidden={(folded && hasPreview) || undefined}
        id={frameId}
        data-slot="user-message-fold"
        data-folded={folded && overflows ? "" : undefined}
        onFocusCapture={() => {
          transition.current?.cancel();
          if (folded && overflows) setExpanded(true);
        }}
        {...stylex.props(
          styles.frame,
          folded && (hasPreview ? styles.original : styles.folded),
          folded && !hasPreview && overflows && styles.fade,
        )}
      >
        <div ref={content} {...stylex.props(styles.content)}>
          {children}
        </div>
      </div>
      {overflows && (
        <div {...stylex.props(styles.toggle)}>
          <TextButton
            ref={toggle}
            tone="muted"
            size="sm"
            aria-expanded={expanded}
            aria-controls={frameId}
            onClick={toggleMessage}
          >
            <span {...stylex.props(styles.caret, expanded && styles.up)}>
              <Icon name="chevron-down" size="xs" />
            </span>
            {hasPreview
              ? expanded
                ? t("message.user.summary")
                : t("message.user.original")
              : expanded
                ? t("message.user.fold")
                : t("message.user.unfold")}
          </TextButton>
        </div>
      )}
    </>
  );
}
