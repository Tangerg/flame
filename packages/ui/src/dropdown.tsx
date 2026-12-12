import { Menu as BaseMenu } from "@base-ui/react/menu";
import { ContextMenu as BaseContextMenu } from "@base-ui/react/context-menu";
import {
  Children,
  createContext,
  isValidElement,
  use,
  useMemo,
  useState,
  type ComponentPropsWithRef,
  type ReactElement,
  type ReactNode,
} from "react";
import { clsx } from "clsx";
import { composeClassName } from "./class-name";
import { FieldContext, HeaderContext } from "./field-text";
import { IconChevronRight } from "./icons";
import { usePressFeedback } from "./press-feedback";
import { positionerPlacement, type Placement } from "./overlay-placement";
import {
  useHiddenPopupRelease,
  useHiddenRootRetirement,
} from "./popup-visibility";
import { dropdownVariants } from "./dropdown.styles";
import {
  menuItemVariants,
  type OptionItemVariants,
} from "./option-item.styles";
import { menuSectionVariants } from "./menu-section.styles";

const slots = dropdownVariants();

type SelectionMode = "none" | "single" | "multiple";

interface Selection {
  mode: SelectionMode;
  keys: ReadonlySet<string>;
  toggle(key: string): void;
}

const SelectionContext = createContext<Selection>({
  mode: "none",
  keys: new Set(),
  toggle() {},
});

// A context menu places only its own popup at the pointer; its submenus open from their items.
const PositionerContext = createContext<
  typeof BaseMenu.Positioner | typeof BaseContextMenu.Positioner
>(BaseMenu.Positioner);

const SubmenuContext = createContext(false);

interface ItemState {
  slots: ReturnType<typeof menuItemVariants>;
  selected: boolean;
  hasSubmenu: boolean;
}

const ItemContext = createContext<ItemState | null>(null);

export type DropdownProps<Payload = unknown> = BaseMenu.Root.Props<Payload>;

function DropdownRoot<Payload = unknown>({
  children,
  ...props
}: DropdownProps<Payload>) {
  const retirement = useHiddenRootRetirement(props);
  return (
    <PositionerContext value={BaseMenu.Positioner}>
      <BaseMenu.Root {...props} {...retirement}>
        {typeof children === "function"
          ? children
          : Children.map(children, (child) =>
              isValidElement(child) &&
              child.type !== DropdownPopover &&
              child.type !== DropdownTrigger ? (
                <BaseMenu.Trigger
                  render={child as ReactElement<Record<string, unknown>>}
                />
              ) : (
                child
              ),
            )}
      </BaseMenu.Root>
    </PositionerContext>
  );
}

// Styles a custom trigger; a `Button` placed directly in the root opens the menu as it is.
function DropdownTrigger({
  className,
  ...props
}: ComponentPropsWithRef<typeof BaseMenu.Trigger>) {
  const press = usePressFeedback(props);
  return (
    <BaseMenu.Trigger
      data-slot="dropdown-trigger"
      {...props}
      {...press.events}
      className={composeClassName(
        (state) =>
          slots.trigger(!state.disabled && (state.open || press.pressed)),
        className,
      )}
    />
  );
}

type PositionerProps = BaseMenu.Positioner.Props;

export interface DropdownPopoverProps extends Omit<
  ComponentPropsWithRef<typeof BaseMenu.Popup>,
  "children"
> {
  children: ReactNode;
  placement?: Placement;
  offset?: number;
  crossOffset?: number;
  anchor?: PositionerProps["anchor"];
}

function DropdownPopover({
  children,
  className,
  placement,
  offset,
  crossOffset,
  anchor,
  finalFocus,
  style,
  ...props
}: DropdownPopoverProps) {
  const Positioner = use(PositionerContext);
  const { visible, portalRef } = useHiddenPopupRelease();
  const position = placement ? positionerPlacement(placement) : undefined;
  return (
    <BaseMenu.Portal ref={portalRef}>
      <Positioner
        side={position?.side}
        align={position?.align}
        sideOffset={offset ?? 8}
        alignOffset={crossOffset}
        anchor={anchor}
        style={{ zIndex: "var(--z-index-overlay)" }}
      >
        <BaseMenu.Popup
          data-slot="dropdown-popover"
          {...props}
          finalFocus={visible ? finalFocus : false}
          style={{ maxHeight: "var(--available-height)", ...style }}
          className={composeClassName(slots.popover, className)}
        >
          <PositionerContext value={BaseMenu.Positioner}>
            <FieldContext value={null}>{children}</FieldContext>
          </PositionerContext>
        </BaseMenu.Popup>
      </Positioner>
    </BaseMenu.Portal>
  );
}

/** React Aria's menu selection, which a menu or one of its sections owns. */
interface SelectionProps {
  selectionMode?: SelectionMode;
  selectedKeys?: Iterable<string>;
  defaultSelectedKeys?: Iterable<string>;
  onSelectionChange?(keys: Set<string>): void;
}

