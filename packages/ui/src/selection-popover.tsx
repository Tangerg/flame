import { useCallback, useEffect, useEffectEvent, useState } from "react";
import { AnimatePresence, motion, useIsPresent } from "motion/react";
import {
  autoUpdate,
  flip,
  hide,
  offset,
  shift,
  useFloating,
  type Placement,
} from "@floating-ui/react-dom";
import * as stylex from "@stylexjs/stylex";
import { Button } from "./button";
import { isConcealed } from "./focus";
import { Icon, type IconGlyph } from "./font-scale";
import { FLOATING_FACE, FLOATING_LAYER } from "./floating-surface";
import { isImeKey } from "./keyboard";
import { selectionDurationMs, useMotionDisabled } from "./selection-motion";
import { radius, space } from "./tokens.stylex";

export interface SelectionTarget<Value> {
  range: StaticRange;
  reader: HTMLElement;
  viewport?: Element | null;
  value: Value;
}

export interface SelectionPopoverProps<Value> {
  capture(start: Element): SelectionTarget<Value> | null;
  actions: readonly {
    id: string;
    label: string;
    glyph: IconGlyph;
    run(value: Value): void;
  }[];
}

const styles = stylex.create({
  bar: {
    display: "flex",
    flexWrap: "wrap",
    maxWidth: "calc(100dvw - 12px)",
    alignItems: "center",
    borderRadius: radius.floatingPanel,
    padding: space.s0_5,
  },
  action: {
    gap: space.s1_5,
    paddingInline: space.s2_5,
    overflowWrap: "anywhere",
  },
});

function anchorPassage<Value>(
  { range: selection, reader, viewport, value }: SelectionTarget<Value>,
  y: number,
) {
  const { startContainer, startOffset, endContainer, endOffset } = selection;
  const contextElement =
    startContainer instanceof Element
      ? startContainer
      : startContainer.parentElement;
  if (
    !contextElement?.isConnected ||
    !reader.isConnected ||
    isConcealed(reader)
  )
    return null;
  const range = reader.ownerDocument.createRange();
  range.setStart(startContainer, startOffset);
  range.setEnd(endContainer, endOffset);
  const box = range.getBoundingClientRect();
  if (!box.width || !box.height) return null;
  const first = range.getClientRects()[0];
  const multiline = first && box.height > first.height + 1;
  const last = multiline && y > box.top + box.height / 2;
  const column = reader.getBoundingClientRect();
  // Near the edge, put the action in the gutter, clear of adjacent rows.
  const left = box.left - column.left;
  const right = column.right - box.right;
  let placement: Placement = last ? "bottom" : "top";
  if (viewport && !multiline && Math.min(left, right) <= 4 * box.height)
    placement = left <= right ? "left" : "right";
  const reference = {
    contextElement,
    getBoundingClientRect() {
      const bounds = range.getBoundingClientRect();
      if (!multiline) return bounds;
      const rects = range.getClientRects();
      // Follow the released end, clearing the whole passage when flipping.
      const line = rects[last ? rects.length - 1 : 0] ?? bounds;
      return new DOMRect(line.left, bounds.top, line.width, bounds.height);
    },
  };
  return { value, reference, placement, reader, viewport, left, right };
}

type Passage<Value> = NonNullable<ReturnType<typeof anchorPassage<Value>>>;

