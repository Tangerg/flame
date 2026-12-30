import * as stylex from "@stylexjs/stylex";
import {
  useContext,
  useEffectEvent,
  useLayoutEffect,
  useRef,
  useState,
  type ReactNode,
} from "react";
import { createPortal } from "react-dom";
import { SettingsWindowTitleSlot } from "@/features/settings/public/windowTitle";
import {
  color,
  edge,
  font,
  leading,
  motion,
  radius,
  space,
  surface,
  type,
  weight,
} from "@flame/ui/tokens.stylex";
import {
  ButtonPrimitive,
  ContentVisibility,
  focusBar,
  InlineAutocomplete,
  Icon,
  ItemHighlight,
  HoverTrack,
  isConcealed,
  isImeKey,
  Tabs,
  useContentVisible,
  useFieldVisibility,
  useHoverTrackItem,
  vocab,
  BackButton,
} from "@flame/ui";
import { iconGlyph } from "@/ui/icons/index";
import { SectionLabel } from "@/ui/atoms/section-label";
interface SettingsItem {
  id: string;
  label: string;
  content: ReactNode;
}

interface SettingsGroup {
  id: string;
  label: ReactNode;
  items: SettingsItem[];
}

interface SettingsSearchResult {
  id: string;
  label: string;
  context: string;
  open: () => void;
}

interface SettingsSearch {
  value: string;
  onValueChange: (value: string) => void;
  onDismiss: () => void;
  placeholder: string;
  clearLabel: string;
  noResults: string;
  results: readonly SettingsSearchResult[] | undefined;
}

const styles = stylex.create({
  container: { width: "100%", height: "100%", minWidth: 0 },
  frame: {
    display: "grid",
    position: "relative",
    height: "100%",
    width: "100%",
    gridTemplateColumns: "256px minmax(0, 1fr)",
    gridTemplateRows: "minmax(0, 1fr)",
    overflow: "hidden",
  },
  // Its bar stands at the start of the pane.
  bar: { "::after": { gridColumn: "-2 / -1", gridRow: 1 } },
  compact: {
    gridTemplateColumns: "minmax(0, 1fr)",
  },
  compactBody: { gridColumn: 1, gridRow: 1 },
  rail: {
    "--settings-rail-radius": `min(${radius.field}, calc(var(--density-row-height) / 2))`,
    display: "flex",
    minHeight: 0,
    minWidth: 0,
    flexDirection: "column",
    backgroundColor: "var(--color-drawer)",
    backgroundImage: { default: null, ":is([data-paper-texture] *)": surface.texture },
  },
  wideRail: {
    position: "relative",
    zIndex: 1,
    boxShadow: {
      default: null,
      ":is([data-layout='classic'] *)":
        "inset -0.5px 0 0 0 var(--border-strong), inset -12px 0 12px -6px var(--seam-wash)",
    },
  },
  railInset: { paddingInline: "var(--density-navigation-gutter)" },
  list: {
    display: "flex",
    minHeight: 0,
    flex: 1,
    flexDirection: "column",
    gap: "1px",
    overflowY: "auto",
    overscrollBehavior: "contain",
    paddingBottom: space.s6,
  },
  group: { display: "flex", flexDirection: "column", gap: "1px" },
  tab: {
    display: "grid",
    height: "var(--density-row-height)",
    alignItems: "center",
    columnGap: "var(--density-row-gap)",
    borderRadius: "var(--settings-rail-radius)",
    borderWidth: 0,
    position: "relative",
    isolation: "isolate",
    backgroundColor: {
      default: "transparent",
      ":hover": "transparent",
      ":is([data-highlighted]:hover, [data-slot='settings-rail']:focus-within [data-highlighted]):not([data-active])":
        surface.hover,
      ":is([data-active])": surface.navCurrent,
      ":is([data-active]):hover": surface.navCurrentHover,
    },
    paddingInline: space.s2,
    textAlign: "start",
    fontFamily: font.sans,
    fontWeight: { default: weight.regular, ":is([data-active])": weight.medium },
    lineHeight: leading.tight,
    color: color.foreground,
    transitionProperty: "background-color",
    transitionDuration: motion.color,
    transitionTimingFunction: motion.easeState,
  },
  compactEntry: {
    gridTemplateColumns: "minmax(0, 1fr) auto",
    height: "auto",
    minHeight: "max(40px, var(--density-row-height))",
    paddingBlock: space.s1,
    width: "100%",
    overflowWrap: "anywhere",
  },
  next: { color: color.foregroundFaint },
  highlight: {
    borderRadius: "inherit",
    opacity: { default: 1, ":is([data-active] *)": 0 },
  },
  page: {
    position: "relative",
    gridColumn: 2,
    gridRow: 1,
    minHeight: 0,
    minWidth: 0,
    // Clip scrolling content before the reserved inset focus perimeter.
    borderWidth: edge.focusInset,
    borderStyle: "solid",
    borderColor: "transparent",
    borderRadius: { default: null, ":is([data-layout='islands'] *)": radius.xl },
    overflowY: "auto",
    overscrollBehavior: "contain",
    scrollPaddingBlock: space.s4,
    backgroundColor: surface.canvas,
    backgroundImage: { default: null, ":is([data-paper-texture] *)": surface.texture },
  },
  inactive: { visibility: "hidden" },
  heading: { paddingInline: space.s2, paddingBottom: space.s1, paddingTop: space.s4 },
});

