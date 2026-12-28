import * as token from "@flame/ui/tokens.stylex";
import { useRef, useState, type KeyboardEvent, type PointerEvent } from "react";
import { isImeKey } from "@flame/ui";
import { type Translate } from "@flame/component-sdk";
import { type Frame } from "../contracts/content";
import {
  type ElementView,
  type SlideLayout,
  type SlideView,
} from "../contracts/layouts";
import { EMU_PER_INCH, elementName, label } from "./slides-presentation";

const NUDGE = EMU_PER_INCH / 10;

interface Gesture {
  id: string;
  mode: "move" | "resize";
  pointer: number;
  x: number;
  y: number;
  scale: number;
  start: Frame;
  frame: Frame;
}

function frameAt(gesture: Gesture, event: PointerEvent<HTMLElement>): Frame {
  const dx = Math.round((event.clientX - gesture.x) * gesture.scale);
  const dy = Math.round((event.clientY - gesture.y) * gesture.scale);
  const { start } = gesture;
  return gesture.mode === "move"
    ? { ...start, x: start.x + dx, y: start.y + dy }
    : {
        ...start,
        width: Math.max(0, start.width + dx),
        height: Math.max(0, start.height + dy),
      };
}

// Data-bearing and picture elements are tinted so their frames read apart from text.
const ELEMENT_FILL: Partial<Record<ElementView["kind"], string>> = {
  chart: token.surface.accentSoft,
  table: token.surface.accentSoft,
  picture: token.surface.surfaceTertiary,
  text: "transparent",
};

