import * as stylex from "@stylexjs/stylex";
import { type ReactNode, useId, useLayoutEffect, useRef, useState } from "react";
import { flushSync } from "react-dom";
import { useT } from "@/lib/i18n/index";
import { Icon } from "@/ui/index";
import { TextButton } from "@/ui/index";
import { space } from "@flame/ui/tokens.stylex";
const FOLDED_LINES = 7;
const FADE_LINES = 2;
const FADE_MASK = `linear-gradient(to bottom, #000 calc(100% - ${FADE_LINES}lh), transparent)`;

const styles = stylex.create({
  frame: { position: "relative" },
  folded: {
    maxHeight: {
      default: `${FOLDED_LINES}lh`,
      ':not([data-folded]):has([data-message-reference] > [role="region"]:is([data-open], [data-ending-style]))':
        "none",
    },
    overflow: "hidden",
  },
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

export function UserMessageFold({ children }: { children: ReactNode }) {
  const t = useT();
  const frameId = useId();
  const frame = useRef<FoldFrame>(null);
  const toggle = useRef<HTMLButtonElement>(null);
  const [overflows, setOverflows] = useState(false);
  const [expanded, setExpanded] = useState(false);
  const wasExpanded = useRef(expanded);

  useLayoutEffect(() => {
    const element = frame.current;
    if (!element || expanded) return;
    const measure = () => {
      const nextOverflows = element.scrollHeight > element.clientHeight + 1;
      const retiring = toggle.current;
      if (!nextOverflows && retiring && retiring === retiring.ownerDocument.activeElement) {
        // This local measurement can retire the focused toggle without a parent message render.
        retiring.parentElement?.closest<HTMLElement>("[tabindex]")?.focus({ preventScroll: true });
      }
      setOverflows(nextOverflows);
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
  }, [expanded]);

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
  }, [expanded, overflows]);

  const folded = !expanded;
  return (
    <>
      <div
        ref={frame}
        id={frameId}
        data-slot="user-message-fold"
        data-folded={folded && overflows ? "" : undefined}
        onFocusCapture={() => {
          if (folded && overflows) setExpanded(true);
        }}
        {...stylex.props(styles.frame, folded && styles.folded, folded && overflows && styles.fade)}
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
          {expanded ? t("message.user.fold") : t("message.user.unfold")}
        </TextButton>
      )}
    </>
  );
}