function revealSetting(scrollport: HTMLElement, target: Element) {
  const top = scrollport.getBoundingClientRect().top + scrollport.clientTop;
  const bottom = top + scrollport.clientHeight;
  const bounds = target.getBoundingClientRect();
  if (bounds.top < top) {
    scrollport.scrollTop -= top - bounds.top;
  } else if (bounds.bottom > bottom) {
    scrollport.scrollTop += Math.min(bounds.bottom - bottom, bounds.top - top);
  }
}

function ownsFocus(scope: HTMLElement | null, focused: Element | null) {
  if (!scope || !focused) return false;
  if (scope.contains(focused)) return true;
  for (const trigger of scope.querySelectorAll('[aria-haspopup][aria-expanded="true"]')) {
    const id = trigger.getAttribute("aria-controls");
    if (id && scope.ownerDocument.getElementById(id)?.contains(focused)) return true;
  }
  return false;
}

function RailItem({ item, onOpen }: { item: SettingsItem; onOpen?: (id: string) => void }) {
  const track = useHoverTrackItem();
  const highlight = track?.hovered && (
    <ItemHighlight layoutId={track.layoutId} styles={styles.highlight} />
  );
  return onOpen ? (
    <ButtonPrimitive
      data-settings-entry={item.id}
      onClick={() => onOpen(item.id)}
      onPointerEnter={track?.onPointerEnter}
      {...stylex.props(styles.tab, styles.compactEntry, type.uiMd)}
    >
      {highlight}
      <span>{item.label}</span>
      <Icon glyph={iconGlyph("chevron-right")} size="xs" {...stylex.props(styles.next)} />
    </ButtonPrimitive>
  ) : (
    <Tabs.Tab
      value={item.id}
      data-settings-entry={item.id}
      onPointerEnter={track?.onPointerEnter}
      {...stylex.props(styles.tab, type.uiMd)}
    >
      {highlight}
      <span {...stylex.props(vocab.truncate)}>{item.label}</span>
    </Tabs.Tab>
  );
}

function RetainedPanel({
  item,
  active,
  compact,
  tabbed,
  onSearchPaneFocus,
}: {
  item: SettingsItem;
  active: boolean;
  compact: boolean;
  tabbed: boolean;
  onSearchPaneFocus?: () => void;
}) {
  const [visited, setVisited] = useState(active);
  if (active && !visited) setVisited(true);
  const panelRef = useRef<HTMLDivElement>(null);
  const lastField = useRef<HTMLElement | null>(null);
  const settingsVisible = useContentVisible();
  useFieldVisibility(panelRef, active);
  useLayoutEffect(() => {
    const panel = panelRef.current;
    if (!settingsVisible || !active || !panel || isConcealed(panel)) return;
    const focused = panel.ownerDocument.activeElement;
    if (ownsFocus(panel, focused)) {
      if (focused && focused !== panel && panel.contains(focused)) revealSetting(panel, focused);
      onSearchPaneFocus?.();
      return;
    }
    if (!compact && !onSearchPaneFocus) return;
    const field = compact ? lastField.current : null;
    if (field && panel.contains(field) && !isConcealed(field)) {
      field.focus({ preventScroll: true });
      if (panel.ownerDocument.activeElement === field) {
        revealSetting(panel, field);
        onSearchPaneFocus?.();
        return;
      }
    }
    panel.focus({ preventScroll: true });
    if (panel.ownerDocument.activeElement === panel) onSearchPaneFocus?.();
  }, [active, compact, onSearchPaneFocus, settingsVisible]);

  return (
    <Tabs.Panel
      ref={panelRef}
      value={item.id}
      aria-label={item.label}
      {...(!tabbed && { role: "region", "aria-labelledby": undefined })}
      keepMounted={visited}
      hidden={false}
      aria-hidden={!active || undefined}
      onFocusCapture={(event) => {
        if (event.target !== event.currentTarget && event.currentTarget.contains(event.target))
          lastField.current = event.target;
      }}
      {...stylex.props(
        focusBar.pane,
        styles.page,
        compact && styles.compactBody,
        !active && styles.inactive,
      )}
    >
      <ContentVisibility visible={active}>{item.content}</ContentVisibility>
    </Tabs.Panel>
  );
}

