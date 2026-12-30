import * as stylex from "@stylexjs/stylex";
import {
  useId,
  useLayoutEffect,
  useRef,
  useState,
  type CSSProperties,
  type KeyboardEvent,
  type PointerEvent,
} from "react";
import { ButtonPrimitive } from "../basic/button-primitive";
import { isImeKey } from "../keyboard";
import { ScrollShadow } from "../basic/scroll-shadow";
import { Tooltip } from "../basic/tooltip";
import {
  color,
  fontSize,
  leading,
  motion,
  radius,
  space,
  weight,
} from "../tokens.stylex";

const styles = stylex.create({
  rail: {
    pointerEvents: "auto",
    flexShrink: 0,
    width: space.s9,
    maxHeight: "min(100%, 70dvh, 40rem)",
    overscrollBehavior: "contain",
    scrollPaddingBlock: "var(--scroll-shadow-size)",
  },
  target: {
    display: "flex",
    alignItems: "center",
    width: "100%",
    height:
      "max(var(--control-target-min), clamp(0.625rem, 15rem / var(--jump-count), 1.5rem))",
    paddingInlineStart: space.s1,
    cursor: "pointer",
    borderRadius: space.s1,
  },
  mark: {
    height: space.s0_5,
    width: space.s7,
    borderRadius: space.s1,
    borderBlockStartWidth: space.s0_5,
    borderBlockStartStyle: "solid",
    borderBlockStartColor: "currentColor",
    color: color.muted,
    opacity: 0.45,
    transformOrigin: { default: "left", ":dir(rtl)": "right" },
    transform: "scaleX(0.35)",
    pointerEvents: "none",
    transitionProperty: {
      default: "transform, opacity, color",
      ':is([data-motion="off"] *, [data-reduce-motion="true"] *)': "none",
      "@media (prefers-reduced-motion: reduce)": "none",
    },
    transitionDuration: `${motion.fast}, ${motion.instant}, ${motion.instant}`,
    transitionTimingFunction: motion.easeOut,
  },
  current: {
    transform: "scaleX(0.5)",
    color: color.foreground,
    opacity: 0.8,
  },
  highlighted: { color: color.foreground, opacity: 1, transform: "scaleX(1)" },
  adjacent: { transform: "scaleX(0.8)" },
  near: { transform: "scaleX(0.6)" },
  outer: { transform: "scaleX(0.45)" },
  preview: {
    display: "grid",
    gridTemplateColumns: "minmax(0, 1fr) auto",
    columnGap: space.s3,
    rowGap: space.s1_5,
    width: "min(19rem, 100dvw - 5rem)",
    borderRadius: radius.lg,
    padding: space.s3,
    fontSize: fontSize.uiSm,
    textAlign: "start",
    lineHeight: leading.body,
  },
  title: {
    display: "-webkit-box",
    WebkitBoxOrient: "vertical",
    WebkitLineClamp: 2,
    overflow: "hidden",
    fontWeight: weight.semibold,
    fontSize: fontSize.uiMd,
    color: color.foreground,
  },
  position: {
    color: color.muted,
    fontVariantNumeric: "tabular-nums",
  },
  description: {
    gridColumn: "1 / -1",
    display: "-webkit-box",
    WebkitBoxOrient: "vertical",
    WebkitLineClamp: 3,
    overflow: "hidden",
    color: color.muted,
  },
});

const aroundPreview = [
  styles.highlighted,
  styles.adjacent,
  styles.near,
  styles.outer,
];

export interface JumpMark {
  id: string;
  title?: string;
  description?: string;
}

export interface JumpRailProps {
  label: string;
  itemLabel(position: number): string;
  items: readonly JumpMark[];
  current: string | null;
  onJump(id: string, gesture: "activate" | "drag"): void;
}

