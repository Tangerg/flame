import { Check, ChevronRight } from "@flame/icons/react";
import { Menu as BaseMenu } from "@base-ui/react/menu";
import { ContextMenu as BaseContextMenu } from "@base-ui/react/context-menu";
import {
  Children,
  createContext,
  isValidElement,
  use,
  useMemo,
  useRef,
  useState,
  type ComponentPropsWithRef,
  type ReactElement,
  type ReactNode,
  type RefObject,
} from "react";
import { clsx } from "clsx";
import { composeClassName } from "../class-name";
import { Icon } from "./font-scale";
import { Kbd } from "./kbd";
import { useKeptSelection } from "./kept-selection";
import { usePressFeedback } from "./press-feedback";
import {
  atPointer,
  besideItem,
  besideTrigger,
  type Placement,
} from "./overlay-placement";
import {
  useHiddenPopupRelease,
  useHiddenRootRetirement,
} from "./popup-visibility";
import { dropdownClasses } from "./dropdown.styles";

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

const UNDER_TRIGGER = {
  Positioner: BaseMenu.Positioner,
  position: besideTrigger("bottom start"),
};
const AT_POINTER = {
  Positioner: BaseContextMenu.Positioner,
  position: atPointer,
};
const BESIDE_ITEM = { Positioner: BaseMenu.Positioner, position: besideItem };

/** Where the next popup opens. A context menu's submenus open from their items. */
const PlaceContext = createContext<
  typeof UNDER_TRIGGER | typeof AT_POINTER | typeof BESIDE_ITEM
>(UNDER_TRIGGER);

const SubmenuContext = createContext(false);

/** The chosen item's `onAfterClose`, which leaves the focus to that item. */
type Handoff = { run?: () => void };

const HandoffContext = createContext<RefObject<Handoff | null>>({
  current: null,
});

function useHandoff<Details>(menu: {
  onOpenChange?: ((open: boolean, details: Details) => void) | undefined;
  onOpenChangeComplete?: ((open: boolean) => void) | undefined;
}) {
  const handoff = useRef<Handoff | null>(null);
  return {
    handoff,
    onOpenChange(open: boolean, details: Details) {
      if (open) handoff.current = null;
      menu.onOpenChange?.(open, details);
    },
    onOpenChangeComplete(open: boolean) {
      menu.onOpenChangeComplete?.(open);
      const run = open ? undefined : handoff.current?.run;
      if (!run) return;
      // The menu can still ask where the focus goes after this.
      handoff.current = {};
      run();
    },
  };
}

export type DropdownProps<Payload = unknown> = BaseMenu.Root.Props<Payload>;

function DropdownRoot<Payload = unknown>({
  children,
  ...ownProps
}: DropdownProps<Payload>) {
  const { handoff, ...events } = useHandoff(ownProps);
  const props = { ...ownProps, ...events };
  const retirement = useHiddenRootRetirement(props);
  return (
    <PlaceContext value={UNDER_TRIGGER}>
      <HandoffContext value={handoff}>
        <BaseMenu.Root {...props} {...retirement}>
          {typeof children === "function"
            ? children
            : Children.map(children, (child) =>
                isValidElement(child) &&
                child.type !== DropdownPopover &&
                child.type !== BaseMenu.Trigger ? (
                  <BaseMenu.Trigger
                    render={child as ReactElement<Record<string, unknown>>}
                  />
                ) : (
                  child
                ),
              )}
        </BaseMenu.Root>
      </HandoffContext>
    </PlaceContext>
  );
}

type MenuPlace =
  | { placement?: Placement; at?: undefined }
  | {
      placement?: undefined;
      /** A point of the window to open at, as a context menu does. */
      at: { x: number; y: number };
    };

export type DropdownPopoverProps = Omit<
  ComponentPropsWithRef<typeof BaseMenu.Popup>,
  "children"
> &
  MenuPlace & {
    children: ReactNode;
    /** Is gone at once, for a choice that goes on in the text it came from. */
    instantExit?: boolean;
  };

// Lives as long as the popup, which the popover's root outlives.
function SelectionKeeper() {
  useKeptSelection();
  return null;
}

function DropdownPopover({
  children,
  className,
  placement,
  at,
  instantExit,
  finalFocus,
  ...props
}: DropdownPopoverProps) {
  const { Positioner, position } = use(PlaceContext);
  const handoff = use(HandoffContext);
  const { visible, portalRef } = useHiddenPopupRelease();
  return (
    <BaseMenu.Portal ref={portalRef}>
      <Positioner
        {...(placement ? besideTrigger(placement) : at ? atPointer : position)}
        anchor={
          at && { getBoundingClientRect: () => new DOMRect(at.x, at.y, 0, 0) }
        }
      >
        <BaseMenu.Popup
          data-slot="dropdown-popover"
          {...props}
          finalFocus={(closeType) => {
            if (!visible || handoff.current) return false;
            if (typeof finalFocus === "function") return finalFocus(closeType);
            return typeof finalFocus === "object"
              ? finalFocus.current
              : (finalFocus ?? true);
          }}
          className={composeClassName(
            (state) => dropdownClasses.popover(state, instantExit),
            className,
          )}
        >
          <SelectionKeeper />
          <PlaceContext value={BESIDE_ITEM}>{children}</PlaceContext>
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
        <BaseMenu.RadioGroup<string | null>
          value={[...selection.keys][0] ?? null}
          onValueChange={(key) => {
            if (key !== null) selection.toggle(key);
          }}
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
        {...props}
        className={clsx(dropdownClasses.menu, className)}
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
      className={clsx(dropdownClasses.section, className)}
    />
  );
  const group =
    selectionMode === "single" ? section : <BaseMenu.Group render={section} />;
  return selectionMode ? (
    <Selectable selection={own}>{group}</Selectable>
  ) : (
    group
  );
}

