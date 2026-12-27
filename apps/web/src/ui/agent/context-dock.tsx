import {
  Accessibility,
  Feedback,
  PointerActivationConstraints,
  PreventSelection,
  type Transition,
} from "@dnd-kit/dom";
import { RestrictToElement } from "@dnd-kit/dom/modifiers";
import {
  DragDropProvider,
  KeyboardSensor,
  PointerSensor,
  useDragDropMonitor,
  useDragOperation,
  type DragOverEvent,
} from "@dnd-kit/react";
import { Separator as ResizeHandle } from "react-resizable-panels";
import { isSortableOperation, useSortable } from "@dnd-kit/react/sortable";
import { iconGlyph } from "@/ui/icons/index";
import * as stylex from "@stylexjs/stylex";
import {
  useLayoutEffect,
  useRef,
  useState,
  type ComponentProps,
  type ReactNode,
  type Ref,
  type RefObject,
} from "react";
import { clsx } from "clsx";
import { color, font, motion, space, surface, type, weight } from "@flame/ui/tokens.stylex";
import { Tabs, ContextMenu, Icon, Label, Separator, Tooltip, Button } from "@flame/ui";
import { handoffFocus, isImeKey, vocab, useContentVisible } from "@flame/ui";
import { reveal } from "@/ui/atoms/reveal";
import { FilePath } from "@/ui/atoms/file-path";
import {
  activeDockTab,
  type AgentDockTab,
  DockTabStrip,
  revealActiveDockTab,
} from "@/ui/agent/dock-tab-strip";
import { retainDraftFocus } from "@/ui/agent/composer-surface";
import { useAppearanceProjection, useMotionScale } from "@/lib/appearance";

const dockSortSensors = [
  PointerSensor.configure({
    activatorElements: ({ element }) => [element],
    // The label is a button. Its sibling close action must never start a drag.
    preventActivation: ({ target }) =>
      !(target instanceof Element && target.closest('[role="tab"]')),
    activationConstraints(event, source) {
      if (event.pointerType === "mouse")
        return [new PointerActivationConstraints.Distance({ value: 5 })];
      const defaults = PointerSensor.defaults.activationConstraints;
      return typeof defaults === "function" ? defaults(event, source) : defaults;
    },
  }),
  KeyboardSensor,
];

const dockSortBounds = [
  RestrictToElement.configure({
    element: ({ source, activatorEvent }) =>
      activatorEvent instanceof PointerEvent
        ? (source?.element?.closest(".agent-dock-tabs") ?? null)
        : null,
  }),
];

function SortableTabRow({
  tab,
  index,
  disabled,
  dragging,
  transition,
  reorderLabel,
  reorderInstructions,
  onClose,
}: {
  tab: AgentDockTab;
  index: number;
  disabled: boolean;
  dragging: boolean;
  transition: Transition | null;
  reorderLabel: string;
  reorderInstructions?: string;
  onClose(source: HTMLElement): void;
}) {
  const { ref, handleRef, isDragging, isDragSource } = useSortable({
    id: tab.id,
    index,
    disabled,
    transition,
  });
  const showHandle = tab.active && !disabled;
  return (
    <div
      ref={ref}
      role="presentation"
      data-active={tab.active ? "" : undefined}
      data-dock-tab-row={tab.id}
      data-dragging={isDragSource ? "" : undefined}
      onMouseDownCapture={(event) => {
        if (event.button === 1) event.preventDefault();
      }}
      onAuxClick={(event) => {
        if (event.button === 1) {
          event.preventDefault();
          onClose(event.currentTarget);
        }
      }}
      {...stylex.props(
        reveal.host,
        styles.tab,
        tab.fileLabel && styles.fileTab,
        Boolean(tab.fileLabel?.directory) && styles.qualifiedTab,
        tab.fileLabel?.pinned && styles.pinnedTab,
      )}
    >
      <DockTab tab={tab} dragging={dragging} onClose={onClose} />
      <Tooltip>
        <Button
          ref={handleRef}
          data-dock-sort-handle=""
          aria-label={reorderLabel}
          aria-description={reorderInstructions}
          aria-pressed={isDragging}
          tabIndex={showHandle ? 0 : -1}
          variant="ghost"
          isIconOnly
          {...stylex.props(
            showHandle ? [styles.tabAction, styles.sortHandle] : styles.hiddenSortHandle,
          )}
          size="sm"
        >
          <Icon glyph={iconGlyph("grip-horizontal")} size={"xs"} />
        </Button>
        <Tooltip.Content>{reorderLabel}</Tooltip.Content>
      </Tooltip>
      <Tooltip>
        <Button
          data-reveal="hover"
          aria-label={tab.closeLabel}
          tabIndex={-1}
          onMouseDown={retainDraftFocus}
          onClick={(event) => onClose(event.currentTarget)}
          variant="ghost"
          isIconOnly
          {...stylex.props(styles.tabAction, styles.tabClose, reveal.pointerAffordance)}
          size="sm"
        >
          <Icon glyph={iconGlyph("x")} size={"xs"} />
        </Button>
        <Tooltip.Content>{tab.closeLabel}</Tooltip.Content>
      </Tooltip>
    </div>
  );
}

