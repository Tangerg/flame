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
} from "@dnd-kit/react";
import { isSortableOperation, useSortable } from "@dnd-kit/react/sortable";
import {
  ArrowLeft,
  ArrowRight,
  CloseAll,
  CloseOthers,
  GripHorizontal,
  Pin,
  X,
} from "@flame/icons/react";
import * as stylex from "@stylexjs/stylex";
import {
  createContext,
  use,
  useLayoutEffect,
  useRef,
  useState,
  type MouseEventHandler,
  type ReactNode,
  type RefObject,
} from "react";
import { Button } from "../basic/button";
import { useContentVisible } from "../content-visibility";
import { controlStyles } from "../control.styles";
import { ContextMenu } from "../basic/dropdown";
import { FilePath } from "../basic/file-path";
import { handoffFocus } from "../focus";
import { Icon } from "../basic/font-scale";
import { isImeKey } from "../keyboard";
import { MenuActions } from "./menu-actions";
import { themeTiming } from "../theme-motion";
import { Tabs, type TabsProps } from "../basic/tabs";
import { type } from "../tokens.stylex";
import { tabStyles as styles } from "./view-tabs.styles";
import { Tooltip } from "../basic/tooltip";
import { ViewMenu, type ViewOption } from "./view-menu";
import { activeViewTab, revealActiveTab, ViewTabStrip } from "./view-tab-strip";
import { vocab } from "../vocabulary";

export interface ViewTab extends ViewOption {
  file?: { path: string; pinned?: boolean };
  badge?: ReactNode;
  /** What the title and the icon leave open. The tooltip tells it. */
  description?: string;
  /** The view is in sight too, beside the selected one. */
  isBeside?: boolean;
}

type Selection = {
  value: string | null;
  onValueChange?(id: string | null): void;
};

/** The id of the tab that an element stands in. */
export function closestViewTab(element: Element): string | undefined {
  return element.closest<HTMLElement>("[data-view-tab]")?.dataset.viewTab;
}

export interface ViewTabsProps
  extends Selection, Pick<TabsProps, "children" | "className" | "render"> {}

export interface ViewTabListProps {
  tabs: readonly ViewTab[];
  label: string;
  allLabel: string;
  closeLabel(title: string): string;
  onClose(id: string): void;
  /**
   * The reader presses a tab or chooses it in the menu, rather than passing it
   * with the arrow keys, and so wants to work in its view.
   */
  onOpen?(id: string): void;
  closeOthers?: { label: string; onClick(id: string): void };
  closeAll?: { label: string; onClick(): void };
  pin?: { label: string; onClick(id: string): void };
  onMouseDown?: MouseEventHandler<HTMLElement>;
  restoreFocus?(): boolean;
  fallbackFocus?(): HTMLElement | null;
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

const SelectionContext = createContext<Selection | null>(null);

function ViewTabsRoot({ value, onValueChange, ...props }: ViewTabsProps) {
  return (
    <SelectionContext value={{ value, onValueChange }}>
      <Tabs
        data-slot="view-tabs"
        value={value}
        onValueChange={onValueChange}
        {...props}
      />
    </SelectionContext>
  );
}

const tabMotion: Transition = {
  get duration() {
    return themeTiming("fast").duration;
  },
  get easing() {
    return themeTiming("fast").easing;
  },
};

const sortSensors = [
  PointerSensor.configure({
    activatorElements: ({ element }) => [element],
    // The label is a button. Its sibling close action must never start a drag.
    preventActivation: ({ target }) =>
      !(target instanceof Element && target.closest('[role="tab"]')),
    activationConstraints(event, source) {
      if (event.pointerType === "mouse") {
        return [new PointerActivationConstraints.Distance({ value: 5 })];
      }
      const defaults = PointerSensor.defaults.activationConstraints;
      return typeof defaults === "function"
        ? defaults(event, source)
        : defaults;
    },
  }),
  KeyboardSensor,
];

const sortBounds = [
  RestrictToElement.configure({
    element: ({ source, activatorEvent }) =>
      activatorEvent instanceof PointerEvent
        ? (source?.element?.closest('[data-slot="view-tab-viewport"]') ?? null)
        : null,
  }),
];

function SortableTabRow({
  tab,
  selected,
  closeLabel,
  index,
  disabled,
  dragging,
  reorderLabel,
  reorderInstructions,
  onOpen,
  onClose,
}: {
  tab: ViewTab;
  selected: boolean;
  closeLabel: string;
  index: number;
  disabled: boolean;
  dragging: boolean;
  reorderLabel: string;
  reorderInstructions?: string;
  onOpen?(id: string): void;
  onClose(source: HTMLElement): void;
}) {
  const { ref, handleRef, isDragging, isDragSource } = useSortable({
    id: tab.id,
    index,
    disabled,
    transition: tabMotion,
  });
  const showHandle = selected && !disabled;
  return (
    <div
      ref={ref}
      role="presentation"
      data-active={selected ? "" : undefined}
      data-view-tab={tab.id}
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
        styles.tab,
        tab.file && styles.fileTab,
        Boolean(tab.display) && styles.qualifiedTab,
        tab.file?.pinned && styles.pinnedTab,
        tab.isBeside && styles.besideTab,
      )}
    >
      <TabLabel
        tab={tab}
        selected={selected}
        dragging={dragging}
        onOpen={onOpen}
        onClose={onClose}
      />
      {showHandle && (
        <Tooltip>
          <Button
            ref={handleRef}
            data-view-tab-grip=""
            aria-label={reorderLabel}
            aria-description={reorderInstructions}
            aria-pressed={isDragging}
            tabIndex={0}
            variant="ghost"
            isIconOnly
            size="xs"
            {...stylex.props(styles.sortHandle)}
          >
            <Icon glyph={GripHorizontal} size="xs" />
          </Button>
          <Tooltip.Content>{reorderLabel}</Tooltip.Content>
        </Tooltip>
      )}
      <Tooltip>
        <Button
          aria-label={closeLabel}
          tabIndex={-1}
          onClick={(event) => onClose(event.currentTarget)}
          variant="ghost"
          tone="muted"
          isIconOnly
          size="xs"
          {...stylex.props(styles.tabClose)}
        >
          <Icon glyph={X} size="xs" />
        </Button>
        <Tooltip.Content>{closeLabel}</Tooltip.Content>
      </Tooltip>
    </div>
  );
}