function markerForKey(event: KeyboardEvent<HTMLDivElement>) {
  if (
    event.defaultPrevented ||
    event.altKey ||
    event.ctrlKey ||
    event.metaKey ||
    event.shiftKey ||
    isImeKey(event.nativeEvent)
  ) {
    return;
  }
  const button = event.target;
  if (!(button instanceof HTMLButtonElement)) return;
  const strip = event.currentTarget;
  const markers = Array.from(strip.querySelectorAll("button"));
  const index = markers.indexOf(button);
  let next: number;
  switch (event.key) {
    case "ArrowUp":
      next = index - 1;
      break;
    case "ArrowDown":
      next = index + 1;
      break;
    case "Home":
      next = 0;
      break;
    case "End":
      next = markers.length - 1;
      break;
    case "PageUp":
    case "PageDown": {
      const page = Math.max(
        1,
        Math.floor(strip.clientHeight / button.offsetHeight) - 1,
      );
      next = index + (event.key === "PageUp" ? -page : page);
      break;
    }
    default:
      return;
  }
  return markers[Math.max(0, Math.min(next, markers.length - 1))];
}

function reveal(strip: HTMLElement, target: HTMLButtonElement) {
  const inset = Math.min(
    parseFloat(getComputedStyle(strip).scrollPaddingBlockStart),
    Math.max(0, (strip.clientHeight - target.offsetHeight) / 2),
  );
  const top = target.offsetTop - inset;
  const bottom =
    target.offsetTop + target.offsetHeight + inset - strip.clientHeight;
  if (top < strip.scrollTop) {
    strip.scrollTop = top;
  } else if (bottom > strip.scrollTop) {
    strip.scrollTop = bottom;
  }
}

function followReadingPosition(strip: HTMLElement) {
  if (strip.matches(":hover") || strip.querySelector(":focus-visible")) return;
  const current = strip.querySelector<HTMLButtonElement>(
    '[aria-current="location"]',
  );
  if (current) reveal(strip, current);
}

function markerAt(strip: HTMLElement, clientY: number) {
  const { left, top, width, bottom } = strip.getBoundingClientRect();
  const target = strip.ownerDocument.elementFromPoint(
    left + width / 2,
    Math.max(top, Math.min(clientY, bottom - 1)),
  );
  if (target instanceof HTMLButtonElement && strip.contains(target)) {
    return target;
  }
}

