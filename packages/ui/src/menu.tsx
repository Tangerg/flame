import * as stylex from "@stylexjs/stylex";
import { type StyleXStyles } from "@stylexjs/stylex";
import { type ComponentProps, type ReactNode } from "react";
import { MENU_SURFACE } from "./control-surface";
import {
  useHiddenPopupRelease,
  useHiddenRootRetirement,
} from "./popup-visibility";
import { vocab } from "./vocabulary";
import { clsx } from "clsx";
import { space, surface } from "./tokens.stylex";
import { Icon, type IconGlyph } from "./font-scale";
import { type IconSize } from "./icon-scale";
import { Check } from "@flame/icons/react";
import { ContextMenu as ContextMenuPrimitive } from "@base-ui/react/context-menu";
import { Menu as MenuPrimitive } from "@base-ui/react/menu";
import { FLOATING_LAYER, FLOATING_PANEL } from "./floating-surface";
import { floatingRow, floatingRowStyles, type RowLayout } from "./option-row";
const menuStyles = stylex.create({
  rows: { display: "grid", alignContent: "start", rowGap: space.s0_5 },
  item: { position: "relative" },
  separator: {
    position: "relative",
    marginInline: space.s1,
    marginBlock: space.s1,
    height: "1px",
    backgroundColor: surface.divider,
  },
  content: {
    // A menu opened from a select-like trigger is at least as wide as that trigger.
    minWidth: "max(12rem, var(--anchor-width, 0px))",
    maxWidth: "min(var(--available-width), calc(100dvw - var(--spacing) * 8))",
    maxHeight: "min(380px, var(--available-height))",
    overflow: "hidden auto",
    overscrollBehavior: "contain",
  },
  label: { minWidth: 0, whiteSpace: "normal", overflowWrap: "anywhere" },
  iconItem: { alignContent: "center", alignItems: "start" },
});

const MENU_CONTENT = [
  FLOATING_PANEL,
  MENU_SURFACE.content,
  menuStyles.rows,
  menuStyles.content,
];

const menuItem = (layout: RowLayout = "grid") => [
  menuStyles.item,
  floatingRow(layout, "sm"),
];

type DropdownPositionerProps = ComponentProps<typeof MenuPrimitive.Positioner>;

type DropdownPopupProps = ComponentProps<typeof MenuPrimitive.Popup>;

type ContextPopupProps = ComponentProps<typeof ContextMenuPrimitive.Popup>;

interface FloatingContentProps {
  children: ReactNode;
  className?: string;
  side?: DropdownPositionerProps["side"];
  align?: DropdownPositionerProps["align"];
  sideOffset?: DropdownPositionerProps["sideOffset"];
  alignOffset?: DropdownPositionerProps["alignOffset"];
  anchor?: DropdownPositionerProps["anchor"];
}

type DropdownContentProps = FloatingContentProps &
  Omit<DropdownPopupProps, keyof FloatingContentProps | "className">;

type ContextContentProps = FloatingContentProps &
  Omit<ContextPopupProps, keyof FloatingContentProps | "className">;

type DropdownItemProps = ComponentProps<typeof MenuPrimitive.Item>;

type DropdownSubmenuTriggerProps = ComponentProps<
  typeof MenuPrimitive.SubmenuTrigger
>;

type ContextItemProps = ComponentProps<typeof ContextMenuPrimitive.Item>;

type ContextSubmenuTriggerProps = ComponentProps<
  typeof ContextMenuPrimitive.SubmenuTrigger
>;

interface IconItemContentProps {
  glyph: IconGlyph;
  children: ReactNode;
}

interface ContextIconItemProps
  extends
    Omit<ContextItemProps, "children" | "onClick" | "onSelect">,
    IconItemContentProps {
  onSelect: NonNullable<ContextItemProps["onClick"]>;
  destructive?: boolean;
}