function TabLabel({
  tab,
  selected,
  onOpen,
  onClose,
  dragging,
}: {
  tab: ViewTab;
  selected: boolean;
  onOpen?(id: string): void;
  onClose(source: HTMLElement): void;
  dragging: boolean;
}) {
  const { file, display } = tab;
  const qualified = Boolean(display);
  const label = useRef<HTMLSpanElement>(null);
  return (
    <Tooltip
      disabled={dragging}
      delay={500}
      canOpen={() => {
        const node = label.current;
        return (
          !!(file || tab.description) ||
          (node !== null && node.scrollWidth > node.clientWidth)
        );
      }}
    >
      <ContextMenu.Trigger
        render={
          <Tabs.Tab
            value={tab.id}
            aria-label={file || display ? tab.title : undefined}
            aria-description={tab.description}
            onFocus={(event) => {
              // A pointer press may turn into a drag. Only a completed click should switch views.
              if (event.currentTarget.matches(":active")) {
                event.preventBaseUIHandler();
              }
            }}
            onClick={({ currentTarget }) => {
              if (selected) revealActiveTab(currentTarget);
              onOpen?.(tab.id);
            }}
            onKeyDown={(event) => {
              if (event.key !== "Delete" && event.key !== "Backspace") return;
              if (event.defaultPrevented || isImeKey(event.nativeEvent)) return;
              event.preventDefault();
              onClose(event.currentTarget);
            }}
            {...stylex.props(
              styles.label,
              controlStyles.ringless,
              type.uiSm,
              qualified && styles.qualifiedFile,
            )}
          >
            <Tabs.Indicator {...stylex.props(styles.indicator)} />
            <Icon
              {...stylex.props(styles.tabIcon)}
              glyph={tab.icon}
              size="sm"
            />
            <span ref={label} {...stylex.props(vocab.truncate)}>
              {display?.name ?? tab.title}
            </span>
            {display && (
              <bdi
                dir="ltr"
                {...stylex.props(styles.fileDirectory, vocab.truncate)}
              >
                {display.detail}
              </bdi>
            )}
            {file?.pinned && (
              <Icon glyph={Pin} size="xs" {...stylex.props(vocab.muted)} />
            )}
            {tab.badge != null && (
              <span {...stylex.props(styles.badge, type.ui2xs)}>
                {tab.badge}
              </span>
            )}
          </Tabs.Tab>
        }
      />
      <Tooltip.Content placement="bottom">
        {file ? <FilePath path={file.path} variant="wrap" /> : tab.title}
        {tab.description && (
          <div {...stylex.props(vocab.muted)}>{tab.description}</div>
        )}
      </Tooltip.Content>
    </Tooltip>
  );
}

