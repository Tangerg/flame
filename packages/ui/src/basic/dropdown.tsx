import { Check, ChevronRight } from "@flame/icons/react";
import { Menu as BaseMenu } from "@base-ui/react/menu";
import { ContextMenu as BaseContextMenu } from "@base-ui/react/context-menu";
import type { BaseUIEvent } from "@base-ui/react/types";
import {
  createContext,
  use,
  useId,
  useRef,
  useState,
  type ComponentPropsWithRef,
  type MouseEvent,
  type ReactElement,
  type ReactNode,
  type RefObject,
} from "react";
import { clsx } from "clsx";
import { composeClassName } from "../class-name";
import { overlayMark } from "../overlays";
import { Icon, type IconGlyph } from "./font-scale";
import { Kbd } from "./kbd";
import { useKeptSelection } from "./kept-selection";
import { usePressFeedback } from "./press-feedback";
import {
  overlayFocus,
  type OverlayFocus,
  type OverlayProps,
  type OverlayTriggerProps,
} from "./overlay";
import {
  atPointer,
  besideItem,
  besideTrigger,
  type OverlayPlacement,
} from "./overlay-placement";
import {
  useHiddenPopupRelease,
  useHiddenRootRetirement,
} from "./popup-visibility";
import type { OptionState } from "./option-item.styles";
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

export interface DropdownProps extends OverlayProps {
  disabled?: boolean;
  children: ReactNode;
}

function useMenu({
  open,
  disabled,
  onOpenChange,
  onOpenChangeComplete,
}: Omit<DropdownProps, "children">) {
  const handoff = useRef<Handoff | null>(null);
  const retirement = useHiddenRootRetirement<BaseMenu.Root.Actions>({
    open,
    onOpenChange(next) {
      if (next) handoff.current = null;
      onOpenChange?.(next);
    },
  });
  return {
    handoff,
    root: {
      open,
      disabled,
      ...retirement,
      onOpenChangeComplete(next: boolean) {
        onOpenChangeComplete?.(next);
        const run = next ? undefined : handoff.current?.run;
        if (!run) return;
        // The menu can still ask where the focus goes after this.
        handoff.current = {};
        run();
      },
    },
  };
}

/** `Dropdown.Trigger` holds the control that opens the `Dropdown.Popover`. */
function DropdownRoot({ children, ...props }: DropdownProps) {
  const { handoff, root } = useMenu(props);
  return (
    <PlaceContext value={UNDER_TRIGGER}>
      <HandoffContext value={handoff}>
        <BaseMenu.Root {...root}>{children}</BaseMenu.Root>
      </HandoffContext>
    </PlaceContext>
  );
}

function DropdownTrigger({ children, ...props }: OverlayTriggerProps) {
  return <BaseMenu.Trigger {...props} render={children} />;
}

type MenuPlace =
  | { placement?: OverlayPlacement; at?: undefined }
  | {
      placement?: undefined;
      /** A point of the window to open at, as a context menu does. */
      at: { x: number; y: number };
    };

export type DropdownPopoverProps = Omit<
  ComponentPropsWithRef<"div">,
  "children"
> &
  MenuPlace & {
    children: ReactNode;
    finalFocus?: OverlayFocus;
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
          {...overlayMark("menu")}
          {...props}
          finalFocus={(by) =>
            visible && !handoff.current && overlayFocus(finalFocus, by)
          }
          className={composeClassName(
            (state) => dropdownClasses.popover(state, instantExit),
            className,
          )}
        >
          <SelectionKeeper />
          <PlaceContext value={BESIDE_ITEM}>
            <SubmenuContext value={false}>{children}</SubmenuContext>
          </PlaceContext>
        </BaseMenu.Popup>
      </Positioner>
    </BaseMenu.Portal>
  );
}

/** What is chosen in a menu or in one of its sections. */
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
  const keys = selectedKeys ? new Set(selectedKeys) : uncontrolled;
  return {
    mode: selectionMode,
    keys,
    toggle(key) {
      const next = selectionMode === "single" ? new Set([key]) : new Set(keys);
      if (selectionMode === "multiple" && !next.delete(key)) next.add(key);
      if (!selectedKeys) setUncontrolled(next);
      onSelectionChange?.(next);
    },
  };
}