function useSelection({
  selectionMode = "none",
  selectedKeys,
  defaultSelectedKeys,
  onSelectionChange,
}: SelectionProps): Selection {
  const [uncontrolled, setUncontrolled] = useState(
    () => new Set(defaultSelectedKeys),
  );
  const keys = useMemo(
    () => (selectedKeys ? new Set(selectedKeys) : uncontrolled),
    [selectedKeys, uncontrolled],
  );
  return useMemo<Selection>(
    () => ({
      mode: selectionMode,
      keys,
      toggle(key) {
        const next =
          selectionMode === "single" ? new Set([key]) : new Set(keys);
        if (selectionMode === "multiple" && !next.delete(key)) next.add(key);
        if (!selectedKeys) setUncontrolled(next);
        onSelectionChange?.(next);
      },
    }),
    [selectionMode, keys, selectedKeys, onSelectionChange],
  );
}

// Single selection is Base UI's radio group, so its items announce and check as radios.
function Selectable({
  selection,
  children,
}: {
  selection: Selection;
  children: ReactElement<Record<string, unknown>>;
}) {
  return (
    <SelectionContext value={selection}>
      {selection.mode === "single" ? (
        <BaseMenu.RadioGroup
          value={[...selection.keys][0] ?? null}
          onValueChange={(key: string) => selection.toggle(key)}
          render={children}
        />
      ) : (
        children
      )}
    </SelectionContext>
  );
}

export interface DropdownMenuProps
  extends Omit<ComponentPropsWithRef<"div">, "defaultValue">, SelectionProps {}

function DropdownMenu({
  className,
  selectionMode,
  selectedKeys,
  defaultSelectedKeys,
  onSelectionChange,
  ...props
}: DropdownMenuProps) {
  const selection = useSelection({
    selectionMode,
    selectedKeys,
    defaultSelectedKeys,
    onSelectionChange,
  });
  return (
    <Selectable selection={selection}>
      <div
        data-slot="dropdown-menu"
        data-selection-mode={
          selection.mode === "none" ? undefined : selection.mode
        }
        {...props}
        className={clsx(slots.menu(), className)}
      />
    </Selectable>
  );
}

export interface DropdownSectionProps
  extends ComponentPropsWithRef<"div">, SelectionProps {}

// A section without its own selection mode selects through its menu, as in React Aria.
function DropdownSection({
  className,
  selectionMode,
  selectedKeys,
  defaultSelectedKeys,
  onSelectionChange,
  ...props
}: DropdownSectionProps) {
  const own = useSelection({
    selectionMode,
    selectedKeys,
    defaultSelectedKeys,
    onSelectionChange,
  });
  const section = (
    <div
      data-slot="menu-section"
      {...props}
      className={clsx(menuSectionVariants(), className)}
    />
  );
  const group =
    selectionMode === "single" ? section : <BaseMenu.Group render={section} />;
  return (
    <HeaderContext value={BaseMenu.GroupLabel}>
      {selectionMode ? <Selectable selection={own}>{group}</Selectable> : group}
    </HeaderContext>
  );
}

export interface DropdownItemProps
  extends
    Omit<ComponentPropsWithRef<typeof BaseMenu.Item>, "id" | "label">,
    OptionItemVariants {
  /** The key a selectable menu reports for this item. */
  id?: string;
  /** The text typeahead matches when the item's content is not plain text. */
  textValue?: string;
}

function DropdownItem({
  children,
  className,
  id,
  textValue,
  variant,
  ...props
}: DropdownItemProps) {
  const selection = use(SelectionContext);
  const submenu = use(SubmenuContext);
  const itemSlots = menuItemVariants({ variant });
  const press = usePressFeedback(props);
  const selected = id !== undefined && selection.keys.has(id);
  const state = useMemo(
    () => ({ slots: itemSlots, selected, hasSubmenu: submenu }),
    [itemSlots, selected, submenu],
  );
  const shared = {
    "data-slot": "menu-item",
    "data-selection-mode":
      selection.mode === "none" ? undefined : selection.mode,
    "data-has-submenu": submenu ? "true" : undefined,
    label: textValue,
    ...props,
    ...press.events,
    className: composeClassName(
      (state) => itemSlots.item(state, press.pressed),
      className,
    ),
    children: <ItemContext value={state}>{children}</ItemContext>,
  };
  if (submenu) return <BaseMenu.SubmenuTrigger {...shared} />;
  if (selection.mode === "single" && id !== undefined)
    return <BaseMenu.RadioItem value={id} closeOnClick {...shared} />;
  if (selection.mode === "multiple" && id !== undefined)
    return (
      <BaseMenu.CheckboxItem
        checked={selected}
        onCheckedChange={() => selection.toggle(id)}
        {...shared}
      />
    );
  return <BaseMenu.Item {...shared} />;
}

export interface DropdownItemIndicatorProps extends Omit<
  ComponentPropsWithRef<"span">,
  "children"
> {
  children?: ReactNode | ((state: { isSelected: boolean }) => ReactNode);
  type?: "checkmark" | "dot";
}

