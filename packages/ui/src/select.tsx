import { Field as BaseField } from "@base-ui/react/field";
import { Select as BaseSelect } from "@base-ui/react/select";
import {
  createContext,
  Fragment,
  use,
  useLayoutEffect,
  useMemo,
  useRef,
  type ComponentPropsWithRef,
  type ReactNode,
  type RefObject,
} from "react";
import { clsx } from "clsx";
import { composeClassName } from "./class-name";
import { BASE_FIELD, FieldContext, HeaderContext } from "./field-text";
import { IconChevronDown } from "./icons";
import { usePressFeedback } from "./press-feedback";
import { positionerPlacement, type Placement } from "./overlay-placement";
import {
  useHiddenPopupRelease,
  useHiddenRootRetirement,
} from "./popup-visibility";
import {
  listboxItemVariants,
  type OptionItemVariants,
} from "./option-item.styles";
import { listboxSectionVariants } from "./list-box-section.styles";
import { listboxVariants } from "./list-box.styles";
import { selectVariants, type SelectVariants } from "./select.styles";
import { useFieldVariant } from "./surface-context";

/** An option of a `Select` whose `items` the `ListBox` renders, as React Aria's collections do. */
export interface ListBoxItemData {
  value: unknown;
  label: string;
  disabled?: boolean;
}

interface SelectAnchor {
  trigger: RefObject<HTMLButtonElement | null>;
  /** Whether Base UI last reported the trigger fully clipped while the popup was open. */
  detached: RefObject<boolean>;
  actionsRef: RefObject<BaseSelect.Root.Actions | null>;
}

interface SelectState {
  slots: ReturnType<typeof selectVariants>;
  items?: readonly ListBoxItemData[];
  anchor?: SelectAnchor;
  placeholder?: ReactNode;
}

const SelectContext = createContext<SelectState>({ slots: selectVariants() });

export type SelectProps<
  Value,
  Multiple extends boolean | undefined = false,
> = BaseSelect.Root.Props<Value, Multiple> &
  SelectVariants & {
    className?: string;
    /** Marks the field invalid; Base UI's Field then shows its `FieldError`. */
    invalid?: boolean;
    /** Shown by `Select.Value` while nothing is selected. */
    placeholder?: ReactNode;
  };

function SelectRoot<Value, Multiple extends boolean | undefined = false>({
  children,
  className,
  fullWidth,
  invalid,
  placeholder,
  variant,
  ...props
}: SelectProps<Value, Multiple>) {
  const resolvedVariant = useFieldVariant(variant);
  const slots = useMemo(
    () => selectVariants({ fullWidth, variant: resolvedVariant }),
    [fullWidth, resolvedVariant],
  );
  const items = Array.isArray(props.items)
    ? (props.items as readonly ListBoxItemData[])
    : undefined;
  const retirement = useHiddenRootRetirement(props);
  const trigger = useRef<HTMLButtonElement>(null);
  const detached = useRef(false);
  const { actionsRef } = retirement;
  const state = useMemo(
    () => ({
      slots,
      items,
      placeholder,
      anchor: { trigger, detached, actionsRef },
    }),
    [slots, items, placeholder, actionsRef],
  );
  return (
    <SelectContext value={state}>
      <FieldContext value={BASE_FIELD}>
        <BaseField.Root
          data-slot="select"
          invalid={invalid}
          disabled={props.disabled}
          className={composeClassName(
            (state) => slots.base(state.valid === false),
            className,
          )}
        >
          <BaseSelect.Root {...props} {...retirement}>
            {children}
          </BaseSelect.Root>
        </BaseField.Root>
      </FieldContext>
    </SelectContext>
  );
}

function SelectTrigger({
  className,
  ref,
  ...props
}: ComponentPropsWithRef<typeof BaseSelect.Trigger>) {
  const { slots, anchor } = use(SelectContext);
  return (
    <BaseSelect.Trigger
      data-slot="select-trigger"
      {...props}
      ref={(element: HTMLButtonElement | null) => {
        if (anchor) anchor.trigger.current = element;
        if (typeof ref === "function") return ref(element);
        if (ref) ref.current = element;
      }}
      className={composeClassName(
        (state) =>
          slots.trigger({
            disabled: state.disabled,
            invalid: state.valid === false,
          }),
        className,
      )}
    />
  );
}

