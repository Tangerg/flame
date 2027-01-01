import * as stylex from "@stylexjs/stylex";
import { useId, useLayoutEffect, useRef, type ReactNode } from "react";
import { createPortal } from "react-dom";
import { layerSide, useAnchoredLayer } from "../basic/anchored-layer";
import { Button } from "../basic/button";
import { ButtonPrimitive } from "../basic/button-primitive";
import { optionItem } from "../basic/option-item.styles";
import { optionPopupStyles, overlayMotion } from "../basic/overlay.styles";
import { popup } from "../basic/popup.stylex";
import { ScrollShadow } from "../basic/scroll-shadow";
import { isImeKey } from "../keyboard";
import { overlayMark } from "../overlays";
import { OVERLAY_SURFACE } from "../control-surface";
import { color, layout, space, type } from "../tokens.stylex";
import { closestDraftBox } from "./draft-box";

const styles = stylex.create({
  popup: {
    boxSizing: "border-box",
    width: popup.triggerWidth,
    minWidth: `min(14rem, ${popup.width})`,
    maxWidth: popup.width,
    maxHeight: `min(20rem, ${popup.height})`,
  },
  list: {
    minHeight: 0,
    padding: layout.menuInset,
    overscrollBehavior: "contain",
  },
  // Names take as much as the longest needs, so the descriptions begin in one line.
  columns: {
    display: "grid",
    gridTemplateColumns: "fit-content(40%) minmax(0, 1fr)",
    columnGap: space.s4,
  },
  described: {
    display: "grid",
    gridColumn: "1 / -1",
    gridTemplateColumns: "subgrid",
    columnGap: "inherit",
  },
  name: {
    minWidth: "6rem",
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
  options: readonly SuggestionOption[];
  selectedIndex: number | null;
  onHighlight(index: number): void;
  empty?: ReactNode;
  retry?: { label: string; run(): void };
}

export function SuggestionPopup({
  owner,
  listbox,
  label,
  options,
  selectedIndex,
  onHighlight,
  empty,
  retry,
}: SuggestionPopupProps) {
  const id = useId();
  const active =
    selectedIndex === null ? undefined : options[selectedIndex]?.id;
  const { layer, placement, isPositioned } = useAnchoredLayer({
    anchor: closestDraftBox(owner) ?? owner,
    placement: "top-start",
    gap: 6,
  });
  const motion = { open: isPositioned, side: layerSide(placement) };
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
  const isDescribed = options.some(({ description }) => description);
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
  const floating = (
    <div {...layer} {...overlayMark("menu")} data-slot="suggestion-popup">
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
          type.uiSm,
        )}
      >
        {hasOptions ? (
          <ScrollShadow
            role="presentation"
            size={24}
            {...stylex.props(styles.list, isDescribed && styles.columns)}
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
                  isDescribed && styles.described,
                )}
              >
                {isDescribed ? (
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
  if (!listbox) return createPortal(floating, body);
  return createPortal(
    <>
      <span id={id} hidden>
        {label}
      </span>
      {hasOptions ? floating : createPortal(floating, body)}
    </>,
    listbox,
  );
}