function PassageActions<Value>({
  passage,
  actions,
  dismiss,
}: {
  passage: Passage<Value>;
  actions: SelectionPopoverProps<Value>["actions"];
  dismiss: () => void;
}) {
  const present = useIsPresent();
  const still = useMotionDisabled();
  const { reference } = passage;
  const collision = { boundary: passage.viewport ?? [], padding: 6 };
  const { refs, floatingStyles, placement, isPositioned, middlewareData } =
    useFloating({
      elements: { reference },
      strategy: "fixed",
      placement: passage.placement,
      whileElementsMounted: autoUpdate,
      middleware: [
        offset(({ placement }) => {
          if (placement === "left") return Math.max(0, passage.left) + 16;
          if (placement === "right") return Math.max(0, passage.right) + 16;
          return 10;
        }),
        flip({
          ...collision,
          fallbackPlacements:
            passage.placement === "left" || passage.placement === "right"
              ? ["top", "bottom"]
              : undefined,
        }),
        shift(collision),
        hide(),
      ],
    });
  const hidden = middlewareData.hide?.referenceHidden;
  useEffect(() => {
    if (!present) return;
    if (hidden) return dismiss();
    const controller = new AbortController();
    const { signal } = controller;
    const key = (event: KeyboardEvent) => {
      if (event.key === "Escape" && !isImeKey(event)) {
        event.preventDefault();
        event.stopPropagation();
      }
      dismiss();
    };
    window.addEventListener("keydown", key, { capture: true, signal });
    window.addEventListener("blur", dismiss, { signal });
    document.addEventListener("copy", dismiss, { capture: true, signal });
    document.addEventListener("selectionchange", dismiss, { signal });
    return () => controller.abort();
  }, [present, hidden, dismiss]);
  const x = placement === "left" ? 4 : placement === "right" ? -4 : 0;
  const y = placement === "top" ? 4 : placement === "bottom" ? -4 : 0;
  return (
    <div
      ref={refs.setFloating}
      {...stylex.props(FLOATING_LAYER)}
      data-slot="selection-popover"
      inert={!present}
      style={{
        ...floatingStyles,
        visibility: isPositioned && !hidden ? "visible" : "hidden",
      }}
      onMouseDown={(event) => event.preventDefault()}
    >
      <motion.div
        {...stylex.props(FLOATING_FACE, styles.bar)}
        initial={{ opacity: 0, x, y }}
        animate={{ opacity: 1, x: 0, y: 0 }}
        exit={{ opacity: 0, x: x / 2, y: y / 2 }}
        transition={{
          duration: still ? 0 : selectionDurationMs("fast") / 1000,
          ease: "easeOut",
        }}
      >
        {actions.map((action) => (
          <Button
            key={action.id}
            variant="ghost"
            size="sm"
            tabIndex={-1}
            className={stylex.props(styles.action).className}
            onClick={() => {
              dismiss();
              if (
                reference.contextElement.isConnected &&
                passage.reader.isConnected &&
                !isConcealed(passage.reader)
              )
                action.run(passage.value);
            }}
          >
            <Icon glyph={action.glyph} size="sm" />
            {action.label}
          </Button>
        ))}
      </motion.div>
    </div>
  );
}

/** A pointer shortcut that leaves the native text selection and focus in its reader. */
export function SelectionPopover<Value>({
  actions,
  capture,
}: SelectionPopoverProps<Value>) {
  const [passage, setPassage] = useState<Passage<Value> | null>(null);
  const dismiss = useCallback(() => setPassage(null), []);
  const release = useEffectEvent((start: Element, y: number) => {
    const target = capture(start);
    if (target) setPassage(anchorPassage(target, y));
  });
  const enabled = actions.length > 0;
  useEffect(() => {
    if (!enabled) {
      dismiss();
      return;
    }
    let start: Element | undefined;
    let frame = 0;
    const reset = () => {
      cancelAnimationFrame(frame);
      start = undefined;
      dismiss();
    };
    const begin = (event: PointerEvent) => {
      if (
        event.target instanceof Element &&
        event.target.closest('[data-slot="selection-popover"]')
      )
        return;
      reset();
      if (
        !event.isPrimary ||
        event.button !== 0 ||
        event.pointerType === "touch"
      )
        return;
      const node = event.composedPath()[0];
      if (
        node instanceof Element &&
        !node.closest("input,textarea,[contenteditable],button")
      )
        start = node;
    };
    const finish = (event: PointerEvent) => {
      const trigger = start;
      start = undefined;
      if (!trigger || !event.isPrimary || event.button !== 0) return;
      // A selection restored by following a reference is not a new gesture.
      frame = requestAnimationFrame(() => release(trigger, event.clientY));
    };
    const controller = new AbortController();
    const options = { capture: true, signal: controller.signal };
    document.addEventListener("pointerdown", begin, options);
    document.addEventListener("pointerup", finish, options);
    document.addEventListener("pointercancel", reset, options);
    document.addEventListener("contextmenu", reset, options);
    return () => {
      cancelAnimationFrame(frame);
      controller.abort();
    };
  }, [enabled, dismiss]);
  return (
    <AnimatePresence>
      {passage && enabled && (
        <PassageActions passage={passage} actions={actions} dismiss={dismiss} />
      )}
    </AnimatePresence>
  );
}
