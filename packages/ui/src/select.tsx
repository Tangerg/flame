import { Check, ChevronDown } from "@flame/icons/react";
import { Select as BaseSelect } from "@base-ui/react/select";
import {
  useCallback,
  useId,
  useLayoutEffect,
  useRef,
  type ComponentPropsWithRef,
  type ReactNode,
  type RefObject,
} from "react";
import { composeClassName } from "./class-name";
import { Icon } from "./font-scale";
import {
  useHiddenPopupRelease,
  useHiddenRootRetirement,
} from "./popup-visibility";
import { usePressFeedback } from "./press-feedback";
import {
  selectListClasses,
  selectVariants,
  type SelectVariants,
} from "./select.styles";
import { useFieldVariant } from "./surface-context";

export interface SelectOption<Value extends string | number> {
  value: Value;
  /** Stands in the trigger once chosen, and is what typing jumps to. */
  label: string;
  /** Says what the choice means, on the lines below its label. */
  description?: ReactNode;
  /** A short fact at the end of the line, such as a count. */
  detail?: ReactNode;
  disabled?: boolean;
}

export interface SelectProps<Value extends string | number>
  extends
    Omit<
      ComponentPropsWithRef<typeof BaseSelect.Trigger>,
      "children" | "nativeButton" | "onChange" | "render" | "type" | "value"
    >,
    SelectVariants {
  options: readonly SelectOption<Value>[];
  /** `null` shows the placeholder. */
  value: Value | null;
  onValueChange(value: NoInfer<Value>): void;
  placeholder?: string;
}

/** One choice from a list that is too long, or too rarely changed, to keep in view. */
export function Select<Value extends string | number>({
  className,
  disabled,
  onValueChange,
  options,
  placeholder,
  ref,
  value,
  variant,
  ...props
}: SelectProps<Value>) {
  const slots = selectVariants({ variant: useFieldVariant(variant) });
  const retirement = useHiddenRootRetirement<
    BaseSelect.Root.Actions,
    BaseSelect.Root.ChangeEventDetails
  >({});
  const trigger = useRef<HTMLButtonElement>(null);
  const attach = useCallback(
    (element: HTMLButtonElement | null) => {
      trigger.current = element;
      if (typeof ref === "function") return ref(element);
      if (ref) ref.current = element;
    },
    [ref],
  );
  return (
    <BaseSelect.Root
      {...retirement}
      disabled={disabled}
      items={options}
      value={value}
      onValueChange={(next) => {
        if (next !== null) onValueChange(next);
      }}
    >
      <BaseSelect.Trigger
        data-slot="select-trigger"
        {...props}
        ref={attach}
        className={composeClassName(
          (state) =>
            slots.trigger({
              disabled: state.disabled,
              invalid: state.valid === false,
            }),
          className,
        )}
        render={(button, state) => (
          // A native `disabled` would drop the focus a choice returns here when
          // the choice itself is what disables the select.
          <button
            {...button}
            disabled={undefined}
            aria-disabled={state.disabled || undefined}
          />
        )}
      >
        <BaseSelect.Value
          placeholder={placeholder}
          className={(state) => slots.value(state.placeholder)}
        />
        <BaseSelect.Icon className={(state) => slots.indicator(state.open)}>
          <Icon glyph={ChevronDown} size="sm" />
        </BaseSelect.Icon>
      </BaseSelect.Trigger>
      <SelectPopup trigger={trigger} actions={retirement.actionsRef}>
        {options.map((option) => (
          <Option key={option.value} {...option} />
        ))}
      </SelectPopup>
    </BaseSelect.Root>
  );
}

function Option({
  value,
  label,
  description,
  detail,
  disabled,
}: SelectOption<string | number>) {
  const id = useId();
  const press = usePressFeedback({});
  const more = [description && `${id}-description`, detail && `${id}-detail`]
    .filter(Boolean)
    .join(" ");
  return (
    <BaseSelect.Item
      data-slot="select-option"
      value={value}
      label={label}
      disabled={disabled}
      aria-labelledby={`${id}-label`}
      aria-describedby={more || undefined}
      {...press.events}
      className={(state) => selectListClasses.option(state, press.pressed)}
      render={(item, state) => (
        <div {...item}>
          <span className={selectListClasses.copy}>
            <span id={`${id}-label`}>{label}</span>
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
            <Check aria-hidden="true" className={selectListClasses.mark} />
          )}
        </div>
      )}
    />
  );
}

interface Anchor {
  trigger: RefObject<HTMLButtonElement | null>;
  actions: RefObject<BaseSelect.Root.Actions | null>;
}

function SelectPopup({
  trigger,
  actions,
  children,
}: Anchor & { children: ReactNode }) {
  const { visible, portalRef } = useHiddenPopupRelease();
  // Whether Base UI last reported the trigger fully clipped while the popup was open.
  const detached = useRef(false);
  return (
    <BaseSelect.Portal ref={portalRef}>
      <BaseSelect.Positioner
        alignItemWithTrigger={false}
        align="start"
        sideOffset={4}
        style={{ zIndex: "var(--z-index-overlay)" }}
        render={(props, state) => (
          <Positioner
            {...props}
            open={state.open}
            anchorHidden={state.anchorHidden}
            detached={detached}
            actions={actions}
          />
        )}
      >
        <BaseSelect.Popup
          data-slot="select-popover"
          finalFocus={() => {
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
            )
              return false;
            if (!detached.current) return true;
            return scrollingOwner(element) ?? false;
          }}
          className={selectListClasses.popup}
        >
          <BaseSelect.List className={selectListClasses.list}>
            {children}
          </BaseSelect.List>
        </BaseSelect.Popup>
      </BaseSelect.Positioner>
    </BaseSelect.Portal>
  );
}

function Positioner({
  open,
  anchorHidden,
  detached,
  actions,
  ...props
}: ComponentPropsWithRef<"div"> &
  Pick<Anchor, "actions"> & {
    open: boolean;
    anchorHidden: boolean;
    detached: RefObject<boolean>;
  }) {
  // Base UI's zero-opacity positioning frame still carries the closed pass's clipping data.
  const positioned = props.style?.opacity !== 0;
  useLayoutEffect(() => {
    if (!open || !positioned) return;
    detached.current = anchorHidden;
    if (anchorHidden) actions.current?.close();
  }, [open, positioned, anchorHidden, detached, actions]);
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
    )
      return owner;
  }
  return null;
}