export function SettingsNavigation({
  ariaLabel,
  groups,
  selectedId,
  selectedEntryId,
  onSearchPaneFocus,
  onOpen,
  returnLabel,
  onReturn,
  search,
}: {
  ariaLabel: string;
  groups: SettingsGroup[];
  selectedId?: string;
  selectedEntryId?: string;
  onSearchPaneFocus?: () => void;
  onOpen: (value: string) => void;
  returnLabel: string;
  onReturn: () => void;
  search: SettingsSearch;
}) {
  const items = groups.flatMap((group) => group.items);
  const frame = useRef<HTMLDivElement>(null);
  const railRef = useRef<HTMLDivElement>(null);
  const searchInputRef = useRef<HTMLInputElement>(null);
  const listRef = useRef<HTMLDivElement>(null);
  const titleSlot = useContext(SettingsWindowTitleSlot);
  const [layout, setLayout] = useState<"wide" | "compact">();
  const compact = layout === "compact";
  const defaultId = items[0]?.id;
  const activeId = selectedId ?? (compact ? undefined : defaultId);
  const detail = compact && selectedId !== undefined;
  const tabbed = !compact && search.results === undefined;
  const returnEntryId = selectedEntryId ?? selectedId;
  const compactFrom = useRef<string | undefined>(undefined);
  const resizedEntry = useRef<string | undefined>(undefined);
  const settingsVisible = useContentVisible();
  const focusSearchOnOpen = useEffectEvent(() => {
    if (selectedId === undefined) searchInputRef.current?.focus({ preventScroll: true });
  });
  useLayoutEffect(() => {
    if (settingsVisible) focusSearchOnOpen();
  }, [settingsVisible]);
  const measureLayout = useEffectEvent((element: HTMLDivElement) => {
    const next = element.clientWidth <= 640 ? "compact" : "wide";
    if (layout && layout !== next && settingsVisible) {
      const focused = element.ownerDocument.activeElement;
      if (titleSlot?.contains(focused)) resizedEntry.current = returnEntryId;
      else if (ownsFocus(railRef.current, focused)) {
        if (!search.results)
          resizedEntry.current =
            focused?.closest<HTMLElement>("[data-settings-entry]")?.dataset.settingsEntry;
      } else if (
        next === "compact" &&
        selectedId === undefined &&
        defaultId &&
        ownsFocus(element, focused)
      ) {
        onOpen(defaultId);
      }
    }
    setLayout(next);
  });
  useLayoutEffect(() => {
    const element = frame.current;
    if (!element) return;
    const measure = () => measureLayout(element);
    measure();
    const observer = new ResizeObserver(measure);
    observer.observe(element);
    return () => observer.disconnect();
  }, []);

  useLayoutEffect(() => {
    const last = resizedEntry.current ?? (compact ? compactFrom.current : undefined);
    resizedEntry.current = undefined;
    compactFrom.current = detail ? returnEntryId : undefined;
    if (!settingsVisible || detail || !last) return;
    const entry = railRef.current?.querySelector<HTMLElement>(
      `[data-settings-entry="${CSS.escape(last)}"]`,
    );
    (entry ?? searchInputRef.current)?.focus();
  }, [compact, detail, returnEntryId, settingsVisible]);

  const reveal = useRef<(() => void) | null>(null);
  useLayoutEffect(() => {
    const list = listRef.current;
    if (!tabbed || !list) return;
    const revealSelected = () => {
      const tab = list.querySelector<HTMLElement>('[role="tab"][aria-selected="true"]');
      if (!tab || list.clientHeight === 0 || tab.offsetHeight === 0) return;
      revealSetting(list, tab);
    };
    reveal.current = revealSelected;
    const observer = new ResizeObserver(revealSelected);
    observer.observe(list);
    // A taller category group can move the selected tab without resizing the rail.
    let observedGroups = new Set<HTMLElement>();
    const observeGroups = () => {
      const groups = new Set(
        [...list.querySelectorAll('[role="tab"]')].flatMap((tab) =>
          tab.parentElement ? [tab.parentElement] : [],
        ),
      );
      for (const group of observedGroups) {
        if (!groups.has(group)) observer.unobserve(group);
      }
      for (const group of groups) {
        if (!observedGroups.has(group)) observer.observe(group);
      }
      observedGroups = groups;
      revealSelected();
    };
    observeGroups();
    const children = new MutationObserver(observeGroups);
    children.observe(list, { childList: true, subtree: true });
    return () => {
      reveal.current = null;
      children.disconnect();
      observer.disconnect();
    };
  }, [tabbed]);
  useLayoutEffect(() => {
    reveal.current?.();
  }, [activeId]);

  const rail = stylex.props(
    styles.rail,
    compact ? styles.compactBody : styles.wideRail,
    detail && styles.inactive,
  );
  const railItems = (
    <HoverTrack>
      {groups.map((group) => (
        <div key={group.id} {...stylex.props(styles.group)}>
          <SectionLabel {...stylex.props(styles.heading)}>{group.label}</SectionLabel>
          {group.items.map((item) => (
            <RailItem key={item.id} item={item} onOpen={compact ? onOpen : undefined} />
          ))}
        </div>
      ))}
    </HoverTrack>
  );
  const detailTitle = detail ? items.find((item) => item.id === selectedId)?.label : undefined;
  return (
    <div ref={frame} {...stylex.props(styles.container)}>
      <Tabs
        orientation="vertical"
        value={activeId ?? null}
        onValueChange={(next) => {
          if (typeof next === "string") onOpen(next);
        }}
        {...stylex.props(styles.frame, focusBar.surface, styles.bar, compact && styles.compact)}
      >
        {detailTitle &&
          titleSlot &&
          createPortal(
            <>
              <BackButton label={returnLabel} onClick={onReturn} />
              <span title={detailTitle} {...stylex.props(vocab.truncate)}>
                {detailTitle}
              </span>
            </>,
            titleSlot,
          )}
        <div
          ref={railRef}
          data-slot="settings-rail"
          inert={detail || undefined}
          onKeyDown={(event) => {
            // SearchBox owns Escape until the query is empty.
            if (
              event.key !== "Escape" ||
              event.target !== searchInputRef.current ||
              search.value ||
              event.defaultPrevented ||
              event.repeat ||
              event.metaKey ||
              event.ctrlKey ||
              event.altKey ||
              event.shiftKey ||
              isImeKey(event.nativeEvent)
            )
              return;
            event.preventDefault();
            event.stopPropagation();
            search.onDismiss();
          }}
          {...rail}
        >
          <InlineAutocomplete
            label={ariaLabel}
            search={{
              ref: searchInputRef,
              label: search.placeholder,
              value: search.value,
              onValueChange: search.onValueChange,
              clearLabel: search.clearLabel,
            }}
            currentId={selectedEntryId}
            results={search.results}
            empty={search.noResults}
            onSelect={(item) => item.open()}
          >
            {compact ? (
              <nav {...stylex.props(styles.list, styles.railInset)} aria-label={ariaLabel}>
                {railItems}
              </nav>
            ) : (
              <Tabs.List
                ref={listRef}
                {...stylex.props(styles.list, styles.railInset)}
                aria-label={ariaLabel}
              >
                {railItems}
              </Tabs.List>
            )}
          </InlineAutocomplete>
        </div>
        {items.map((item) => (
          <RetainedPanel
            key={item.id}
            item={item}
            active={item.id === activeId}
            compact={compact}
            tabbed={tabbed}
            onSearchPaneFocus={item.id === activeId ? onSearchPaneFocus : undefined}
          />
        ))}
      </Tabs>
    </div>
  );
}
