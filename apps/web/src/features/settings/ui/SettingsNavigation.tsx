import { ChevronLeft } from "@flame/icons/react";
import * as stylex from "@stylexjs/stylex";
import {
  useContext,
  useEffectEvent,
  useLayoutEffect,
  useRef,
  useState,
  type ReactNode,
  type Ref,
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
import { Autocomplete } from "@base-ui/react/autocomplete";
import { Tabs as TabsPrimitive } from "@base-ui/react/tabs";
import {
  ButtonPrimitive,
  ContentVisibility,
  guardComboboxEnter,
  Icon,
  ItemHighlight,
  HoverTrack,
  isConcealed,
  SearchField,
  useContentVisible,
  useHoverTrackItem,
  vocab,
  Button,
  Tooltip,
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
    backgroundColor: "var(--app-drawer-surface)",
    backgroundImage: { default: null, ":is([data-paper-texture] *)": surface.texture },
  },
  wideRail: {
    position: "relative",
    zIndex: 1,
    boxShadow: {
      default: null,
      ":is([data-layout='classic'] *)":
        "var(--app-pane-split-end) var(--border-strong), var(--app-pane-wash-end) var(--seam-wash)",
    },
  },
  railInset: { paddingInline: "var(--density-navigation-gutter)" },
  header: { paddingBlock: `${space.s4} ${space.s2}` },
  searchField: {
    height: "max(var(--control-height-md), var(--control-target-min))",
    borderRadius: "var(--settings-rail-radius)",
  },
  searchIcon: { marginInlineStart: space.s2 },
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
  searchEntry: {
    display: "flex",
    flexShrink: 0,
    flexWrap: "wrap",
    minWidth: 0,
    minHeight: "var(--density-row-height)",
    height: "auto",
    paddingBlock: space.s1,
    rowGap: space.s0_5,
    overflowWrap: "anywhere",
    cursor: "pointer",
  },
  resultContext: {
    maxInlineSize: "100%",
    marginInlineStart: "auto",
    color: color.muted,
    textAlign: "end",
  },
  noResults: {
    paddingInline: space.s2,
    paddingBlock: space.s3,
    color: color.muted,
    overflowWrap: "anywhere",
  },
  next: { color: color.foregroundFaint },
  highlight: {
    borderRadius: "inherit",
    opacity: { default: 1, ":is([data-active] *)": 0 },
  },
  page: {
    gridColumn: 2,
    gridRow: 1,
    minHeight: 0,
    minWidth: 0,
    // Clip scrolling content before the reserved inset focus perimeter.
    borderWidth: edge.focusInset,
    borderStyle: "solid",
    borderColor: "transparent",
    borderRadius: { default: null, ":is([data-layout='islands'] *)": "var(--app-island-radius)" },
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
    <TabsPrimitive.Tab
      value={item.id}
      data-settings-entry={item.id}
      onPointerEnter={track?.onPointerEnter}
      {...stylex.props(styles.tab, type.uiMd)}
    >
      {highlight}
      <span {...stylex.props(vocab.truncate)}>{item.label}</span>
    </TabsPrimitive.Tab>
  );
}

