import * as stylex from "@stylexjs/stylex";
import { useRef, useState, type KeyboardEvent, type PointerEvent } from "react";
import { ButtonPrimitive } from "../basic/button-primitive";
import { isImeKey } from "../keyboard";
import { color, fontSize, radius, space, surface } from "../tokens.stylex";

export interface CanvasFrame {
  x: number;
  y: number;
  width: number;
  height: number;
}

export interface CanvasItem {
  key: string;
  label: string;
  accessibleName?: string;
  frame?: CanvasFrame;
  rotation?: number;
  fill?: "plain" | "muted" | "accent";
}

export interface FrameCanvasProps {
  label: string;
  description?: string;
  width: number;
  height: number;
  items: readonly CanvasItem[];
  selectedKey?: string;
  onSelectionChange(key: string | null): void;
  step?: number;
  onFrameChange?(key: string, frame: CanvasFrame): void;
  onDelete?(key: string): void;
}

const styles = stylex.create({
  canvas: {
    position: "relative",
    width: "100%",
    borderRadius: radius.sm,
    boxShadow: `0 0 0 1px ${surface.border}`,
    overflow: "hidden",
    userSelect: "none",
  },
  item: {
    position: "absolute",
    containerType: "size",
    minWidth: 6,
    minHeight: 6,
    margin: 0,
    paddingBlock: 0,
    paddingInline: 0,
    overflow: "hidden",
    textAlign: "start",
    color: color.foreground,
    fontFamily: "inherit",
    backgroundColor: {
      default: surface.default,
      ":hover": surface.defaultHover,
    },
    cursor: "pointer",
  },
  plain: {
    backgroundColor: { default: "transparent", ":hover": surface.hover },
  },
  muted: {
    backgroundColor: {
      default: surface.surfaceTertiary,
      ":hover": surface.surfaceTertiaryHover,
    },
  },
  accent: { backgroundColor: surface.accentSoft },
  movable: { cursor: "move", touchAction: "none" },
  selected: {
    zIndex: 1,
    boxShadow: {
      default: `inset 0 0 0 1px ${color.accent}`,
      ":focus-visible": "none",
    },
  },
  label: {
    display: "-webkit-box",
    WebkitBoxOrient: "vertical",
    WebkitLineClamp: 2,
    paddingInline: `min(${space.s2}, 9cqw)`,
    overflow: "hidden",
    overflowWrap: "anywhere",
    fontSize: `clamp(0.6875rem, 44cqh, ${fontSize.uiSm})`,
    lineHeight: 1.08,
  },
  withHandle: { paddingInlineEnd: 10 },
  handle: {
    position: "absolute",
    right: 0,
    bottom: 0,
    width: "min(24px,45cqw)",
    height: "min(24px,75cqh)",
    cursor: "nwse-resize",
    "::after": {
      content: '""',
      position: "absolute",
      right: 0,
      bottom: 0,
      width: 9,
      height: 9,
      backgroundColor: color.accent,
    },
  },
});

interface Gesture {
  key: string;
  pointer: number;
  x: number;
  y: number;
  scale: number;
  resize: boolean;
  rotation: number;
  start: CanvasFrame;
  preview: CanvasFrame;
}

function move(frame: CanvasFrame, dx: number, dy: number): CanvasFrame {
  return { ...frame, x: frame.x + dx, y: frame.y + dy };
}

function resize(
  frame: CanvasFrame,
  angle: number,
  dw: number,
  dh: number,
): CanvasFrame {
  const width = Math.max(0, frame.width + Math.round(dw));
  const height = Math.max(0, frame.height + Math.round(dh));
  const x = (width - frame.width) / 2;
  const y = (height - frame.height) / 2;
  // The opposite corner stays fixed while the rotation center moves.
  return {
    x: frame.x + Math.round((Math.cos(angle) - 1) * x - Math.sin(angle) * y),
    y: frame.y + Math.round(Math.sin(angle) * x + (Math.cos(angle) - 1) * y),
    width,
    height,
  };
}

function frameAt(gesture: Gesture, event: PointerEvent<HTMLButtonElement>) {
  const dx = (event.clientX - gesture.x) * gesture.scale;
  const dy = (event.clientY - gesture.y) * gesture.scale;
  const { start, rotation } = gesture;
  if (!gesture.resize) return move(start, Math.round(dx), Math.round(dy));
  return resize(
    start,
    rotation,
    dx * Math.cos(rotation) + dy * Math.sin(rotation),
    dy * Math.cos(rotation) - dx * Math.sin(rotation),
  );
}

function sameFrame(a: CanvasFrame, b: CanvasFrame) {
  return (
    a.x === b.x && a.y === b.y && a.width === b.width && a.height === b.height
  );
}

const percent = (value: number, total: number) => `${(value / total) * 100}%`;