export function JumpRail({
  label,
  itemLabel,
  items,
  current,
  onJump,
}: JumpRailProps) {
  const rail = useRef<HTMLDivElement>(null);
  const keyboard = useRef(false);
  const pointer = useRef<number | null>(null);
  const scrubbed = useRef<HTMLButtonElement | null>(null);
  const markerPrefix = useId();
  const [preview, setPreview] = useState<{ id: string; open: boolean } | null>(
    null,
  );
  const [focus, setFocus] = useState<string | null>(null);
  const previewIndex = items.findIndex(({ id }) => id === preview?.id);
  const highlighted = preview?.open ? previewIndex : -1;
  const item = items[previewIndex];
  const tabStop =
    items.find((entry) => entry.id === focus) ??
    items.find((entry) => entry.id === current) ??
    items[0];

  function showPreview(id: string | null) {
    setPreview((old) =>
      id === null ? old && { ...old, open: false } : { id, open: true },
    );
  }

  function startDrag(event: PointerEvent<HTMLButtonElement>, id: string) {
    if (!event.isPrimary || event.button !== 0) return;
    scrubbed.current = null;
    if (event.pointerType === "touch") return;
    keyboard.current = false;
    pointer.current = event.pointerId;
    event.currentTarget.setPointerCapture(event.pointerId);
    showPreview(id);
  }

  function scrub(event: PointerEvent<HTMLButtonElement>) {
    if (!rail.current || event.pointerId !== pointer.current) return;
    const next = markerAt(rail.current, event.clientY);
    if (
      next?.dataset.jumpId === undefined ||
      next === (scrubbed.current ?? event.currentTarget)
    ) {
      return;
    }
    scrubbed.current = next;
    showPreview(next.dataset.jumpId);
    onJump(next.dataset.jumpId, "drag");
  }

  function endDrag(event: PointerEvent<HTMLButtonElement>) {
    if (event.pointerId !== pointer.current) return;
    // WebKit can deliver the final position only on release.
    if (event.type === "pointerup") scrub(event);
    pointer.current = null;
    const { currentTarget, clientX, clientY } = event;
    if (event.type !== "pointerup" || !scrubbed.current) {
      showPreview(null);
      return;
    }
    if (currentTarget.matches(":focus")) {
      scrubbed.current.focus({ preventScroll: true });
    }
    const under = currentTarget.ownerDocument.elementFromPoint(
      clientX,
      clientY,
    );
    if (!rail.current?.contains(under)) showPreview(null);
  }

  useLayoutEffect(() => {
    const strip = rail.current;
    if (!strip) return;
    const observer = new ResizeObserver(() => followReadingPosition(strip));
    const frame = requestAnimationFrame(() => observer.observe(strip));
    return () => {
      cancelAnimationFrame(frame);
      observer.disconnect();
    };
  }, [current, items.length]);

  if (items.length < 2) return null;

  return (
    <ScrollShadow
      ref={rail}
      data-slot="jump-rail"
      hideScrollBar
      role="toolbar"
      aria-label={label}
      aria-orientation="vertical"
      tabIndex={-1}
      {...stylex.props(styles.rail)}
      style={{ "--jump-count": items.length } as CSSProperties}
      onKeyDown={(event) => {
        const target = markerForKey(event);
        if (!target) return;
        event.preventDefault();
        keyboard.current = true;
        if (target === event.target) {
          showPreview(target.dataset.jumpId ?? null);
        } else {
          target.focus({ preventScroll: true });
        }
        reveal(event.currentTarget, target);
      }}
      onWheel={() => {
        keyboard.current = false;
      }}
      onMouseLeave={({ currentTarget }) => followReadingPosition(currentTarget)}
      onBlur={({ currentTarget, relatedTarget }) => {
        if (currentTarget.contains(relatedTarget)) return;
        keyboard.current = false;
        followReadingPosition(currentTarget);
      }}
    >
      <Tooltip
        delay={highlighted >= 0 ? 0 : 80}
        closeDelay={0}
        open={highlighted >= 0}
        triggerId={item ? markerPrefix + previewIndex : null}
        // Home and End can scroll another trigger under a stationary pointer.
        canOpen={(trigger) => !keyboard.current || trigger.matches(":focus")}
        onOpenChange={(open, trigger) => {
          if (pointer.current !== null) return;
          showPreview(
            open ? (trigger?.getAttribute("data-jump-id") ?? null) : null,
          );
        }}
      >
        {items.map(({ id, title }, index) => {
          const active = id === current;
          const emphasis =
            highlighted < 0
              ? undefined
              : aroundPreview[Math.abs(index - highlighted)];
          const position = itemLabel(index + 1);
          return (
            <ButtonPrimitive
              key={id}
              id={markerPrefix + index}
              data-focus-inset=""
              data-jump-id={id}
              {...stylex.props(styles.target)}
              aria-label={title ? `${position} · ${title}` : position}
              aria-current={active ? "location" : undefined}
              tabIndex={id === tabStop?.id ? 0 : -1}
              onPointerDownCapture={(event) => startDrag(event, id)}
              onPointerMove={(event) => {
                // WebKit also sends a move with no displacement after a keyboard scroll.
                if (keyboard.current && (event.movementX || event.movementY)) {
                  keyboard.current = false;
                  showPreview(id);
                }
                scrub(event);
              }}
              onPointerUp={endDrag}
              onPointerCancel={endDrag}
              onLostPointerCapture={endDrag}
              onFocus={(event) => {
                keyboard.current =
                  event.currentTarget.matches(":focus-visible");
                setFocus(id);
              }}
              onBlur={() => setFocus(null)}
              onClick={(event) => {
                // A drag releases its click on the marker that captured the pointer.
                if (event.detail && scrubbed.current) {
                  scrubbed.current = null;
                  return;
                }
                onJump(id, "activate");
              }}
            >
              <span
                aria-hidden
                {...stylex.props(
                  styles.mark,
                  active && styles.current,
                  emphasis,
                )}
              />
            </ButtonPrimitive>
          );
        })}
        {item && (
          <Tooltip.Content
            placement="end"
            offset={4}
            {...stylex.props(styles.preview)}
          >
            <span dir="auto" {...stylex.props(styles.title)}>
              {item.title || itemLabel(previewIndex + 1)}
            </span>
            <span dir="ltr" {...stylex.props(styles.position)}>
              {previewIndex + 1} / {items.length}
            </span>
            {item.description && (
              <span dir="auto" {...stylex.props(styles.description)}>
                {item.description}
              </span>
            )}
          </Tooltip.Content>
        )}
      </Tooltip>
    </ScrollShadow>
  );
}