function SettingsRailSearch({
  ariaLabel,
  inputRef,
  search,
  selectedEntryId,
  children,
}: {
  ariaLabel: string;
  inputRef: Ref<HTMLInputElement>;
  search: SettingsSearch;
  selectedEntryId?: string;
  children: ReactNode;
}) {
  const { results, placeholder, value, onValueChange } = search;
  const listRef = useRef<HTMLDivElement>(null);
  const hasMatches = results !== undefined && results.length > 0;

  return (
    <Autocomplete.Root
      inline={hasMatches}
      open={hasMatches}
      mode="none"
      items={results}
      autoHighlight="always"
      value={value}
      onValueChange={onValueChange}
      itemToStringValue={(result) => result.id}
    >
      <div {...stylex.props(styles.railInset, styles.header)}>
        <Autocomplete.Input
          ref={inputRef}
          onKeyDown={(event) => guardComboboxEnter(event, listRef.current)}
          render={({ defaultValue: _defaultValue, ...input }) => (
            <SearchField
              variant="secondary"
              value={"value" in input && typeof input.value === "string" ? input.value : value}
              onClear={() => onValueChange("")}
            >
              <SearchField.Group {...stylex.props(styles.searchField)}>
                <SearchField.SearchIcon {...stylex.props(styles.searchIcon)} />
                <SearchField.Input {...input} placeholder={placeholder} aria-label={placeholder} />
                <SearchField.ClearButton aria-label={search.clearLabel} />
              </SearchField.Group>
            </SearchField>
          )}
        />
      </div>
      {results === undefined ? (
        children
      ) : hasMatches ? (
        <Autocomplete.List
          ref={listRef}
          aria-label={ariaLabel}
          {...stylex.props(styles.list, styles.railInset)}
        >
          {(result: SettingsSearchResult, index: number) => {
            const current = result.id === selectedEntryId;
            return (
              <Autocomplete.Item
                key={result.id}
                value={result}
                index={index}
                tabIndex={-1}
                data-settings-entry={result.id}
                data-active={current ? "" : undefined}
                aria-current={current ? "location" : undefined}
                onClick={result.open}
                {...stylex.props(styles.tab, styles.searchEntry, type.uiMd)}
              >
                <span>{result.label}</span>
                <span {...stylex.props(styles.resultContext, type.uiXs)}>{result.context}</span>
              </Autocomplete.Item>
            );
          }}
        </Autocomplete.List>
      ) : (
        <div {...stylex.props(styles.list, styles.railInset)}>
          <p role="status" {...stylex.props(styles.noResults, type.uiSm)}>
            {search.noResults}
          </p>
        </div>
      )}
    </Autocomplete.Root>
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
  useLayoutEffect(() => {
    const panel = panelRef.current;
    if (!settingsVisible || !active || !panel) return;
    const focused = panel.ownerDocument.activeElement;
    if (focused && panel.contains(focused)) {
      if (focused !== panel) revealSetting(panel, focused);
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
    <TabsPrimitive.Panel
      ref={panelRef}
      value={item.id}
      data-slot="settings-pane"
      data-chrome-focus=""
      aria-label={item.label}
      {...(!tabbed && { role: "region", "aria-labelledby": undefined })}
      keepMounted={visited}
      hidden={false}
      aria-hidden={!active || undefined}
      onFocusCapture={(event) => {
        if (event.target !== event.currentTarget && event.currentTarget.contains(event.target))
          lastField.current = event.target;
      }}
      {...stylex.props(styles.page, compact && styles.compactBody, !active && styles.inactive)}
    >
      <ContentVisibility visible={active}>{item.content}</ContentVisibility>
    </TabsPrimitive.Panel>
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
  const returningFromTitle = useRef(false);
  const settingsVisible = useContentVisible();
  const focusSearchOnOpen = useEffectEvent(() => {
    if (selectedId === undefined) searchInputRef.current?.focus({ preventScroll: true });
  });
  useLayoutEffect(() => {
    if (settingsVisible) focusSearchOnOpen();
  }, [settingsVisible]);
  const measureLayout = useEffectEvent((element: HTMLDivElement) => {
    const next = element.clientWidth <= 640 ? "compact" : "wide";
    const focused = element.ownerDocument.activeElement;
    if (layout === "compact" && next === "wide" && settingsVisible) {
      returningFromTitle.current = titleSlot?.contains(focused) ?? false;
    }
    if (
      layout === "wide" &&
      next === "compact" &&
      settingsVisible &&
      selectedId === undefined &&
      defaultId
    ) {
      // The wide preview becomes a detail page when it owns the current focus.
      if (element.contains(focused) && !railRef.current?.contains(focused)) onOpen(defaultId);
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
    const last = compactFrom.current;
    compactFrom.current = detail ? returnEntryId : undefined;
    const returnToWideRail = returningFromTitle.current;
    returningFromTitle.current = false;
    if (!settingsVisible || detail || !last || (!compact && !returnToWideRail)) return;
    const rail = railRef.current;
    const entry = rail?.querySelector<HTMLElement>(`[data-settings-entry="${CSS.escape(last)}"]`);
    (entry ?? rail?.querySelector("input"))?.focus();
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
      <TabsPrimitive.Root
        orientation="vertical"
        data-slot="settings-frame"
        value={activeId ?? null}
        onValueChange={(next) => {
          if (typeof next === "string") onOpen(next);
        }}
        {...stylex.props(styles.frame, compact && styles.compact)}
      >
        {detailTitle &&
          titleSlot &&
          createPortal(
            <>
              <Tooltip>
                <Button
                  aria-label={returnLabel}
                  onClick={onReturn}
                  variant="ghost"
                  isIconOnly
                  size="sm"
                >
                  <Icon glyph={ChevronLeft} size="sm" />
                </Button>
                <Tooltip.Content>{returnLabel}</Tooltip.Content>
              </Tooltip>
              <span title={detailTitle} {...stylex.props(vocab.truncate)}>
                {detailTitle}
              </span>
            </>,
            titleSlot,
          )}
        <div ref={railRef} data-slot="settings-rail" inert={detail || undefined} {...rail}>
          <SettingsRailSearch
            ariaLabel={ariaLabel}
            inputRef={searchInputRef}
            search={search}
            selectedEntryId={selectedEntryId}
          >
            {compact ? (
              <nav {...stylex.props(styles.list, styles.railInset)} aria-label={ariaLabel}>
                {railItems}
              </nav>
            ) : (
              <TabsPrimitive.List
                ref={listRef}
                {...stylex.props(styles.list, styles.railInset)}
                aria-label={ariaLabel}
                activateOnFocus
              >
                {railItems}
              </TabsPrimitive.List>
            )}
          </SettingsRailSearch>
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
      </TabsPrimitive.Root>
    </div>
  );
}