export function Canvas({
  layout,
  slide,
  selected,
  editable,
  onSelect,
  onFrame,
  onDelete,
  t,
}: {
  layout: SlideLayout;
  slide: SlideView;
  selected?: string;
  editable: boolean;
  onSelect(id: string | undefined): void;
  onFrame(element: ElementView, frame: Frame): void;
  onDelete(element: ElementView): void;
  t: Translate;
}) {
  const surface = useRef<HTMLDivElement>(null);
  const [gesture, setGesture] = useState<Gesture>();
  const begin = (
    event: PointerEvent<HTMLElement>,
    element: ElementView,
    mode: "move" | "resize",
  ) => {
    event.stopPropagation();
    if (event.button !== 0 || gesture) return;
    event.currentTarget.closest("button")?.focus({ preventScroll: true });
    onSelect(element.id);
    if (!editable || !element.frame) return;
    const width = surface.current?.getBoundingClientRect().width;
    if (!width) return;
    event.currentTarget.setPointerCapture(event.pointerId);
    setGesture({
      id: element.id,
      mode,
      pointer: event.pointerId,
      x: event.clientX,
      y: event.clientY,
      scale: layout.width / width,
      start: element.frame,
      frame: element.frame,
    });
  };
  const move = (event: PointerEvent<HTMLElement>) => {
    if (!gesture || event.pointerId !== gesture.pointer) return;
    setGesture({ ...gesture, frame: frameAt(gesture, event) });
  };
  const end = (event: PointerEvent<HTMLElement>, element: ElementView) => {
    if (!gesture || event.pointerId !== gesture.pointer) return;
    const frame = frameAt(gesture, event);
    setGesture(undefined);
    if (
      frame.x !== gesture.start.x ||
      frame.y !== gesture.start.y ||
      frame.width !== gesture.start.width ||
      frame.height !== gesture.start.height
    )
      onFrame(element, frame);
  };
  const cancel = (event: PointerEvent<HTMLElement>) => {
    if (gesture?.pointer === event.pointerId) setGesture(undefined);
  };
  const keys = (event: KeyboardEvent<HTMLElement>, element: ElementView) => {
    if (
      !editable ||
      element.id !== selected ||
      event.defaultPrevented ||
      event.metaKey ||
      event.ctrlKey ||
      event.altKey ||
      isImeKey(event.nativeEvent)
    )
      return;
    if (gesture) {
      if (event.key === "Escape") {
        event.preventDefault();
        setGesture(undefined);
      }
      return;
    }
    if (event.key === "Delete" || event.key === "Backspace") {
      event.preventDefault();
      onDelete(element);
      return;
    }
    const step = event.shiftKey ? EMU_PER_INCH : NUDGE;
    const delta = {
      ArrowLeft: [-step, 0],
      ArrowRight: [step, 0],
      ArrowUp: [0, -step],
      ArrowDown: [0, step],
    }[event.key];
    if (!delta || !element.frame) return;
    event.preventDefault();
    onFrame(element, {
      ...element.frame,
      x: element.frame.x + delta[0]!,
      y: element.frame.y + delta[1]!,
    });
  };
  const percent = (value: number, total: number) => `${(value / total) * 100}%`;
  return (
    <div
      ref={surface}
      role="group"
      aria-label={t("slides.canvas", { number: slide.number })}
      aria-description={t("slides.keyboard")}
      onPointerDown={() => onSelect(undefined)}
      style={{
        position: "relative",
        width: "100%",
        aspectRatio: `${layout.width} / ${layout.height}`,
        overflow: "hidden",
        background: token.surface.surfaceSecondary,
        borderRadius: token.radius.sm,
      }}
    >
      {slide.elements.map((element) => {
        const frame =
          gesture?.id === element.id ? gesture.frame : element.frame;
        if (!frame) return null;
        const active = element.id === selected;
        return (
          <button
            key={element.id}
            type="button"
            tabIndex={active ? 0 : -1}
            aria-pressed={active}
            aria-label={elementName(element, t)}
            onPointerDown={(event) => begin(event, element, "move")}
            onPointerMove={move}
            onPointerUp={(event) => end(event, element)}
            onPointerCancel={cancel}
            onLostPointerCapture={cancel}
            onKeyDown={(event) => keys(event, element)}
            onClick={() => {
              if (!active) onSelect(element.id);
            }}
            style={{
              position: "absolute",
              containerType: "size",
              left: percent(frame.x, layout.width),
              top: percent(frame.y, layout.height),
              width: percent(frame.width, layout.width),
              height: percent(frame.height, layout.height),
              minWidth: 6,
              minHeight: 6,
              transform: element.rotation
                ? `rotate(${element.rotation}deg)`
                : undefined,
              paddingBlock: 0,
              paddingInline: token.space.s1,
              margin: 0,
              overflow: "hidden",
              textAlign: "start",
              border: 0,
              outline: active ? `2px solid ${token.color.accent}` : undefined,
              outlineOffset: -2,
              zIndex: active ? 1 : undefined,
              fontFamily: "inherit",
              color: token.color.foreground,
              cursor: editable && element.frame ? "move" : "pointer",
              touchAction: editable ? "none" : undefined,
              background: ELEMENT_FILL[element.kind] ?? token.surface.default,
            }}
          >
            <span
              style={{
                display: "-webkit-box",
                WebkitBoxOrient: "vertical",
                WebkitLineClamp: 2,
                overflow: "hidden",
                overflowWrap: "anywhere",
                fontSize: `clamp(0.6875rem, 44cqh, ${token.fontSize.uiSm})`,
                lineHeight: 1.08,
                paddingInlineEnd: active && editable ? 10 : undefined,
              }}
            >
              {label(element, t)}
            </span>
            {active && editable && element.frame && (
              <span
                aria-hidden
                onPointerDown={(event) => begin(event, element, "resize")}
                onPointerMove={(event) => {
                  event.stopPropagation();
                  move(event);
                }}
                onPointerUp={(event) => {
                  event.stopPropagation();
                  end(event, element);
                }}
                style={{
                  position: "absolute",
                  right: 0,
                  bottom: 0,
                  width: 10,
                  height: 10,
                  cursor: "nwse-resize",
                  background: token.color.accent,
                }}
              />
            )}
          </button>
        );
      })}
    </div>
  );
}