export function FrameCanvas({
  width,
  height,
  label,
  description,
  items,
  selectedKey,
  onSelectionChange,
  step = 1,
  onFrameChange,
  onDelete,
}: FrameCanvasProps) {
  const canvas = useRef<HTMLDivElement>(null);
  const [gesture, setGesture] = useState<Gesture>();
  if (
    gesture &&
    (!onFrameChange ||
      gesture.key !== selectedKey ||
      !items.some((item) => item.key === selectedKey && item.frame))
  ) {
    setGesture(undefined);
  }
  if (!(width > 0 && height > 0)) return null;
  function begin(
    event: PointerEvent<HTMLButtonElement>,
    key: string,
    frame: CanvasFrame,
    angle: number,
  ) {
    if (!event.isPrimary || event.button !== 0 || gesture) return;
    event.currentTarget.focus({ preventScroll: true });
    if (selectedKey !== key) onSelectionChange(key);
    const size = canvas.current?.getBoundingClientRect().width;
    if (!onFrameChange || !size) return;
    event.currentTarget.setPointerCapture(event.pointerId);
    setGesture({
      key,
      pointer: event.pointerId,
      x: event.clientX,
      y: event.clientY,
      scale: width / size,
      resize:
        (event.target as Element).closest('[data-slot="resize-handle"]') !==
        null,
      rotation: angle,
      start: frame,
      preview: frame,
    });
  }

  function cancel(event: PointerEvent<HTMLButtonElement>) {
    if (gesture?.pointer === event.pointerId) setGesture(undefined);
  }

  function keys(
    event: KeyboardEvent<HTMLButtonElement>,
    key: string,
    frame: CanvasFrame,
    angle: number,
  ) {
    if (
      event.defaultPrevented ||
      key !== selectedKey ||
      event.metaKey ||
      event.ctrlKey ||
      isImeKey(event.nativeEvent)
    ) {
      return;
    }
    if (event.key === "Escape") {
      event.preventDefault();
      event.stopPropagation();
      if (!event.repeat) {
        if (gesture) {
          setGesture(undefined);
        } else {
          onSelectionChange(null);
        }
      }
      return;
    }
    if (event.key === "Delete" || event.key === "Backspace") {
      event.preventDefault();
      if (!gesture && !event.altKey) onDelete?.(key);
      return;
    }
    if (gesture || !onFrameChange) return;
    const unit = event.shiftKey ? step * 10 : step;
    const delta = {
      ArrowLeft: [-unit, 0],
      ArrowRight: [unit, 0],
      ArrowUp: [0, -unit],
      ArrowDown: [0, unit],
    }[event.key];
    if (!delta) return;
    event.preventDefault();
    const next = event.altKey
      ? resize(frame, angle, delta[0]!, delta[1]!)
      : move(frame, delta[0]!, delta[1]!);
    if (!sameFrame(frame, next)) onFrameChange(key, next);
  }

  return (
    <div
      ref={canvas}
      data-slot="frame-canvas"
      role="group"
      aria-label={label}
      aria-description={description}
      onClick={(event) => {
        if (event.target === event.currentTarget && selectedKey !== undefined) {
          onSelectionChange(null);
        }
      }}
      style={{ aspectRatio: `${width} / ${height}` }}
      {...stylex.props(styles.canvas)}
    >
      {items.map(
        ({ key, frame, label, accessibleName, fill, rotation = 0 }) => {
          if (!frame) return null;
          const active = key === selectedKey;
          const showHandle = active && !!onFrameChange;
          const angle = (rotation * Math.PI) / 180;
          const box = gesture?.key === key ? gesture.preview : frame;
          return (
            <ButtonPrimitive
              key={key}
              data-focus-inset
              tabIndex={active ? 0 : -1}
              aria-pressed={active}
              aria-label={accessibleName ?? label}
              onPointerDown={(event) => begin(event, key, frame, angle)}
              onPointerMove={(event) => {
                if (
                  gesture?.pointer === event.pointerId &&
                  gesture.key === key
                ) {
                  setGesture({ ...gesture, preview: frameAt(gesture, event) });
                }
              }}
              onPointerUp={(event) => {
                if (
                  gesture?.pointer !== event.pointerId ||
                  gesture.key !== key
                ) {
                  return;
                }
                const next = frameAt(gesture, event);
                setGesture(undefined);
                if (
                  active &&
                  sameFrame(gesture.start, frame) &&
                  !sameFrame(frame, next)
                ) {
                  onFrameChange?.(key, next);
                }
              }}
              onPointerCancel={cancel}
              onLostPointerCapture={cancel}
              onKeyDown={(event) => keys(event, key, frame, angle)}
              onClick={() => {
                if (!active) onSelectionChange(key);
              }}
              style={{
                left: percent(box.x, width),
                top: percent(box.y, height),
                width: percent(box.width, width),
                height: percent(box.height, height),
                transform: rotation ? `rotate(${rotation}deg)` : undefined,
              }}
              {...stylex.props(
                styles.item,
                fill && styles[fill],
                !!onFrameChange && styles.movable,
                active && styles.selected,
              )}
            >
              <span
                {...stylex.props(styles.label, showHandle && styles.withHandle)}
              >
                {label}
              </span>
              {showHandle && (
                <span
                  aria-hidden
                  data-slot="resize-handle"
                  {...stylex.props(styles.handle)}
                />
              )}
            </ButtonPrimitive>
          );
        },
      )}
    </div>
  );
}