function DropdownItemIndicator({
  children,
  className,
  type = "checkmark",
  ...props
}: DropdownItemIndicatorProps) {
  const item = use(ItemContext);
  const { mode } = use(SelectionContext);
  const multiple = mode === "multiple";
  const isSelected = item?.selected ?? false;
  const content =
    typeof children === "function" ? (
      children({ isSelected })
    ) : children ? (
      children
    ) : type === "dot" ? (
      <svg
        aria-hidden="true"
        data-slot="menu-item-indicator--dot"
        className={(item?.slots ?? menuItemVariants()).dot(
          isSelected,
          multiple,
        )}
        fill="currentColor"
        fillRule="evenodd"
        role="presentation"
        viewBox="0 0 16 16"
        xmlns="http://www.w3.org/2000/svg"
      >
        <path
          clipRule="evenodd"
          d="M8 15A7 7 0 1 0 8 1a7 7 0 0 0 0 14"
          fillRule="evenodd"
        />
      </svg>
    ) : (
      <svg
        aria-hidden="true"
        data-slot="menu-item-indicator--checkmark"
        className={(item?.slots ?? menuItemVariants()).checkmark(
          isSelected,
          multiple,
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
    );
  return (
    <span
      aria-hidden="true"
      data-slot="menu-item-indicator"
      data-type={type}
      data-visible={isSelected || undefined}
      {...props}
      className={clsx(item?.slots.indicator(), className)}
    >
      {content}
    </span>
  );
}

function DropdownSubmenuIndicator({
  children,
  className,
  ...props
}: ComponentPropsWithRef<"span">) {
  const item = use(ItemContext);
  if (!item?.hasSubmenu) return null;
  return (
    <span
      aria-hidden="true"
      data-slot="submenu-indicator"
      {...props}
      className={clsx(item.slots.submenuIndicator(), className)}
    >
      {children ?? <IconChevronRight />}
    </span>
  );
}

/** Pairs the item that opens a submenu with the submenu's `Dropdown.Popover`. */
function DropdownSubmenuTrigger({
  children,
  ...props
}: BaseMenu.SubmenuRoot.Props) {
  return (
    <BaseMenu.SubmenuRoot {...props}>
      {Children.map(children, (child) =>
        isValidElement(child) && child.type === DropdownItem ? (
          <SubmenuContext value>{child}</SubmenuContext>
        ) : (
          child
        ),
      )}
    </BaseMenu.SubmenuRoot>
  );
}

const parts = {
  Popover: DropdownPopover,
  Menu: DropdownMenu,
  Section: DropdownSection,
  Item: DropdownItem,
  ItemIndicator: DropdownItemIndicator,
  SubmenuIndicator: DropdownSubmenuIndicator,
  SubmenuTrigger: DropdownSubmenuTrigger,
};

export const Dropdown = Object.assign(DropdownRoot, {
  Root: DropdownRoot,
  Trigger: DropdownTrigger,
  ...parts,
});

export type ContextMenuProps = BaseContextMenu.Root.Props;

function ContextMenuRoot(props: ContextMenuProps) {
  const retirement = useHiddenRootRetirement(props);
  return (
    <PositionerContext value={BaseContextMenu.Positioner}>
      <BaseContextMenu.Root {...props} {...retirement} />
    </PositionerContext>
  );
}

function ContextMenuTrigger({
  onOpenForTarget,
  onContextMenu,
  onKeyDownCapture,
  ...props
}: ComponentPropsWithRef<typeof BaseContextMenu.Trigger> & {
  /** Return false to leave this target's native context menu alone. */
  onOpenForTarget?: (target: Element, trigger: HTMLElement) => boolean;
}) {
  return (
    <BaseContextMenu.Trigger
      {...props}
      onContextMenu={(event) => {
        onContextMenu?.(event);
        // Portals follow React ancestry, but this menu owns only its trigger's DOM.
        if (
          !(event.target instanceof Element) ||
          !event.currentTarget.contains(event.target) ||
          onOpenForTarget?.(event.target, event.currentTarget) === false
        )
          event.preventBaseUIHandler();
      }}
      onKeyDownCapture={(event) => {
        onKeyDownCapture?.(event);
        if (event.defaultPrevented || event.key !== "F10" || !event.shiftKey)
          return;
        if (!event.currentTarget.contains(event.target as Node)) return;
        event.preventDefault();
        const target = event.target as HTMLElement;
        const box = target.getBoundingClientRect();
        target.dispatchEvent(
          new MouseEvent("contextmenu", {
            bubbles: true,
            cancelable: true,
            clientX: box.left,
            clientY: box.bottom,
          }),
        );
      }}
    />
  );
}

/** HeroUI's Dropdown parts opened from the pointer instead of a trigger button. */
export const ContextMenu = Object.assign(ContextMenuRoot, {
  Root: ContextMenuRoot,
  Trigger: ContextMenuTrigger,
  ...parts,
});
