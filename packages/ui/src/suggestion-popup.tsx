import {
  autoUpdate,
  flip,
  offset,
  shift,
  size,
  useFloating,
} from "@floating-ui/react-dom";
import * as stylex from "@stylexjs/stylex";
import { useId, useLayoutEffect, useMemo, useRef, type ReactNode } from "react";
import { createPortal } from "react-dom";
import { Button } from "./button";
import { ButtonPrimitive } from "./button-primitive";
import { MENU_SURFACE } from "./control-surface";
import { FLOATING_PANEL } from "./floating-surface";
import { isImeKey } from "./keyboard";
import { floatingRow } from "./option-row";
import { color, space, type } from "./tokens.stylex";

const styles = stylex.create({
  popup: {
    zIndex: "var(--layer-floating)",
    overflow: "auto",
    overscrollBehavior: "contain",
    boxSizing: "border-box",
    width: "max-content",
    minWidth: "min(14rem, var(--suggestion-width, 90vw))",
    maxWidth: "min(30rem, 90vw, var(--suggestion-width, 90vw))",
    maxHeight: "min(20rem, var(--suggestion-height, 100dvh))",
  },
  wide: { width: "min(22rem, 90vw, var(--suggestion-width, 90vw))" },
  option: { gap: space.s2 },
  description: {
    minWidth: 0,
    overflow: "hidden",
    textOverflow: "ellipsis",
    whiteSpace: "nowrap",
    color: color.muted,
  },
  feedback: {
    display: "flex",
    flexWrap: "wrap",
    alignItems: "center",
    gap: space.s2,
    padding: space.s2,
    color: color.muted,
    overflowWrap: "anywhere",
  },
});

export interface SuggestionOption {
  id: string;
  label: ReactNode;
  description?: ReactNode;
  select(): void;
}

export interface SuggestionPopupProps {
  owner: HTMLElement;
  listbox?: HTMLElement;
  label: string;
  frame?: Element | null;
  tokenLength?: number;
  wide?: boolean;
  options: readonly SuggestionOption[];
  selectedIndex: number | null;
  onHighlight(index: number): void;
  empty?: ReactNode;
  retry?: { label: string; run(): void };
}

function anchorRect(owner: HTMLElement, frame: Element, tokenLength?: number) {
  const bounds = frame.getBoundingClientRect();
  const selection = owner.ownerDocument.getSelection();
  const node = selection?.anchorNode;
  if (
    !tokenLength ||
    !selection?.isCollapsed ||
    !selection.rangeCount ||
    !node ||
    !owner.contains(node)
  )
    return bounds;
  const range = selection.getRangeAt(0).cloneRange();
  const start = selection.anchorOffset - tokenLength;
  if (node.nodeType === Node.TEXT_NODE && start >= 0)
    range.setStart(node, start);
  const token = range.getClientRects()[0] ?? range.getBoundingClientRect();
  return DOMRect.fromRect({
    x: token.left,
    y: bounds.top,
    width: token.width,
    height: bounds.height,
  });
}

const gap = 6;