interface AgentDockTabsProps {
  tabs: AgentDockTab[];
  ariaLabel: string;
  overflowMenu: ReactNode;
  resumeDraft(): boolean;
  fallbackFocus?: () => HTMLElement | null;
  reorder?: {
    onMove: (id: string, toIndex: number) => string | null;
    handleLabel: (title: string) => string;
    instructions: string;
    liftedLabel: (title: string) => string;
    unchangedLabel: (title: string) => string;
    moveLeftLabel: string;
    moveRightLabel: string;
  };
}

export function AgentDockSeparator({ label }: { label: string }) {
  return <ResizeHandle aria-label={label} className="agent-pane-resizer" />;
}

const styles = stylex.create({
  row: {
    display: "flex",
    minHeight: 0,
    flex: 1,
    // The workbench reads the resolved inter-pane gap even when the split is closed.
    columnGap: "var(--island-inset, 0px)",
  },
  tab: {
    "--dock-tab-action-inset": "calc((var(--dock-tab-height) - var(--control-height-xs)) / 2)",
    "--dock-tab-measure": "6",
    "--dock-tab-pin": "0px",
    position: "relative",
    display: "flex",
    height: "var(--dock-tab-height)",
    // Long names give way before the strip scrolls. A short name keeps its own width.
    flexBasis:
      "min(100%, var(--dock-tab-inset) * 2 + var(--icon-sm) + var(--spacing) + var(--dock-tab-measure) * var(--fs-ui-sm) + var(--dock-tab-pin))",
    flexGrow: 1,
    flexShrink: 0,
    minWidth: 0,
    maxWidth: "max-content",
    alignItems: "center",
    borderRadius: "var(--dock-tab-radius)",
    outline: { ":has(> [role=tab]:focus-visible)": "var(--focus-ring)" },
    outlineOffset: "var(--focus-inset-offset)",
    color: {
      default: color.muted,
      "@media (hover: hover)": { ":hover": color.foreground },
      ":focus-within": color.foreground,
      ":is([data-active])": color.foreground,
    },
    backgroundColor: {
      default: null,
      "@media (hover: hover)": { ":not([data-active], [data-dragging]):hover": surface.hover },
      ":is([data-dragging])": surface.floating,
    },
    boxShadow: { ":is([data-dragging])": "var(--surface-shadow)" },
    transitionProperty: { default: "background-color, color", ":is([data-dragging])": "none" },
    transitionDuration: motion.color,
    transitionTimingFunction: motion.easeState,
  },
  fileTab: { "--dock-tab-measure": "8" },
  qualifiedTab: { "--dock-tab-measure": "10" },
  pinnedTab: { "--dock-tab-pin": "calc(var(--icon-xs) + var(--spacing))" },
  indicator: {
    position: "absolute",
    insetInlineStart: 0,
    top: 0,
    width: "100%",
    height: "100%",
    borderRadius: "inherit",
    backgroundColor: "var(--dock-tab-active-surface)",
    zIndex: -1,
    pointerEvents: "none",
    transitionProperty: "translate, width",
    transitionDuration: motion.med,
    transitionTimingFunction: motion.easeOut,
  },
  label: {
    display: "inline-flex",
    height: "100%",
    minWidth: 0,
    maxWidth: "calc(var(--spacing) * 44)",
    alignItems: "center",
    gap: space.s1,
    borderRadius: "inherit",
    borderWidth: 0,
    backgroundColor: "transparent",
    paddingBlock: 0,
    paddingInlineStart: "var(--dock-tab-inset)",
    paddingInlineEnd: { default: 0, "@media (hover: hover)": "var(--dock-tab-inset)" },
    fontWeight: weight.medium,
    color: "inherit",
  },
  qualifiedFile: { maxWidth: "calc(var(--spacing) * 60)" },
  // On same-name files the directory is the only part that tells the tabs apart.
  fileDirectory: { flexShrink: 0, maxWidth: "42%", color: color.muted, fontWeight: weight.regular },
  tabAction: {
    "--control-height-sm": "var(--control-height-xs)",
    flexShrink: 0,
    borderRadius: "max(0px, calc(var(--dock-tab-radius) - var(--dock-tab-action-inset)))",
    "corner-shape": "inherit",
  },
  // The keyboard grip uses the close button's slot so selection never resizes a tab.
  sortHandle: {
    position: "absolute",
    insetBlockStart: "var(--dock-tab-action-inset)",
    insetInlineStart: { default: "auto", "@media (hover: hover)": "var(--dock-tab-action-inset)" },
    insetInlineEnd: { default: "var(--dock-tab-action-inset)", "@media (hover: hover)": "auto" },
    cursor: "grab",
    boxShadow: { ":focus-visible": "none" },
    outline: { ":focus-visible": "var(--focus-ring)" },
    outlineOffset: "var(--focus-inset-offset)",
    opacity: { default: 0, ":focus": 1 },
    pointerEvents: { default: "none", ":focus": "auto" },
  },
  hiddenSortHandle: { display: "none" },
  tabClose: {
    position: { default: null, "@media (hover: hover)": "absolute" },
    insetInlineStart: { default: null, "@media (hover: hover)": "var(--dock-tab-action-inset)" },
    marginInlineEnd: { default: "var(--dock-tab-action-inset)", "@media (hover: hover)": 0 },
    color: color.muted,
  },
  badge: { flexShrink: 0, fontFamily: font.mono, lineHeight: 1, color: color.foregroundFaint },
  list: {
    position: "relative",
    userSelect: "none",
    display: "flex",
    alignItems: "center",
    gap: space.s0_5,
    width: "100%",
    isolation: "isolate",
  },
});