/** Names the section it opens. */
function DropdownHeader({
  className,
  ...props
}: ComponentPropsWithRef<typeof BaseMenu.GroupLabel>) {
  return (
    <BaseMenu.GroupLabel
      {...props}
      className={composeClassName(dropdownClasses.header, className)}
    />
  );
}

function DropdownSeparator({
  className,
  ...props
}: ComponentPropsWithRef<typeof BaseMenu.Separator>) {
  return (
    <BaseMenu.Separator
      {...props}
      className={composeClassName(dropdownClasses.separator, className)}
    />
  );
}

export interface DropdownItemProps extends Omit<
  ComponentPropsWithRef<typeof BaseMenu.Item>,
  "id" | "label"
> {
  variant?: "danger";
  /** The key a selectable menu reports for this item, which marks it once chosen. */
  id?: string;
  /** The text typeahead matches when the item's content is not plain text. */
  textValue?: string;
  /** The keys that do the same without the menu. */
  shortcut?: string;
  /** What takes the focus itself, so it runs once the menu has let it go. */
  onAfterClose?(): void;
}

function DropdownItem({
  children,
  className,
  id,
  onAfterClose,
  onClick,
  onMouseEnter,
  shortcut,
  textValue,
  variant,
  ...props
}: DropdownItemProps) {
  const selection = use(SelectionContext);
  const handoffRef = use(HandoffContext);
  const submenu = use(SubmenuContext);
  const press = usePressFeedback(props);
  const key = submenu || selection.mode === "none" ? undefined : id;
  const selected = key !== undefined && selection.keys.has(key);
  const shared = {
    "data-slot": "menu-item",
    label: textValue,
    ...props,
    ...press.events,
    onClick(event: Parameters<NonNullable<typeof onClick>>[0]) {
      onClick?.(event);
      if (onAfterClose) handoffRef.current = { run: onAfterClose };
    },
    onMouseEnter(event: Parameters<NonNullable<typeof onMouseEnter>>[0]) {
      onMouseEnter?.(event);
      // A menu that moves under a resting pointer keeps the row the keys chose.
      if (!event.movementX && !event.movementY) event.preventBaseUIHandler();
    },
    className: composeClassName(
      (state) => dropdownClasses.item(state, press.pressed, variant),
      className,
    ),
    children: (
      <>
        {children}
        {shortcut && (
          <Kbd
            variant="light"
            aria-hidden="true"
            className={dropdownClasses.shortcut}
          >
            {shortcut}
          </Kbd>
        )}
        {key !== undefined && (
          <Icon glyph={Check} className={dropdownClasses.check(selected)} />
        )}
        {submenu && (
          <Icon glyph={ChevronRight} className={dropdownClasses.submenu} />
        )}
      </>
    ),
  };
  if (submenu) return <BaseMenu.SubmenuTrigger {...shared} />;
  if (key !== undefined && selection.mode === "single") {
    return <BaseMenu.RadioItem value={key} closeOnClick {...shared} />;
  }
  if (key !== undefined) {
    return (
      <BaseMenu.CheckboxItem
        checked={selected}
        onCheckedChange={() => selection.toggle(key)}
        {...shared}
      />
    );
  }
  return <BaseMenu.Item {...shared} />;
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
  Header: DropdownHeader,
  Separator: DropdownSeparator,
  Item: DropdownItem,
  SubmenuTrigger: DropdownSubmenuTrigger,
};

export const Dropdown = Object.assign(DropdownRoot, {
  Root: DropdownRoot,
  /** For a trigger that is not a direct child or that needs a ref. */
  Trigger: BaseMenu.Trigger,
  ...parts,
});

export type ContextMenuProps = BaseContextMenu.Root.Props;

function ContextMenuRoot(ownProps: ContextMenuProps) {
  const { handoff, ...events } = useHandoff(ownProps);
  const props = { ...ownProps, ...events };
  const retirement = useHiddenRootRetirement(props);
  return (
    <PlaceContext value={AT_POINTER}>
      <HandoffContext value={handoff}>
        <BaseContextMenu.Root {...props} {...retirement} />
      </HandoffContext>
    </PlaceContext>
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
        ) {
          event.preventBaseUIHandler();
        }
      }}
      onKeyDownCapture={(event) => {
        onKeyDownCapture?.(event);
        if (event.defaultPrevented || event.key !== "F10" || !event.shiftKey) {
          return;
        }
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