function SelectValue({
  className,
  ...props
}: Omit<ComponentPropsWithRef<typeof BaseSelect.Value>, "placeholder">) {
  const { slots, placeholder } = use(SelectContext);
  return (
    <BaseSelect.Value
      data-slot="select-value"
      placeholder={placeholder}
      {...props}
      className={composeClassName(
        (state) => slots.value(state.placeholder),
        className,
      )}
    />
  );
}

function SelectIndicator({
  className,
  children,
  ...props
}: ComponentPropsWithRef<typeof BaseSelect.Icon>) {
  const { slots } = use(SelectContext);
  return (
    <BaseSelect.Icon
      {...props}
      render={(iconProps, state) => (
        <span
          {...iconProps}
          data-slot="select-indicator"
          data-open={state.open ? "" : undefined}
          className={clsx(slots.indicator(state.open), iconProps.className)}
        >
          {children ?? <IconChevronDown data-slot="select-default-indicator" />}
        </span>
      )}
      className={className}
    />
  );
}

type PositionerProps = BaseSelect.Positioner.Props;

export interface SelectPopoverProps extends Omit<
  ComponentPropsWithRef<typeof BaseSelect.Popup>,
  "children" | "finalFocus"
> {
  children: ReactNode;
  placement?: Placement;
  offset?: number;
  collisionPadding?: PositionerProps["collisionPadding"];
}

function SelectPopover({
  children,
  className,
  placement = "bottom",
  offset = 4,
  collisionPadding,
  style,
  ...props
}: SelectPopoverProps) {
  const { slots, anchor } = use(SelectContext);
  const { visible, portalRef } = useHiddenPopupRelease();
  const { side, align } = positionerPlacement(placement);
  return (
    <BaseSelect.Portal ref={portalRef}>
      <BaseSelect.Positioner
        alignItemWithTrigger={false}
        side={side}
        align={align === "center" ? "start" : align}
        sideOffset={offset}
        collisionPadding={collisionPadding}
        style={{ zIndex: "var(--z-index-overlay)" }}
        render={
          anchor &&
          ((positionerProps, state) => (
            <SelectPositioner
              {...positionerProps}
              open={state.open}
              anchorHidden={state.anchorHidden}
              anchor={anchor}
            />
          ))
        }
      >
        <BaseSelect.Popup
          data-slot="select-popover"
          {...props}
          finalFocus={() => {
            if (!visible) return false;
            const trigger = anchor?.trigger.current;
            const doc = trigger?.ownerDocument;
            const active = doc?.activeElement;
            // Focus the user already moved elsewhere survives the close.
            if (
              active &&
              active !== doc.body &&
              active !== trigger &&
              !portalRef.current?.contains(active)
            )
              return false;
            if (!anchor?.detached.current) return true;
            return scrollingOwner(trigger) ?? false;
          }}
          style={{ maxHeight: "var(--available-height)", ...style }}
          className={composeClassName<BaseSelect.Popup.State>(
            slots.popover,
            className,
          )}
        >
          <FieldContext value={null}>{children}</FieldContext>
        </BaseSelect.Popup>
      </BaseSelect.Positioner>
    </BaseSelect.Portal>
  );
}

function SelectPositioner({
  open,
  anchorHidden,
  anchor,
  ...props
}: ComponentPropsWithRef<"div"> & {
  open: boolean;
  anchorHidden: boolean;
  anchor: SelectAnchor;
}) {
  // Base UI's zero-opacity positioning frame still carries the closed pass's clipping data.
  const positioned = props.style?.opacity !== 0;
  useLayoutEffect(() => {
    if (!open || !positioned) return;
    anchor.detached.current = anchorHidden;
    if (anchorHidden) anchor.actionsRef.current?.close();
  }, [open, positioned, anchorHidden, anchor]);
  return (
    <div {...props} hidden={props.hidden || (positioned && anchorHidden)} />
  );
}