export function AgentContextDock({
  children,
  className,
  value,
  onValueChange,
  ...props
}: ComponentProps<"aside"> & {
  value: string | null;
  onValueChange?: (value: string | null) => void;
}) {
  return (
    <Tabs.Root
      unstyled
      value={value}
      onValueChange={onValueChange}
      render={<aside {...props} className={clsx("agent-context-dock", className)} />}
    >
      {children}
    </Tabs.Root>
  );
}

export function AgentDockPanel({
  value,
  presentation,
  children,
  ...props
}: Omit<ComponentProps<"div">, "role" | "hidden" | "inert"> & {
  value: string;
  presentation: "dock" | "main" | "companion";
}) {
  return (
    <Tabs.Panel
      {...props}
      value={value}
      keepMounted
      // The host retains inactive layout so WebKit preserves native scroll positions.
      hidden={false}
      role={presentation === "dock" ? "tabpanel" : "region"}
      {...(presentation === "companion" ? { inert: false } : {})}
    >
      <Tooltip.Provider>{children}</Tooltip.Provider>
    </Tabs.Panel>
  );
}

function DockTab({
  tab,
  onClose,
  dragging,
}: {
  tab: AgentDockTab;
  onClose(source: HTMLElement): void;
  dragging: boolean;
}) {
  const { fileLabel } = tab;
  const qualified = Boolean(fileLabel?.directory);
  const label = useRef<HTMLSpanElement>(null);
  return (
    <Tooltip
      disabled={dragging}
      delay={500}
      canOpen={() => {
        const node = label.current;
        return !!fileLabel || (node !== null && node.scrollWidth > node.clientWidth);
      }}
    >
      <ContextMenu.Trigger
        render={
          <Tabs.Tab
            value={tab.id}
            aria-label={fileLabel ? tab.title : undefined}
            aria-description={tab.description}
            data-chrome-focus=""
            onMouseDown={retainDraftFocus}
            onFocus={(event) => {
              // A pointer press may turn into a drag. Only a completed click should switch views.
              if (event.currentTarget.matches(":active")) event.preventBaseUIHandler();
            }}
            onClick={({ currentTarget }) => {
              if (tab.active) revealActiveDockTab(currentTarget);
            }}
            onKeyDown={(event) => {
              if (event.key !== "Delete" && event.key !== "Backspace") return;
              if (event.defaultPrevented || isImeKey(event.nativeEvent)) return;
              event.preventDefault();
              onClose(event.currentTarget);
            }}
            {...stylex.props(styles.label, type.uiSm, qualified && styles.qualifiedFile)}
          >
            <Tabs.Indicator {...stylex.props(styles.indicator)} />
            <Icon data-dock-tab-icon="" glyph={iconGlyph(tab.icon ?? "panel-r")} size="sm" />
            <span ref={label} {...stylex.props(vocab.truncate)}>
              {fileLabel?.name ?? tab.title}
            </span>
            {fileLabel?.directory && (
              <bdi dir="ltr" {...stylex.props(styles.fileDirectory, vocab.truncate)}>
                {fileLabel.directory}
              </bdi>
            )}
            {fileLabel?.pinned && (
              <Icon glyph={iconGlyph("pin")} size="xs" {...stylex.props(vocab.muted)} />
            )}
            {tab.badge != null && (
              <span {...stylex.props(styles.badge, type.ui2xs)}>{tab.badge}</span>
            )}
          </Tabs.Tab>
        }
      />
      <Tooltip.Content placement="bottom" offset={6}>
        {fileLabel ? <FilePath path={fileLabel.path} wrap /> : tab.title}
      </Tooltip.Content>
    </Tooltip>
  );
}