// The items of a single selection announce and check as radios.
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

// A section without its own selection mode selects through its menu.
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
function DropdownHeader({ children }: { children: ReactNode }) {
  return (
    <BaseMenu.GroupLabel className={dropdownClasses.header}>
      {children}
    </BaseMenu.GroupLabel>
  );
}

function DropdownSeparator() {
  return <BaseMenu.Separator className={dropdownClasses.separator} />;
}

export interface DropdownItemProps extends Omit<
  ComponentPropsWithRef<"div">,
  "id"
> {
  variant?: "danger";
  disabled?: boolean;
  /** Stands before the words. */
  icon?: IconGlyph;
  /** What choosing it means, or why that is not possible. */
  description?: ReactNode;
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
  description,
  icon,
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
  const words = useId();
  const row = { variant, described: !!description, disabled: props.disabled };
  const shared = {
    "data-slot": "menu-item",
    label: textValue,
    ...(description && {
      "aria-labelledby": `${words}-name`,
      "aria-describedby": `${words}-description`,
    }),
    ...props,
    ...press.events,
    onClick(event: MouseEvent<HTMLDivElement>) {
      onClick?.(event);
      if (onAfterClose) handoffRef.current = { run: onAfterClose };
    },
    onMouseEnter(event: BaseUIEvent<MouseEvent<HTMLDivElement>>) {
      onMouseEnter?.(event);
      // A menu that moves under a resting pointer keeps the row the keys chose.
      if (!event.movementX && !event.movementY) event.preventBaseUIHandler();
    },
    className: composeClassName(
      (state: OptionState) => dropdownClasses.item(state, press.pressed, row),
      className,
    ),
    children: (
      <>
        {icon && (
          <span className={dropdownClasses.icon(row)}>
            <Icon glyph={icon} />
          </span>
        )}
        {description ? (
          <span className={dropdownClasses.words}>
            <span id={`${words}-name`} className={dropdownClasses.name(row)}>
              {children}
            </span>
            <span
              id={`${words}-description`}
              className={dropdownClasses.description}
            >
              {description}
            </span>
          </span>
        ) : (
          children
        )}
        {shortcut && (
          <Kbd
            variant="light"
            aria-hidden="true"
            className={dropdownClasses.shortcut(row)}
          >
            {shortcut}
          </Kbd>
        )}
        {key !== undefined && (
          <Icon glyph={Check} className={dropdownClasses.check(selected)} />
        )}
        {submenu && (
          <Icon glyph={ChevronRight} className={dropdownClasses.submenu(row)} />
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

/** Holds the item that opens a submenu and the submenu's `Dropdown.Popover`. */
function DropdownSubmenuTrigger({ children }: { children: ReactNode }) {
  return (
    <SubmenuContext value>
      <BaseMenu.SubmenuRoot>{children}</BaseMenu.SubmenuRoot>
    </SubmenuContext>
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
  Trigger: DropdownTrigger,
  ...parts,
});

export type ContextMenuProps = DropdownProps;

function ContextMenuRoot({ children, ...props }: ContextMenuProps) {
  const { handoff, root } = useMenu(props);
  return (
    <PlaceContext value={AT_POINTER}>
      <HandoffContext value={handoff}>
        <BaseContextMenu.Root {...root}>{children}</BaseContextMenu.Root>
      </HandoffContext>
    </PlaceContext>
  );
}

function ContextMenuTrigger({
  children,
  onOpenForTarget,
  ...props
}: {
  /** Opens the menu with a press of the right button or with Shift+F10. */
  children: ReactElement;
  /** Return false to leave this target's native context menu alone. */
  onOpenForTarget?(target: Element, trigger: HTMLElement): boolean;
}) {
  return (
    <BaseContextMenu.Trigger
      {...props}
      render={children}
      onContextMenu={(event) => {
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

/** The parts of a `Dropdown`, opened at the pointer. */
export const ContextMenu = Object.assign(ContextMenuRoot, {
  Trigger: ContextMenuTrigger,
  ...parts,
});
