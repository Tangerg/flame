import * as stylex from "@stylexjs/stylex";
import { type ReactNode, useId, useLayoutEffect, useRef, useState } from "react";
import { flushSync } from "react-dom";
import { useT } from "@/lib/i18n/index";
import { Icon, TextButton } from "@/ui/index";
import { space } from "@flame/ui/tokens.stylex";
const FOLDED_LINES = 7;
const FADE_LINES = 2;
const FADE_MASK = `linear-gradient(to bottom, #000 calc(100% - ${FADE_LINES}lh), transparent)`;

const styles = stylex.create({
  frame: { position: "relative" },
  original: { height: 0, overflow: "hidden", contain: "inline-size", userSelect: "none" },
  folded: { maxHeight: `${FOLDED_LINES}lh`, overflow: "hidden" },
  fade: {
    maskImage: FADE_MASK,
    WebkitMaskImage: FADE_MASK,
  },
  toggle: { marginTop: space.s1 },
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

export function UserMessageFold({
  children,
  preview,
}: {
  children: ReactNode;
  preview?: ReactNode;
}) {
  const t = useT();
  const frameId = useId();
  const frame = useRef<FoldFrame>(null);
  const toggle = useRef<HTMLButtonElement>(null);
  const [long, setLong] = useState(false);
  const hasPreview = preview != null;
  const overflows = hasPreview || long;
  const [expanded, setExpanded] = useState(false);
  const wasExpanded = useRef(expanded);

  useLayoutEffect(() => {
    const element = frame.current;
    if (!element || expanded || hasPreview) return;
    const measure = () => {
      const nextOverflows = element.scrollHeight > element.clientHeight + 1;
      const retiring = toggle.current;
      if (!nextOverflows && retiring && retiring === retiring.ownerDocument.activeElement) {
        // This local measurement can retire the focused toggle without a parent message render.
        retiring.parentElement?.closest<HTMLElement>("[tabindex]")?.focus({ preventScroll: true });
      }
      setLong(nextOverflows);
    };
    // The observer reports after layout and before paint, including on mount, so the fold
    // settles in its first frame without forcing a layout while the transcript commits.
    const observer = new ResizeObserver(() => flushSync(measure));
    const observeChildren = () => {
      for (const child of element.children) observer.observe(child);
    };
    observer.observe(element);
    observeChildren();
    const content = new MutationObserver(observeChildren);
    content.observe(element, { childList: true });
    return () => {
      observer.disconnect();
      content.disconnect();
    };
  }, [expanded, hasPreview]);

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
      if (expanded || !overflows || !containsRange(element, range)) return;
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
          if (folded && overflows) setExpanded(true);
        }}
        {...stylex.props(
          styles.frame,
          folded && (hasPreview ? styles.original : styles.folded),
          folded && !hasPreview && overflows && styles.fade,
        )}
      >
        {children}
      </div>
      {(overflows || expanded) && (
        <TextButton
          ref={toggle}
          tone="muted"
          size="sm"
          aria-expanded={expanded}
          aria-controls={frameId}
          onClick={() => setExpanded((value) => !value)}
          className={stylex.props(styles.toggle).className}
        >
          <Icon name={expanded ? "chevron-up" : "chevron-down"} size="xs" />
          {hasPreview
            ? expanded
              ? t("message.user.summary")
              : t("message.user.original")
            : expanded
              ? t("message.user.fold")
              : t("message.user.unfold")}
        </TextButton>
      )}
    </>
  );
}