export function AgentDockRow({
  open,
  presentation,
  ref,
  children,
}: {
  open: boolean;
  presentation: "dock" | "main";
  ref?: Ref<HTMLDivElement>;
  children: ReactNode;
}) {
  return (
    <div
      ref={ref}
      className={clsx("agent-dock-row", stylex.props(styles.row).className)}
      data-dock={open ? "open" : "collapsed"}
      data-presentation={presentation}
    >
      {/* The tab strip and the window controls share one toolbar across the split. */}
      <Tooltip.Provider>{children}</Tooltip.Provider>
    </div>
  );
}

function dockMenuFocusOwner(menu: HTMLElement): HTMLElement | null {
  const document = menu.ownerDocument;
  const focused = document.activeElement;
  if (focused === document.body) return document.body;
  if (focused === document.documentElement) return document.documentElement;
  return menu.contains(focused) ? menu : null;
}

function restoreDockReorderFocus(strip: HTMLElement | null, operation: DragOverEvent["operation"]) {
  const handle = operation.source?.handle;
  if (
    !strip ||
    !(handle instanceof HTMLElement) ||
    !(operation.activatorEvent instanceof KeyboardEvent)
  ) {
    return;
  }
  const document = strip.ownerDocument;
  // The drag library can reinsert its focused element after the event callback.
  document.defaultView?.requestAnimationFrame(() => {
    const focused = document.activeElement;
    if (
      focused instanceof HTMLElement &&
      document.hasFocus() &&
      strip.contains(handle) &&
      (focused === document.body || focused === document.documentElement)
    ) {
      handoffFocus(focused, handle);
    }
  });
}