function restoreReorderFocus(strip: HTMLElement, handle: HTMLElement) {
  const document = strip.ownerDocument;
  const focused = document.activeElement;
  if (
    focused instanceof HTMLElement &&
    document.hasFocus() &&
    strip.contains(handle) &&
    (focused === document.body || focused === document.documentElement)
  ) {
    handoffFocus(focused, handle);
  }
}

function SortableList({
  label,
  viewport,
  onMouseDown,
  children,
}: {
  label: string;
  onMouseDown?: MouseEventHandler<HTMLElement>;
  viewport: RefObject<HTMLDivElement | null>;
  children(dragging: boolean): ReactNode;
}) {
  const { source } = useDragOperation();
  const origin = useRef<{
    left: number;
    handle: HTMLElement | null;
    canceled: boolean;
  } | null>(null);
  useDragDropMonitor({
    onDragStart({ operation }) {
      const handle = operation.source?.handle;
      origin.current = {
        left: viewport.current?.scrollLeft ?? 0,
        handle:
          operation.activatorEvent instanceof KeyboardEvent &&
          handle instanceof HTMLElement
            ? handle
            : null,
        canceled: false,
      };
    },
    onDragOver() {
      const grip = origin.current?.handle;
      if (!grip) return;
      requestAnimationFrame(() => {
        if (viewport.current && grip === origin.current?.handle) {
          restoreReorderFocus(viewport.current, grip);
        }
      });
    },
    onDragEnd({ canceled }) {
      if (origin.current) origin.current.canceled = canceled;
    },
  });
  useLayoutEffect(() => {
    const strip = viewport.current;
    const start = origin.current;
    if (source || !strip || !start) return;
    origin.current = null;
    if (!start.canceled && !start.handle) return;
    // A queued auto-scroll and the final handle reinsertion can outlive the drag source.
    const frame = requestAnimationFrame(() => {
      if (start.canceled) strip.scrollLeft = start.left;
      if (start.handle) restoreReorderFocus(strip, start.handle);
    });
    return () => cancelAnimationFrame(frame);
  }, [source, viewport]);
  return (
    <Tabs.List
      aria-label={label}
      onMouseDown={onMouseDown}
      {...stylex.props(styles.list)}
    >
      {children(Boolean(source))}
    </Tabs.List>
  );
}