function DropdownContent({
  children,
  className,
  side,
  align,
  sideOffset,
  alignOffset,
  finalFocus,
  anchor,
  ...popupProps
}: DropdownContentProps) {
  const { visible, portalRef } = useHiddenPopupRelease();
  const content = stylex.props(MENU_CONTENT);
  return (
    <MenuPrimitive.Portal ref={portalRef}>
      <MenuPrimitive.Positioner
        anchor={anchor}
        side={side}
        align={align}
        sideOffset={sideOffset}
        alignOffset={alignOffset}
        {...stylex.props(FLOATING_LAYER)}
      >
        <MenuPrimitive.Popup
          {...popupProps}
          finalFocus={visible ? finalFocus : false}
          data-chrome-focus=""
          {...content}
          className={clsx(content.className, className)}
        >
          {children}
        </MenuPrimitive.Popup>
      </MenuPrimitive.Positioner>
    </MenuPrimitive.Portal>
  );
}

function ContextContent({
  children,
  className,
  side,
  align,
  sideOffset,
  alignOffset,
  finalFocus,
  anchor,
  ...popupProps
}: ContextContentProps) {
  const { visible, portalRef } = useHiddenPopupRelease();
  const content = stylex.props(MENU_CONTENT);
  return (
    <ContextMenuPrimitive.Portal ref={portalRef}>
      <ContextMenuPrimitive.Positioner
        anchor={anchor}
        side={side}
        align={align}
        sideOffset={sideOffset}
        alignOffset={alignOffset}
        {...stylex.props(FLOATING_LAYER)}
      >
        <ContextMenuPrimitive.Popup
          {...popupProps}
          finalFocus={visible ? finalFocus : false}
          data-chrome-focus=""
          {...content}
          className={clsx(content.className, className)}
        >
          {children}
        </ContextMenuPrimitive.Popup>
      </ContextMenuPrimitive.Positioner>
    </ContextMenuPrimitive.Portal>
  );
}

function DropdownSeparator({
  className,
  ...props
}: ComponentProps<typeof MenuPrimitive.Separator>) {
  const separator = stylex.props(menuStyles.separator);
  return (
    <MenuPrimitive.Separator
      {...props}
      {...separator}
      className={clsx(separator.className, className)}
    />
  );
}

function ContextSeparator({
  className,
  ...props
}: ComponentProps<typeof ContextMenuPrimitive.Separator>) {
  const separator = stylex.props(menuStyles.separator);
  return (
    <ContextMenuPrimitive.Separator
      {...props}
      {...separator}
      className={clsx(separator.className, className)}
    />
  );
}

type RowRefinement = { layout?: RowLayout; styles?: StyleXStyles };

function DropdownItem({
  layout,
  styles,
  destructive,
  className,
  ...props
}: DropdownItemProps & RowRefinement & { destructive?: boolean }) {
  const item = stylex.props(
    menuItem(layout),
    destructive && floatingRowStyles.destructive,
    styles,
  );
  return (
    <MenuPrimitive.Item
      {...props}
      {...item}
      className={clsx(item.className, className)}
    />
  );
}

function DropdownRadioGroup({
  className,
  ...props
}: ComponentProps<typeof MenuPrimitive.RadioGroup>) {
  const group = stylex.props(menuStyles.rows);
  return (
    <MenuPrimitive.RadioGroup
      {...props}
      {...group}
      className={clsx(group.className, className)}
    />
  );
}

function DropdownRadioItem({
  layout,
  styles,
  className,
  closeOnClick = true,
  ...props
}: ComponentProps<typeof MenuPrimitive.RadioItem> & RowRefinement) {
  const item = stylex.props(menuItem(layout), styles);
  return (
    <MenuPrimitive.RadioItem
      {...props}
      closeOnClick={closeOnClick}
      {...item}
      className={clsx(item.className, className)}
    />
  );
}

function DropdownSubmenuTrigger({
  layout,
  className,
  ...props
}: DropdownSubmenuTriggerProps & { layout?: RowLayout }) {
  const item = stylex.props(menuItem(layout));
  return (
    <MenuPrimitive.SubmenuTrigger
      {...props}
      {...item}
      className={clsx(item.className, className)}
    />
  );
}

