import { ChevronDown } from "@flame/icons/react";
import * as stylex from "@stylexjs/stylex";
import {
  type ReactNode,
  type Ref,
  useCallback,
  useId,
  useLayoutEffect,
  useRef,
  useState,
} from "react";
import { flushSync } from "react-dom";
import { ButtonPrimitive } from "./button-primitive";
import { Icon } from "./font-scale";
import { SentMessageRow } from "./message-actions";
import { selectionDurationMs } from "./selection-motion";
import {
  color,
  corner,
  leading,
  motion,
  radius,
  space,
  type,
} from "./tokens.stylex";

const FOLDED_LINES = 8;
const FOLDED_HEIGHT = `${FOLDED_LINES}lh`;
const FADE_LINES = 3;
const FADE_MASK = `linear-gradient(to bottom, #000 calc(100% - ${FADE_LINES}lh), transparent calc(100% - 1lh))`;

const styles = stylex.create({
  sent: {
    display: "flex",
    flexDirection: "column",
    alignItems: "flex-end",
    containerType: "inline-size",
    lineHeight: leading.body,
  },
  bubble: {
    position: "relative",
    zIndex: 1,
    minWidth: 0,
    maxInlineSize: "min(100cqi, max(75cqi, 24rem))",
    paddingInline: space.s4,
    paddingBlock: space.s2_5,
    color: color.foreground,
    backgroundColor: "var(--app-user-message-surface)",
  },
  editing: { width: "100%", maxInlineSize: "none" },
  words: { whiteSpace: "pre-wrap", overflowWrap: "anywhere" },
  frame: { position: "relative" },
  content: { display: "flow-root" },
  original: {
    height: 0,
    overflow: "hidden",
    contain: "inline-size",
    userSelect: "none",
  },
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
  action: {
    display: "inline-flex",
    alignItems: "center",
    gap: space.s1_5,
    color: { default: color.muted, ":hover": color.foreground },
    borderRadius: radius.sm,
    transitionProperty: "color",
    transitionDuration: motion.color,
    transitionTimingFunction: motion.easeState,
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

export function revealMessageFold(
  element: HTMLElement,
  range?: Range,
): boolean {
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
  const reader = element.closest<HTMLElement>(
    '[data-slot="reading-list"] > [tabindex]',
  );
  const viewport = reader?.getBoundingClientRect();
  const style = getComputedStyle(element);
  const timing = {
    duration,
    easing: style.getPropertyValue("--ease-state").trim(),
  };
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
    if (from <= limit + 1)
      return duration ? element.animate({ opacity: [0.65, 1] }, timing) : null;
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

type FoldLabels = { unfold: string; fold: string };

function MessageBody({
  children,
  labels,
  preview,
  defaultExpanded = false,
  onExpandedChange,
}: {
  children: ReactNode;
  labels: FoldLabels;
  preview?: ReactNode;
  defaultExpanded?: boolean;
  onExpandedChange?(expanded: boolean): void;
}) {
  const frameId = useId();
  const frame = useRef<FoldFrame>(null);
  const content = useRef<HTMLDivElement>(null);
  const toggle = useRef<HTMLButtonElement>(null);
  const transition = useRef<Animation | null>(null);
  const [long, setLong] = useState(false);
  const hasPreview = preview != null;
  const overflows = hasPreview || long;
  const [expanded, updateExpanded] = useState(defaultExpanded);
  const wasExpanded = useRef(expanded);
  const setExpanded = useCallback(
    (next: boolean) => {
      updateExpanded(next);
      onExpandedChange?.(next);
    },
    [onExpandedChange],
  );

  function toggleMessage() {
    const element = frame.current;
    if (!element) return;
    if (!expanded)
      element
        .closest<HTMLElement>("[tabindex]")
        ?.focus({ preventScroll: true });
    if (!hasPreview) {
      transition.current = resizeFold(
        element,
        expanded,
        window.matchMedia("(prefers-reduced-motion: reduce)").matches
          ? 0
          : selectionDurationMs("med"),
        transition.current,
      );
    }
    setExpanded(!expanded);
  }

  useLayoutEffect(() => {
    const element = frame.current;
    const body = content.current;
    if (!element || !body || hasPreview) return;

    const observer = new ResizeObserver(([entry]) => {
      const limit =
        FOLDED_LINES * parseFloat(getComputedStyle(element).lineHeight);
      const nextOverflows = entry!.contentRect.height > limit + 1;
      const retiring = toggle.current;
      if (
        !nextOverflows &&
        retiring &&
        retiring === retiring.ownerDocument.activeElement
      ) {
        element
          .closest<HTMLElement>("[tabindex]")
          ?.focus({ preventScroll: true });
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
      if (collapsed) element.scrollTop = 0;
      return;
    }
    const focused = element.ownerDocument.activeElement;
    if (focused && element.contains(focused))
      focused.scrollIntoView({ block: "nearest" });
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
      const clearBottom =
        clip.bottom - (FADE_LINES * clip.height) / FOLDED_LINES;
      const obscured = [...range.getClientRects()].some(
        (box) =>
          box.width > 0 &&
          box.height > 0 &&
          (box.left < clip.left - 0.5 ||
            box.right > clip.right + 0.5 ||
            box.top < clip.top - 0.5 ||
            box.bottom > clearBottom + 0.5),
      );
      if (obscured) flushSync(() => setExpanded(true));
    };
    return () => {
      delete element[revealFold];
    };
  }, [expanded, overflows, hasPreview, setExpanded]);

  const folded = !expanded;
  return (
    <>
      {folded && hasPreview && <div data-reading-preview="">{preview}</div>}
      <div
        ref={frame}
        aria-hidden={(folded && hasPreview) || undefined}
        id={frameId}
        data-slot="message-fold"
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
          <ButtonPrimitive
            ref={toggle}
            {...stylex.props(styles.action, type.uiMd)}
            aria-expanded={expanded}
            aria-controls={frameId}
            onClick={toggleMessage}
          >
            <span {...stylex.props(styles.caret, expanded && styles.up)}>
              <Icon glyph={ChevronDown} size="xs" />
            </span>
            {expanded ? labels.fold : labels.unfold}
          </ButtonPrimitive>
        </div>
      )}
    </>
  );
}

function MessageBubble({
  editor,
  children,
  ref,
}: {
  editor?: ReactNode;
  children: ReactNode;
  ref?: Ref<HTMLDivElement>;
}) {
  if (!editor && !children) return null;
  return (
    <div
      ref={ref}
      data-slot="sent-message"
      tabIndex={editor ? undefined : -1}
      data-reading-focus={editor ? "group" : "passage"}
      {...stylex.props(
        styles.bubble,
        corner.bubble,
        !!editor && styles.editing,
      )}
    >
      {editor || children}
    </div>
  );
}

function SentMessageRoot({
  labels,
  preview,
  actions,
  children,
}: {
  labels: FoldLabels;
  preview?: ReactNode;
  actions?: ReactNode;
  children: string;
}) {
  return (
    <div {...stylex.props(styles.sent, type.uiMd)}>
      <SentMessageRow actions={actions}>
        <MessageBubble>
          <MessageBody labels={labels} preview={preview}>
            <div data-copyable="" dir="auto" {...stylex.props(styles.words)}>
              {children}
            </div>
          </MessageBody>
        </MessageBubble>
      </SentMessageRow>
    </div>
  );
}

export const SentMessage = Object.assign(SentMessageRoot, {
  Row: SentMessageRow,
  Bubble: MessageBubble,
  Body: MessageBody,
});