function DockTabList({
  label,
  viewport,
  children,
}: {
  label: string;
  viewport: RefObject<HTMLDivElement | null>;
  children(dragging: boolean): ReactNode;
}) {
  const { source } = useDragOperation();
  const origin = useRef<number | undefined>(undefined);
  useDragDropMonitor({
    onDragStart() {
      origin.current = viewport.current?.scrollLeft;
    },
    onDragEnd({ canceled }) {
      if (!canceled) origin.current = undefined;
    },
  });
  useLayoutEffect(() => {
    // The last auto-scroll and the removal of the placeholder both happen after dragend.
    if (source || !viewport.current || origin.current === undefined) return;
    viewport.current.scrollLeft = origin.current;
    origin.current = undefined;
  }, [source, viewport]);
  return (
    <Tabs.List aria-label={label} {...stylex.props(styles.list)} activateOnFocus>
      {children(Boolean(source))}
    </Tabs.List>
  );
}

export function AgentDockTabs({
  tabs,
  ariaLabel,
  overflowMenu,
  resumeDraft,
  fallbackFocus,
  reorder,
}: AgentDockTabsProps) {
  const rootRef = useRef<HTMLDivElement>(null);
  const cancelMenuReturn = useRef<(() => void) | null>(null);
  const scale = useMotionScale();
  const { fastMs, easeOut } = useAppearanceProjection().read().motion;
  const transition = scale
    ? { duration: fastMs * scale, easing: `cubic-bezier(${easeOut.join(",")})` }
    : null;
  const [announcement, setAnnouncement] = useState("");
  const visible = useContentVisible();
  const active = useRef(false);
  useLayoutEffect(() => {
    active.current = visible;
    return () => {
      active.current = false;
      cancelMenuReturn.current?.();
      cancelMenuReturn.current = null;
    };
  }, [visible]);
  const move = (id: string, index: number) => {
    if (!active.current || !reorder || !tabs.some((tab) => tab.id === id)) return false;
    const message = reorder.onMove(id, index);
    if (message === null) return false;
    setAnnouncement(message);
    return true;
  };
  const close = (tab: AgentDockTab, source: HTMLElement) => {
    // Focusing a sibling activates it. Let navigation choose the survivor before restoring focus.
    handoffFocus(source, rootRef.current);
    tab.onClose();
  };
  const menuReturnFocus = () => {
    const root = rootRef.current;
    if (!active.current || !root || cancelMenuReturn.current) return false;
    const doc = root.ownerDocument;
    const focused = doc.activeElement;
    if (focused !== doc.body && !focused?.closest("[data-dock-tab-menu]")) return false;
    if (resumeDraft()) return false;
    return activeDockTab(root) ?? false;
  };
  const closeFromMenu = (source: HTMLElement, action: () => void) => {
    const menu = source.closest<HTMLElement>("[data-dock-tab-menu]");
    const root = rootRef.current;
    const view = menu?.ownerDocument.defaultView;
    cancelMenuReturn.current?.();
    cancelMenuReturn.current = null;
    if (active.current && root && menu && view && dockMenuFocusOwner(menu)) {
      // The modal hides surviving controls until Base UI releases its accessibility boundary.
      const frame = view.requestAnimationFrame(() => {
        cancelMenuReturn.current = null;
        if (rootRef.current !== root || (menu.isConnected && menu.hasAttribute("data-open")))
          return;
        const owner = dockMenuFocusOwner(menu);
        if (owner && !resumeDraft())
          handoffFocus(owner, activeDockTab(root) ?? fallbackFocus?.() ?? root);
      });
      cancelMenuReturn.current = () => view.cancelAnimationFrame(frame);
    }
    action();
  };
  return (
    <DockTabStrip viewport={rootRef} tabs={tabs} overflowMenu={overflowMenu}>
      <span role="status" aria-live="polite" className="sr-only">
        {announcement}
      </span>
      <DragDropProvider
        key={visible ? "active" : "hidden"}
        sensors={dockSortSensors}
        modifiers={dockSortBounds}
        // The strip owns its announcements and text selection. Never clear the editor's selection.
        plugins={(defaults) =>
          defaults
            .filter((plugin) => plugin !== Accessibility && plugin !== PreventSelection)
            .map((plugin) =>
              plugin === Feedback
                ? Feedback.configure({ dropAnimation: transition, keyboardTransition: transition })
                : plugin,
            )
        }
        onDragStart={({ operation }) => {
          const tab = tabs.find(({ id }) => id === operation.source?.id);
          if (tab && reorder) setAnnouncement(reorder.liftedLabel(tab.title));
        }}
        onDragOver={({ operation }) => restoreDockReorderFocus(rootRef.current, operation)}
        onDragEnd={(event) => {
          restoreDockReorderFocus(rootRef.current, event.operation);
          if (!active.current || !reorder || !isSortableOperation(event.operation)) return;
          const { source, target } = event.operation;
          if (!source) return;
          const tab = tabs.find(({ id }) => id === source.id);
          if (tab && (event.canceled || !target || !move(tab.id, source.index)))
            setAnnouncement(reorder.unchangedLabel(tab.title));
        }}
      >
        <DockTabList label={ariaLabel} viewport={rootRef}>
          {(dragging) =>
            tabs.map((tab, index) => (
              <ContextMenu key={tab.id}>
                <SortableTabRow
                  tab={tab}
                  index={index}
                  disabled={!visible || !reorder || tabs.length < 2}
                  dragging={dragging}
                  transition={transition}
                  reorderLabel={reorder?.handleLabel(tab.title) ?? tab.title}
                  reorderInstructions={reorder?.instructions}
                  onClose={(source) => close(tab, source)}
                />
                <ContextMenu.Popover
                  aria-label={tab.title}
                  data-dock-tab-menu={tab.id}
                  finalFocus={menuReturnFocus}
                >
                  <ContextMenu.Menu>
                    {tab.pin && (
                      <ContextMenu.Item onClick={tab.pin.action}>
                        <Icon glyph={iconGlyph("pin")} />
                        <Label>{tab.pin.label}</Label>
                      </ContextMenu.Item>
                    )}
                    {reorder && (
                      <>
                        <ContextMenu.Item
                          onClick={() => move(tab.id, index - 1)}
                          disabled={index === 0}
                        >
                          <Icon glyph={iconGlyph("arrow-left")} />
                          <Label>{reorder.moveLeftLabel}</Label>
                        </ContextMenu.Item>
                        <ContextMenu.Item
                          onClick={() => move(tab.id, index + 1)}
                          disabled={index === tabs.length - 1}
                        >
                          <Icon glyph={iconGlyph("arrow-right")} />
                          <Label>{reorder.moveRightLabel}</Label>
                        </ContextMenu.Item>
                        <Separator />
                      </>
                    )}
                    <ContextMenu.Item
                      onClick={(event) => closeFromMenu(event.currentTarget, tab.onClose)}
                    >
                      <Icon glyph={iconGlyph("x")} />
                      <Label>{tab.closeLabel}</Label>
                    </ContextMenu.Item>
                    {tab.onCloseOthers && (
                      <ContextMenu.Item
                        onClick={(event) => closeFromMenu(event.currentTarget, tab.onCloseOthers!)}
                        disabled={tabs.length < 2}
                      >
                        <Icon glyph={iconGlyph("close-others")} />
                        <Label>{tab.closeOthersLabel}</Label>
                      </ContextMenu.Item>
                    )}
                    {tab.onCloseAll && (
                      <ContextMenu.Item
                        onClick={(event) => closeFromMenu(event.currentTarget, tab.onCloseAll!)}
                      >
                        <Icon glyph={iconGlyph("close-all")} />
                        <Label>{tab.closeAllLabel}</Label>
                      </ContextMenu.Item>
                    )}
                  </ContextMenu.Menu>
                </ContextMenu.Popover>
              </ContextMenu>
            ))
          }
        </DockTabList>
      </DragDropProvider>
    </DockTabStrip>
  );
}
