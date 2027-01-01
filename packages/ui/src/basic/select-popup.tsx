import { Check } from "@flame/icons/react";
import type { Combobox } from "@base-ui/react/combobox";
import type { Select as BaseSelect } from "@base-ui/react/select";
import {
  useId,
  useLayoutEffect,
  useRef,
  type ComponentPropsWithRef,
  type ReactNode,
  type RefObject,
} from "react";
import { Icon } from "./font-scale";
import { besideTrigger } from "./overlay-placement";
import {
  useHiddenPopupRelease,
  useHiddenRootRetirement,
} from "./popup-visibility";
import { usePressFeedback } from "./press-feedback";
import type { Searchable } from "./search-words";
import { selectListClasses } from "./select.styles";

export interface SelectOption<
  Value extends string | number,
> extends Searchable {
  value: Value;
  /** Stands in the trigger once chosen, and is what typing jumps to. */
  label: string;
  /** Says what the choice means, on the lines below its label. */
  description?: ReactNode;
  /** A short fact at the end of the line, such as a count. */
  detail?: ReactNode;
  /** Shows what the choice looks like, before its label and in the trigger. */
  preview?: ReactNode;
  /** The font family a typeface shows its own name in. */
  fontFamily?: string;
  disabled?: boolean;
}

export interface SelectChoiceProps<Value extends string | number> extends Omit<
  ComponentPropsWithRef<"button">,
  "children" | "onChange" | "type" | "value"
> {
  options: readonly SelectOption<Value>[];
  /** `null` shows the placeholder. */
  value: Value | null;
  onValueChange(value: NoInfer<Value>): void;
  placeholder?: string;
}

/** One line of the list, whichever Base UI part owns the choice. */
export function useSelectOption({
  label,
  content,
  description,
  detail,
  disabled,
  fontFamily,
  preview,
}: SelectOption<string | number> & { content?: ReactNode }) {
  const id = useId();
  const press = usePressFeedback({});
  const more = [description && `${id}-description`, detail && `${id}-detail`]
    .filter(Boolean)
    .join(" ");
  return {
    "data-slot": "select-option",
    disabled,
    "aria-labelledby": `${id}-label`,
    "aria-describedby": more || undefined,
    ...press.events,
    className: (state: BaseSelect.Item.State) =>
      selectListClasses.option(state, press.pressed),
    render: (
      item: ComponentPropsWithRef<"div">,
      state: BaseSelect.Item.State,
    ) => (
      <div {...item}>
        {preview}
        <span className={selectListClasses.copy}>
          <span id={`${id}-label`} style={{ fontFamily }}>
            {content ?? label}
          </span>
          {description && (
            <span
              id={`${id}-description`}
              className={selectListClasses.description}
            >
              {description}
            </span>
          )}
        </span>
        {detail && (
          <span id={`${id}-detail`} className={selectListClasses.detail}>
            {detail}
          </span>
        )}
        {state.selected && (
          <Icon glyph={Check} className={selectListClasses.mark} />
        )}
      </div>
    ),
  };
}

interface PopupState {
  open: boolean;
  anchorHidden: boolean;
}

/** Hangs a list on the control that opens it. */
export function useOptionPopup(
  actions: RefObject<{ close: () => void } | null>,
) {
  const { visible, portalRef } = useHiddenPopupRelease();
  // Whether Base UI last reported the control fully clipped while the popup was open.
  const detached = useRef(false);
  return {
    visible,
    detached,
    portalRef,
    positioner: {
      ...besideTrigger("bottom start"),
      render: (props: ComponentPropsWithRef<"div">, state: PopupState) => (
        <Positioner
          {...props}
          open={state.open}
          anchorHidden={state.anchorHidden}
          detached={detached}
          actions={actions}
        />
      ),
    },
  };
}

type SelectActions = BaseSelect.Root.Actions | Combobox.Root.Actions;
type SelectOpenChange =
  BaseSelect.Root.OpenChangeEventDetails | Combobox.Root.OpenChangeEventDetails;

/** A choice or Escape ends keyboard interaction before the list finishes fading. */
export function useSelectPopup() {
  const trigger = useRef<HTMLButtonElement>(null);
  const root = useHiddenRootRetirement<SelectActions, SelectOpenChange>({
    onOpenChange(open, { reason }) {
      if (open || (reason !== "escape-key" && reason !== "item-press")) return;
      const portal = portalRef.current;
      if (
        visible &&
        !detached.current &&
        portal?.contains(portal.ownerDocument.activeElement)
      ) {
        trigger.current?.focus({ preventScroll: true });
      }
    },
  });
  const { visible, detached, portalRef, positioner } = useOptionPopup(
    root.actionsRef,
  );
  return {
    root,
    trigger,
    portalRef,
    positioner,
    finalFocus() {
      if (!visible) return false;
      const element = trigger.current;
      const doc = element?.ownerDocument;
      const active = doc?.activeElement;
      // Focus the user already moved elsewhere survives the close.
      if (
        active &&
        active !== doc.body &&
        active !== element &&
        !portalRef.current?.contains(active)
      ) {
        return false;
      }
      if (!detached.current) return true;
      return scrollingOwner(element) ?? false;
    },
  };
}

function Positioner({
  open,
  anchorHidden,
  detached: detachedRef,
  actions: actionsRef,
  ...props
}: ComponentPropsWithRef<"div"> &
  PopupState & {
    detached: RefObject<boolean>;
    actions: RefObject<{ close: () => void } | null>;
  }) {
  // Base UI's zero-opacity positioning frame still carries the closed pass's clipping data.
  const positioned = props.style?.opacity !== 0;
  useLayoutEffect(() => {
    if (!open || !positioned) return;
    detachedRef.current = anchorHidden;
    if (anchorHidden) actionsRef.current?.close();
  }, [open, positioned, anchorHidden, detachedRef, actionsRef]);
  return (
    <div {...props} hidden={props.hidden || (positioned && anchorHidden)} />
  );
}

// A clipped trigger cannot take focus back without scrolling its viewport, so focus returns to
// the nearest keyboard-reachable scroller that clipped it.
function scrollingOwner(trigger: HTMLElement | null) {
  for (let owner = trigger?.parentElement; owner; owner = owner.parentElement) {
    const overflow = getComputedStyle(owner).overflowY;
    if (
      owner.tabIndex >= 0 &&
      (overflow === "auto" || overflow === "scroll") &&
      owner.scrollHeight > owner.clientHeight
    ) {
      return owner;
    }
  }
  return null;
}