export function SuggestionPopup({
  owner,
  listbox,
  label,
  frame,
  tokenLength,
  wide,
  options,
  selectedIndex,
  onHighlight,
  empty,
  retry,
}: SuggestionPopupProps) {
  const id = useId();
  const active =
    selectedIndex === null ? undefined : options[selectedIndex]?.id;
  const reference = useMemo(
    () => ({
      contextElement: owner,
      getBoundingClientRect: () =>
        anchorRect(owner, frame ?? owner, tokenLength),
    }),
    [owner, frame, tokenLength],
  );
  const { refs, floatingStyles, isPositioned, update } = useFloating({
    elements: { reference },
    strategy: "fixed",
    placement: "top-start",
    whileElementsMounted: autoUpdate,
    middleware: [
      offset(gap),
      flip({ padding: gap }),
      shift({ padding: gap }),
      size({
        padding: gap,
        apply({ availableWidth, availableHeight, elements }) {
          elements.floating.style.setProperty(
            "--suggestion-width",
            `${Math.max(0, availableWidth)}px`,
          );
          elements.floating.style.setProperty(
            "--suggestion-height",
            `${Math.max(0, availableHeight)}px`,
          );
        },
      }),
    ],
  });
  useLayoutEffect(() => {
    const doc = owner.ownerDocument;
    doc.addEventListener("selectionchange", update);
    return () => doc.removeEventListener("selectionchange", update);
  }, [owner, update]);
  useLayoutEffect(() => {
    const target = listbox ?? owner;
    const attribute = listbox ? "aria-labelledby" : "aria-controls";
    target.setAttribute(attribute, id);
    return () => {
      if (target.getAttribute(attribute) === id)
        target.removeAttribute(attribute);
    };
  }, [owner, listbox, id]);
  useLayoutEffect(() => {
    if (active) owner.setAttribute("aria-activedescendant", active);
    else owner.removeAttribute("aria-activedescendant");
    return () => {
      if (owner.getAttribute("aria-activedescendant") === active)
        owner.removeAttribute("aria-activedescendant");
    };
  }, [owner, active]);
  useLayoutEffect(() => {
    if (active && isPositioned) {
      owner.ownerDocument
        .getElementById(active)
        ?.scrollIntoView({ block: "nearest", inline: "nearest" });
    }
  }, [owner, active, isPositioned]);

  const hasOptions = options.length > 0;
  const retryButton = useRef<HTMLButtonElement>(null);
  useLayoutEffect(() => {
    const button = retryButton.current;
    if (!button) return;
    const tab = (event: KeyboardEvent) => {
      if (
        event.defaultPrevented ||
        event.key !== "Tab" ||
        event.shiftKey ||
        isImeKey(event)
      )
        return;
      event.preventDefault();
      button.focus({ preventScroll: true });
    };
    owner.addEventListener("keydown", tab);
    return () => owner.removeEventListener("keydown", tab);
  }, [owner, hasOptions, retry]);
  const popup = (
    <div
      ref={refs.setFloating}
      data-slot="suggestion-popup"
      {...(!listbox && {
        id,
        role: hasOptions ? "listbox" : undefined,
        "aria-label": label,
      })}
      {...stylex.props(
        FLOATING_PANEL,
        MENU_SURFACE.content,
        styles.popup,
        wide && styles.wide,
        type.uiSm,
      )}
      style={{
        ...floatingStyles,
        visibility: isPositioned ? "visible" : "hidden",
      }}
      onMouseDown={(event) => event.preventDefault()}
    >
      {hasOptions ? (
        options.map((option, index) => (
          <ButtonPrimitive
            type="button"
            role="option"
            id={option.id}
            key={option.id}
            aria-selected={selectedIndex === index}
            tabIndex={-1}
            onPointerMove={(event) => {
              if (event.pointerType !== "touch" && selectedIndex !== index)
                onHighlight(index);
            }}
            onClick={option.select}
            {...stylex.props(floatingRow("flex"), styles.option, type.uiSm)}
          >
            {option.label}
            {option.description && (
              <span {...stylex.props(styles.description)}>
                {option.description}
              </span>
            )}
          </ButtonPrimitive>
        ))
      ) : (
        <div {...stylex.props(styles.feedback)}>
          <span role="status">{empty}</span>
          {retry && (
            <Button
              ref={retryButton}
              size="sm"
              variant="ghost"
              onKeyDown={(event) => {
                if (
                  event.key === "Escape" ||
                  (event.shiftKey && event.key === "Tab")
                ) {
                  event.preventDefault();
                  owner.focus({ preventScroll: true });
                }
              }}
              onClick={() => {
                owner.focus({ preventScroll: true });
                retry.run();
              }}
            >
              {retry.label}
            </Button>
          )}
        </div>
      )}
    </div>
  );
  const body = owner.ownerDocument.body;
  if (!listbox) return createPortal(popup, body);
  return createPortal(
    <>
      <span id={id} hidden>
        {label}
      </span>
      {hasOptions ? popup : createPortal(popup, body)}
    </>,
    listbox,
  );
}
