import * as stylex from "@stylexjs/stylex";
import {
  createContext,
  use,
  useId,
  useLayoutEffect,
  useMemo,
  useRef,
  type ReactNode,
  type RefObject,
} from "react";
import { createPortal } from "react-dom";
import { layerSide, useAnchoredLayer } from "../basic/anchored-layer";
import { Button } from "../basic/button";
import { ButtonPrimitive } from "../basic/button-primitive";
import { optionItem } from "../basic/option-item.styles";
import { optionPopupStyles, overlayMotion } from "../basic/overlay.styles";
import { popup } from "../basic/popup.stylex";
import { ScrollShadow } from "../basic/scroll-shadow";
import { isImeKey } from "../keyboard";
import { OVERLAY_SURFACE } from "../control-surface";
import { color, layout, space, type } from "../tokens.stylex";

const styles = stylex.create({
  popup: {
    boxSizing: "border-box",
    width: "max-content",
    minWidth: `min(14rem, ${popup.width})`,
    maxWidth: `min(30rem, ${popup.width})`,
    maxHeight: `min(20rem, ${popup.height})`,
  },
  wide: { width: "22rem" },
  list: {
    minHeight: 0,
    padding: layout.menuInset,
    overscrollBehavior: "contain",
  },
  name: {
    flexShrink: 0,
    maxWidth: "70%",
    overflow: "hidden",
    textOverflow: "ellipsis",
    whiteSpace: "nowrap",
  },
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
    padding: `calc(${layout.menuInset} + ${space.s2})`,
    color: color.muted,
    overflowWrap: "anywhere",
  },
});

/** The box around an editor. Suggestions stand outside of it. */
export const SuggestionFrameContext =
  createContext<RefObject<HTMLElement | null> | null>(null);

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
  ) {
    return bounds;
  }
  const range = selection.getRangeAt(0).cloneRange();
  const start = selection.anchorOffset - tokenLength;
  if (node.nodeType === Node.TEXT_NODE && start >= 0) {
    range.setStart(node, start);
  }
  const token = range.getClientRects()[0] ?? range.getBoundingClientRect();
  return DOMRect.fromRect({
    x: token.left,
    y: bounds.top,
    width: token.width,
    height: bounds.height,
  });
}

export function SuggestionPopup({
  owner,
  listbox,
  label,
  tokenLength,
  wide,
  options,
  selectedIndex,
  onHighlight,
  empty,
  retry,
}: SuggestionPopupProps) {
  const id = useId();
  const frameRef = use(SuggestionFrameContext);
  const active =
    selectedIndex === null ? undefined : options[selectedIndex]?.id;
  const reference = useMemo(
    () => ({
      contextElement: owner,
      getBoundingClientRect: () =>
        anchorRect(owner, frameRef?.current ?? owner, tokenLength),
    }),
    [owner, frameRef, tokenLength],
  );
  const { layer, placement, isPositioned, update } = useAnchoredLayer({
    anchor: reference,
    placement: "top-start",
    gap: 6,
  });
  const motion = { open: isPositioned, side: layerSide(placement) };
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
      if (target.getAttribute(attribute) === id) {
        target.removeAttribute(attribute);
      }
    };
  }, [owner, listbox, id]);
  useLayoutEffect(() => {
    if (active) {
      owner.setAttribute("aria-activedescendant", active);
    } else {
      owner.removeAttribute("aria-activedescendant");
    }
    return () => {
      if (owner.getAttribute("aria-activedescendant") === active) {
        owner.removeAttribute("aria-activedescendant");
      }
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
      ) {
        return;
      }
      event.preventDefault();
      button.focus({ preventScroll: true });
    };
    owner.addEventListener("keydown", tab);
    return () => owner.removeEventListener("keydown", tab);
  }, [owner, hasOptions, retry]);
  const popup = (
    <div {...layer} data-slot="suggestion-popup">
      <div
        {...(!listbox && {
          id,
          role: hasOptions ? "listbox" : undefined,
          "aria-label": label,
        })}
        {...stylex.props(
          OVERLAY_SURFACE.face,
          optionPopupStyles.surface,
          overlayMotion(motion),
          styles.popup,
          wide && styles.wide,
          type.uiSm,
        )}
      >
        {hasOptions ? (
          <ScrollShadow
            role="presentation"
            size={24}
            {...stylex.props(styles.list)}
          >
            {options.map((option, index) => (
              <ButtonPrimitive
                type="button"
                role="option"
                id={option.id}
                key={option.id}
                aria-selected={selectedIndex === index}
                tabIndex={-1}
                onPointerMove={(event) => {
                  if (
                    event.pointerType !== "touch" &&
                    selectedIndex !== index
                  ) {
                    onHighlight(index);
                  }
                }}
                onClick={option.select}
                {...stylex.props(
                  optionItem({ highlighted: selectedIndex === index }),
                )}
              >
                {option.description ? (
                  <>
                    <span {...stylex.props(styles.name)}>{option.label}</span>
                    <span {...stylex.props(styles.description)}>
                      {option.description}
                    </span>
                  </>
                ) : (
                  option.label
                )}
              </ButtonPrimitive>
            ))}
          </ScrollShadow>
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