// A clipped trigger cannot take focus back without scrolling its viewport, so focus returns to
// the nearest keyboard-reachable scroller that clipped it.
function scrollingOwner(trigger: HTMLElement | null | undefined) {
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

export const Select = Object.assign(SelectRoot, {
  Root: SelectRoot,
  Trigger: SelectTrigger,
  Value: SelectValue,
  Indicator: SelectIndicator,
  Popover: SelectPopover,
});

interface ItemState {
  slots: ReturnType<typeof listboxItemVariants>;
  selected: boolean;
}

const ItemContext = createContext<ItemState | null>(null);

export interface ListBoxProps extends Omit<
  ComponentPropsWithRef<typeof BaseSelect.List>,
  "children"
> {
  /** The items to render; a `Select` passes its own when omitted. */
  items?: readonly ListBoxItemData[];
  children: ReactNode | ((item: ListBoxItemData) => ReactNode);
}

function ListBoxRoot({ className, items, children, ...props }: ListBoxProps) {
  const selectItems = use(SelectContext).items;
  const source = items ?? selectItems ?? [];
  return (
    <BaseSelect.List
      data-slot="list-box"
      {...props}
      className={composeClassName(listboxVariants(), className)}
    >
      {typeof children === "function"
        ? source.map((item, index) => (
            <Fragment key={typeof item.value === "string" ? item.value : index}>
              {children(item)}
            </Fragment>
          ))
        : children}
    </BaseSelect.List>
  );
}

export interface ListBoxItemProps
  extends
    Omit<
      ComponentPropsWithRef<typeof BaseSelect.Item>,
      "id" | "value" | "label"
    >,
    OptionItemVariants {
  /** The value the select commits when this item is chosen. */
  id: unknown;
  /** The text typeahead matches when the item's content is not plain text. */
  textValue?: string;
}

function ListBoxItem({
  children,
  className,
  id,
  textValue,
  variant,
  ...props
}: ListBoxItemProps) {
  const slots = listboxItemVariants({ variant });
  const press = usePressFeedback(props);
  return (
    <BaseSelect.Item
      data-slot="list-box-item"
      value={id}
      label={textValue}
      {...props}
      {...press.events}
      render={(itemProps, state) => (
        <div {...itemProps}>
          <ItemContext value={{ slots, selected: state.selected }}>
            {itemProps.children}
          </ItemContext>
        </div>
      )}
      className={composeClassName(
        (state) => slots.item(state, press.pressed),
        className,
      )}
    >
      {children}
    </BaseSelect.Item>
  );
}

function ListBoxItemIndicator({
  children,
  className,
  ...props
}: Omit<ComponentPropsWithRef<"span">, "children"> & {
  children?: ReactNode | ((state: { isSelected: boolean }) => ReactNode);
}) {
  const item = use(ItemContext);
  const isSelected = item?.selected ?? false;
  return (
    <span
      aria-hidden="true"
      data-slot="list-box-item-indicator"
      data-visible={isSelected || undefined}
      {...props}
      className={clsx(item?.slots.indicator(), className)}
    >
      {typeof children === "function" ? (
        children({ isSelected })
      ) : children ? (
        children
      ) : (
        <svg
          aria-hidden="true"
          data-slot="list-box-item-indicator--checkmark"
          className={(item?.slots ?? listboxItemVariants()).checkmark(
            isSelected,
          )}
          fill="none"
          role="presentation"
          stroke="currentColor"
          strokeDasharray={22}
          strokeDashoffset={isSelected ? 44 : 66}
          strokeLinecap="round"
          strokeLinejoin="round"
          strokeWidth={2}
          viewBox="0 0 17 18"
        >
          <polyline points="1 9 7 14 15 4" />
        </svg>
      )}
    </span>
  );
}

function ListBoxSection({
  className,
  ...props
}: ComponentPropsWithRef<typeof BaseSelect.Group>) {
  return (
    <HeaderContext value={BaseSelect.GroupLabel}>
      <BaseSelect.Group
        data-slot="list-box-section"
        {...props}
        className={composeClassName(listboxSectionVariants(), className)}
      />
    </HeaderContext>
  );
}

/** HeroUI's ListBox as the option list of a `Select.Popover`. */
export const ListBox = Object.assign(ListBoxRoot, {
  Root: ListBoxRoot,
  Item: ListBoxItem,
  ItemIndicator: ListBoxItemIndicator,
  Section: ListBoxSection,
});

export { selectVariants };