function ViewTabList({
  tabs,
  label,
  allLabel,
  onMouseDown,
  closeLabel,
  onClose,
  onOpen,
  closeOthers,
  closeAll,
  pin,
  reorder,
  restoreFocus,
  fallbackFocus,
}: ViewTabListProps) {
  const selection = use(SelectionContext);
  if (!selection) throw new Error("ViewTabs.List must render inside ViewTabs");
  const { value, onValueChange } = selection;
  const rootRef = useRef<HTMLDivElement>(null);
  const [announcement, setAnnouncement] = useState("");
  const visible = useContentVisible();
  const active = useRef(false);
  useLayoutEffect(() => {
    active.current = visible;
    return () => {
      active.current = false;
    };
  }, [visible]);
  function move(id: string, index: number) {
    if (!active.current || !reorder || !tabs.some((tab) => tab.id === id)) {
      return false;
    }
    const message = reorder.onMove(id, index);
    if (message === null) return false;
    setAnnouncement(message);
    return true;
  }

  function close(tab: ViewTab, source: HTMLElement) {
    handoffFocus(
      source,
      (tabs.length === 1 && fallbackFocus?.()) || rootRef.current,
    );
    onClose(tab.id);
  }

  function menuReturnFocus() {
    const root = rootRef.current;
    if (!active.current || !root) return false;
    const doc = root.ownerDocument;
    const focused = doc.activeElement;
    if (focused !== doc.body && !focused?.closest("[data-view-tab-menu]")) {
      return false;
    }
    if (restoreFocus?.()) return false;
    return activeViewTab(root) ?? false;
  }

  function closeFromMenu(action: () => void, empty = false) {
    const root = rootRef.current;
    if (!active.current || !root) return;
    const doc = root.ownerDocument;
    const focused = doc.activeElement;
    if (
      (focused === doc.body ||
        focused === doc.documentElement ||
        focused?.closest("[data-view-tab-menu]")) &&
      !restoreFocus?.()
    ) {
      const target = (empty && fallbackFocus?.()) || root;
      target.focus({ preventScroll: true });
    }
    action();
  }

  return (
    <ViewTabStrip
      viewport={rootRef}
      tabs={tabs}
      selectedId={value}
      overflowMenu={
        <ViewMenu
          label={allLabel}
          groups={[tabs]}
          currentId={value}
          finalFocus={(button, opened) => {
            if (restoreFocus?.()) return false;
            const tab = opened !== undefined && activeViewTab(button);
            if (!tab) return true;
            handoffFocus(tab.ownerDocument.documentElement, tab);
            onOpen?.(opened);
            return false;
          }}
          onOpen={(id, button) => {
            if (id === value) {
              revealActiveTab(button);
            } else {
              onValueChange?.(id);
            }
          }}
        />
      }
    >
      <span role="status" aria-live="polite" className="sr-only">
        {announcement}
      </span>
      <DragDropProvider
        key={visible ? "active" : "hidden"}
        sensors={sortSensors}
        modifiers={sortBounds}
        // The strip owns its announcements and text selection. Never clear the editor's selection.
        plugins={(defaults) =>
          defaults
            .filter(
              (plugin) =>
                plugin !== Accessibility && plugin !== PreventSelection,
            )
            .map((plugin) =>
              plugin === Feedback
                ? Feedback.configure({
                    dropAnimation: tabMotion,
                    keyboardTransition: tabMotion,
                  })
                : plugin,
            )
        }
        onDragStart={({ operation }) => {
          const tab = tabs.find(({ id }) => id === operation.source?.id);
          if (tab && reorder) setAnnouncement(reorder.liftedLabel(tab.title));
        }}
        onDragEnd={(event) => {
          if (
            !active.current ||
            !reorder ||
            !isSortableOperation(event.operation)
          ) {
            return;
          }
          const { source, target } = event.operation;
          if (!source) return;
          const tab = tabs.find(({ id }) => id === source.id);
          if (
            tab &&
            (event.canceled || !target || !move(tab.id, source.index))
          ) {
            setAnnouncement(reorder.unchangedLabel(tab.title));
          }
        }}
      >
        <SortableList
          label={label}
          onMouseDown={onMouseDown}
          viewport={rootRef}
        >
          {(dragging) =>
            tabs.map((tab, index) => (
              <ContextMenu key={tab.id}>
                <SortableTabRow
                  tab={tab}
                  selected={value === tab.id}
                  closeLabel={closeLabel(tab.title)}
                  index={index}
                  disabled={!visible || !reorder || tabs.length < 2}
                  dragging={dragging}
                  reorderLabel={reorder?.handleLabel(tab.title) ?? tab.title}
                  reorderInstructions={reorder?.instructions}
                  onOpen={onOpen}
                  onClose={(source) => close(tab, source)}
                />
                <ContextMenu.Popover
                  aria-label={tab.title}
                  data-view-tab-menu={tab.id}
                  finalFocus={menuReturnFocus}
                >
                  <ContextMenu.Menu>
                    <MenuActions
                      items={[
                        pin &&
                          tab.file &&
                          !tab.file.pinned && {
                            id: "pin",
                            icon: Pin,
                            label: pin.label,
                            onClick: () => pin.onClick(tab.id),
                          },
                        reorder && {
                          id: "left",
                          icon: ArrowLeft,
                          label: reorder.moveLeftLabel,
                          disabled: index === 0,
                          onClick: () => move(tab.id, index - 1),
                        },
                        reorder && {
                          id: "right",
                          icon: ArrowRight,
                          label: reorder.moveRightLabel,
                          disabled: index === tabs.length - 1,
                          onClick: () => move(tab.id, index + 1),
                        },
                        {
                          id: "close",
                          icon: X,
                          label: closeLabel(tab.title),
                          onAfterClose: () =>
                            closeFromMenu(
                              () => onClose(tab.id),
                              tabs.length === 1,
                            ),
                        },
                        closeOthers && {
                          id: "close-others",
                          icon: CloseOthers,
                          label: closeOthers.label,
                          disabled: tabs.length < 2,
                          onAfterClose: () =>
                            closeFromMenu(() => closeOthers.onClick(tab.id)),
                        },
                        closeAll && {
                          id: "close-all",
                          icon: CloseAll,
                          label: closeAll.label,
                          onAfterClose: () =>
                            closeFromMenu(closeAll.onClick, true),
                        },
                      ]}
                    />
                  </ContextMenu.Menu>
                </ContextMenu.Popover>
              </ContextMenu>
            ))
          }
        </SortableList>
      </DragDropProvider>
    </ViewTabStrip>
  );
}

export const ViewTabs = Object.assign(ViewTabsRoot, { List: ViewTabList });
