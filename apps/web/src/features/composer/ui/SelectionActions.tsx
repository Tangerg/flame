import { useCallback, useEffect, useState } from "react";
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
import type { TextSelectionAction } from "@flame/component-sdk";
import { Button, Icon, isConcealed, quotedReaderOf } from "@flame/ui";
import { FLOATING_FACE, FLOATING_LAYER } from "@flame/ui/floating-surface";
import { radius, space } from "@flame/ui/tokens.stylex";
import { useComposer } from "@/features/composer/public/composer";
import {
  captureTextSelection,
  type CapturedTextSelection,
  useTextSelectionActions,
} from "@/features/composer/public/textSelection";
import { useMotion } from "@/lib/motion";

const styles = stylex.create({
  bar: {
    display: "flex",
    alignItems: "center",
    borderRadius: radius.floatingPanel,
    padding: space.s0_5,
  },
  action: { gap: space.s1_5, paddingInline: space.s2_5 },
});

function anchorPassage({ range: selection, invocation }: CapturedTextSelection, y: number) {
  const { startContainer, startOffset, endContainer, endOffset } = selection;
  const contextElement =
    startContainer instanceof Element ? startContainer : startContainer.parentElement;
  const reader = quotedReaderOf(startContainer);
  if (!contextElement || !reader) return null;
  const range = document.createRange();
  range.setStart(startContainer, startOffset);
  range.setEnd(endContainer, endOffset);
  const box = range.getBoundingClientRect();
  if (!box.width || !box.height) return null;
  const first = range.getClientRects()[0];
  const multiline = first && box.height > first.height + 1;
  const last = multiline && y > box.top + box.height / 2;
  const column = reader.host.getBoundingClientRect();
  const viewport = reader.host.closest(".transcript-edges");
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
  return { invocation, reference, placement, reader: reader.host, viewport, left, right };
}

type Passage = NonNullable<ReturnType<typeof anchorPassage>>;

function PassageActions({
  passage,
  actions,
  dismiss,
}: {
  passage: Passage;
  actions: readonly TextSelectionAction[];
  dismiss: () => void;
}) {
  const present = useIsPresent();
  const { disclosureExitTransition } = useMotion();
  const { reference } = passage;
  const collision = {
    boundary: passage.viewport ?? undefined,
    altBoundary: true,
    padding: 6,
  };
  const { refs, floatingStyles, placement, isPositioned, middlewareData } = useFloating({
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
      if (event.key === "Escape" && !event.isComposing) {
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
      data-slot="selection-actions"
      inert={!present}
      style={{ ...floatingStyles, visibility: isPositioned && !hidden ? "visible" : "hidden" }}
      onMouseDown={(event) => event.preventDefault()}
    >
      <motion.div
        {...stylex.props(FLOATING_FACE, styles.bar)}
        initial={{ opacity: 0, x, y }}
        animate={{ opacity: 1, x: 0, y: 0 }}
        exit={{ opacity: 0, x: x / 2, y: y / 2 }}
        transition={disclosureExitTransition}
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
              if (reference.contextElement.isConnected && !isConcealed(passage.reader))
                action.run(passage.invocation);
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

export function SelectionActions() {
  const { captureAddReference } = useComposer();
  const actions = useTextSelectionActions();
  const [passage, setPassage] = useState<Passage | null>(null);
  const dismiss = useCallback(() => setPassage(null), []);
  useEffect(() => {
    if (!actions.length) return;
    let start: Node | undefined;
    let frame = 0;
    const reset = () => {
      cancelAnimationFrame(frame);
      start = undefined;
      dismiss();
    };
    const begin = (event: PointerEvent) => {
      if (
        event.target instanceof Element &&
        event.target.closest('[data-slot="selection-actions"]')
      )
        return;
      reset();
      if (!event.isPrimary || event.button !== 0 || event.pointerType === "touch") return;
      const node = event.composedPath()[0];
      if (
        node instanceof Element &&
        !node.closest("input,textarea,[contenteditable],button") &&
        quotedReaderOf(node)
      )
        start = node;
    };
    const finish = (event: PointerEvent) => {
      const trigger = start;
      start = undefined;
      if (!trigger || !event.isPrimary || event.button !== 0) return;
      // A selection restored by following a reference is not a new gesture.
      frame = requestAnimationFrame(() => {
        const captured = captureTextSelection(captureAddReference, trigger);
        if (captured) setPassage(anchorPassage(captured, event.clientY));
      });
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
  }, [captureAddReference, actions.length, dismiss]);
  return (
    <AnimatePresence>
      {passage && actions.length > 0 && (
        <PassageActions passage={passage} actions={actions} dismiss={dismiss} />
      )}
    </AnimatePresence>
  );
}