function ContextItem({
  layout,
  styles,
  destructive,
  className,
  ...props
}: ContextItemProps & RowRefinement & { destructive?: boolean }) {
  const item = stylex.props(
    menuItem(layout),
    destructive && floatingRowStyles.destructive,
    styles,
  );
  return (
    <ContextMenuPrimitive.Item
      {...props}
      {...item}
      className={clsx(item.className, className)}
    />
  );
}

function ContextSubmenuTrigger({
  layout,
  className,
  ...props
}: ContextSubmenuTriggerProps & { layout?: RowLayout }) {
  const item = stylex.props(menuItem(layout));
  return (
    <ContextMenuPrimitive.SubmenuTrigger
      {...props}
      {...item}
      className={clsx(item.className, className)}
    />
  );
}

function IconItemContent({ glyph, children }: IconItemContentProps) {
  return (
    <>
      <span {...stylex.props(vocab.firstLine)}>
        <Icon glyph={glyph} size="md" />
      </span>
      <span {...stylex.props(menuStyles.label)}>{children}</span>
    </>
  );
}

function DropdownIconItem({
  glyph,
  children,
  ...props
}: Omit<DropdownItemProps, "children"> &
  IconItemContentProps & { destructive?: boolean }) {
  return (
    <DropdownItem {...props} layout="glyph" styles={menuStyles.iconItem}>
      <IconItemContent glyph={glyph}>{children}</IconItemContent>
    </DropdownItem>
  );
}

function ContextIconItem({
  glyph,
  onSelect,
  destructive,
  children,
  className,
  ...props
}: ContextIconItemProps) {
  return (
    <ContextItem
      {...props}
      layout="glyph"
      styles={menuStyles.iconItem}
      destructive={destructive}
      onClick={onSelect}
      className={className}
    >
      <IconItemContent glyph={glyph}>{children}</IconItemContent>
    </ContextItem>
  );
}

function DropdownRadioCheck({ size = "xs" }: { size?: IconSize }) {
  return (
    <MenuPrimitive.RadioItemIndicator>
      <Icon
        glyph={Check}
        size={size}
        className={stylex.props(vocab.accent).className}
      />
    </MenuPrimitive.RadioItemIndicator>
  );
}

function DropdownRoot<Payload = unknown>(
  props: MenuPrimitive.Root.Props<Payload>,
) {
  const retirement = useHiddenRootRetirement(props);
  return <MenuPrimitive.Root {...props} {...retirement} />;
}

export const DropdownMenu = {
  Root: DropdownRoot,
  Trigger: MenuPrimitive.Trigger,
  Content: DropdownContent,
  Item: DropdownItem,
  IconItem: DropdownIconItem,
  RadioGroup: DropdownRadioGroup,
  RadioItem: DropdownRadioItem,
  RadioItemIndicator: MenuPrimitive.RadioItemIndicator,
  RadioCheck: DropdownRadioCheck,
  Separator: DropdownSeparator,
  SubmenuRoot: MenuPrimitive.SubmenuRoot,
  SubmenuTrigger: DropdownSubmenuTrigger,
} as const;

function ContextTrigger({
  onContextMenu,
  onKeyDownCapture,
  ...props
}: ComponentProps<typeof ContextMenuPrimitive.Trigger>) {
  return (
    <ContextMenuPrimitive.Trigger
      {...props}
      onContextMenu={(event) => {
        onContextMenu?.(event);
        // Portals follow React ancestry, but this menu owns only its trigger's DOM.
        if (!event.currentTarget.contains(event.target as Node))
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

function ContextRoot(props: ContextMenuPrimitive.Root.Props) {
  const retirement = useHiddenRootRetirement(props);
  return <ContextMenuPrimitive.Root {...props} {...retirement} />;
}

export const ContextMenu = {
  Root: ContextRoot,
  Trigger: ContextTrigger,
  Content: ContextContent,
  Item: ContextItem,
  IconItem: ContextIconItem,
  Separator: ContextSeparator,
  SubmenuRoot: ContextMenuPrimitive.SubmenuRoot,
  SubmenuTrigger: ContextSubmenuTrigger,
} as const;
