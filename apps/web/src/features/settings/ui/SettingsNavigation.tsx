import * as stylex from "@stylexjs/stylex";
import {
  use,
  useEffect,
  useEffectEvent,
  useLayoutEffect,
  useRef,
  useState,
  type KeyboardEvent as ReactKeyboardEvent,
  type ReactNode,
} from "react";
import { createPortal } from "react-dom";
import {
  BackButton,
  focusBar,
  HeadingLevel,
  HoverTrack,
  InlineAutocomplete,
  isConcealed,
  isFindKey,
  isImeKey,
  NavGroup,
  NavRow,
  overlayOf,
  Panel,
  PanelTitle,
  panelViewport,
  Retained,
  Tabs,
  useContentVisible,
  useFieldVisibility,
  vocab,
} from "@flame/ui";
import { layout, space } from "@flame/ui/tokens.stylex";
import { SettingsWindowTitleSlot } from "@/features/settings/public/windowTitle";
import { AgentRail } from "@/ui/agent/index";
import { plane, seam } from "@/ui/agent/planes";
import { Icon, iconGlyph, type IconName } from "@/ui/icons/index";

interface SettingsItem {
  id: string;
  label: string;
  icon: IconName;
  content: ReactNode;
}

interface SettingsGroup {
  id: string;
  label: string;
  items: readonly SettingsItem[];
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
  /** Without a page that the reader came for, the window opens ready for a search. */
  startsFocused: boolean;
  results: readonly SettingsSearchResult[] | undefined;
}

const COMPACT_WIDTH = 640;

const styles = stylex.create({
  container: { width: "100%", height: "100%", minWidth: 0 },
  frame: {
    display: "grid",
    height: "100%",
    gridTemplateColumns: "256px minmax(0, 1fr)",
    gridTemplateRows: "minmax(0, 1fr)",
    overflow: "hidden",
  },
  compact: { gridTemplateColumns: "minmax(0, 1fr)" },
  compactPart: { gridArea: "1 / 1" },
  rail: { minHeight: 0 },
  list: {
    paddingInline: layout.navigationGutter,
    paddingBlockEnd: space.s6,
    scrollPaddingBlock: space.s6,
  },
  pages: {
    display: "grid",
    minWidth: 0,
    minHeight: 0,
    gridTemplateColumns: "minmax(0, 1fr)",
    gridTemplateRows: "minmax(0, 1fr)",
  },
  kept: {
    gridArea: "1 / 1",
    display: "flex",
    position: "relative",
    minWidth: 0,
    minHeight: 0,
  },
  page: { scrollPaddingBlock: space.s4 },
  sections: { display: "flex", flexDirection: "column", gap: layout.sectionGap, minWidth: 0 },
});

function useCompact() {
  const frame = useRef<HTMLDivElement>(null);
  const [compact, setCompact] = useState(false);
  useLayoutEffect(() => {
    const element = frame.current!;
    const measure = () => setCompact(element.clientWidth <= COMPACT_WIDTH);
    measure();
    const observer = new ResizeObserver(measure);
    observer.observe(element);
    return () => observer.disconnect();
  }, []);
  return { frame, compact };
}

interface PageProps {
  item: SettingsItem;
  titled: boolean;
  takesFocus: boolean;
  onFocusTaken?: () => void;
}

/** An opened page keeps its drafts and its place while another one shows. */
function RetainedPage({ active, ...page }: PageProps & { active: boolean }) {
  const [opened, setOpened] = useState(active);
  if (active && !opened) setOpened(true);
  if (!opened) return null;
  return (
    <Retained shown={active} {...stylex.props(focusBar.surface, styles.kept)}>
      <OpenedPage {...page} />
    </Retained>
  );
}

function OpenedPage({ item: { id, label, content }, titled, takesFocus, onFocusTaken }: PageProps) {
  const page = useRef<HTMLDivElement>(null);
  const visible = useContentVisible();
  useFieldVisibility(page);
  useLayoutEffect(() => {
    const element = page.current;
    if (!element || !visible || !takesFocus) return;
    if (!element.contains(element.ownerDocument.activeElement)) {
      element.focus({ preventScroll: true });
    }
    onFocusTaken?.();
  }, [onFocusTaken, takesFocus, visible]);
  return (
    <Tabs.Panel
      ref={page}
      value={id}
      aria-label={label}
      keepMounted
      hidden={false}
      {...stylex.props(focusBar.pane, panelViewport.scroller, panelViewport.edge, styles.page)}
    >
      <HeadingLevel value={1}>
        <Panel
          label={label}
          measure="reading"
          header={
            <PanelTitle size="md" className={titled ? undefined : "sr-only"}>
              {label}
            </PanelTitle>
          }
        >
          <div {...stylex.props(styles.sections)}>{content}</div>
        </Panel>
      </HeadingLevel>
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
  groups: readonly SettingsGroup[];
  selectedId?: string;
  selectedEntryId?: string;
  onSearchPaneFocus?: () => void;
  onOpen: (value: string) => void;
  returnLabel: string;
  onReturn: () => void;
  search: SettingsSearch;
}) {
  const items = groups.flatMap((group) => group.items);
  const { frame, compact } = useCompact();
  const rail = useRef<HTMLDivElement>(null);
  const searchInput = useRef<HTMLInputElement>(null);
  const titleSlot = use(SettingsWindowTitleSlot);
  const visible = useContentVisible();
  const activeId = selectedId ?? (compact ? undefined : items[0]?.id);
  // In a narrow window a page takes the place of the list.
  const covering = compact ? items.find((item) => item.id === selectedId) : undefined;

  const startInSearch = useEffectEvent(() => {
    if (search.startsFocused) searchInput.current?.focus({ preventScroll: true });
  });
  useLayoutEffect(() => {
    if (visible) startInSearch();
  }, [visible]);

  const find = useEffectEvent((event: KeyboardEvent) => {
    const field = searchInput.current;
    if (event.defaultPrevented || !isFindKey(event) || !field || isConcealed(field)) return;
    if (event.target instanceof Element && overlayOf(event.target)) return;
    event.preventDefault();
    field.focus({ preventScroll: true });
    field.select();
  });
  useEffect(() => {
    if (!visible) return;
    const onKeyDown = (event: KeyboardEvent) => find(event);
    window.addEventListener("keydown", onKeyDown);
    return () => window.removeEventListener("keydown", onKeyDown);
  }, [visible]);

  const rowOf = (id: string) =>
    rail.current?.querySelector<HTMLElement>(`[data-settings-page="${CSS.escape(id)}"]`);
  const revealCurrentRow = useEffectEvent(() => {
    if (activeId !== undefined) rowOf(activeId)?.scrollIntoView({ block: "nearest" });
  });
  useLayoutEffect(() => revealCurrentRow(), [activeId, items.length]);

  const covered = useRef<string | undefined>(undefined);
  const returnToRow = useEffectEvent(() => {
    const left = covered.current;
    covered.current = covering?.id;
    if (left !== undefined && compact && !covering) (rowOf(left) ?? searchInput.current)?.focus();
  });
  useLayoutEffect(() => returnToRow(), [covering?.id]);

  return (
    <div ref={frame} {...stylex.props(styles.container)}>
      <Tabs
        orientation="vertical"
        value={activeId ?? null}
        onValueChange={onOpen}
        {...stylex.props(styles.frame, compact && styles.compact)}
      >
        {covering &&
          titleSlot &&
          createPortal(
            <>
              <BackButton label={returnLabel} onClick={onReturn} />
              <span title={covering.label} {...stylex.props(vocab.truncate)}>
                {covering.label}
              </span>
            </>,
            titleSlot,
          )}
        <Retained
          shown={covering === undefined}
          {...stylex.props(styles.rail, compact && styles.compactPart)}
        >
          <AgentRail
            ref={rail}
            onKeyDown={(event: ReactKeyboardEvent) => {
              // The window's own Escape passes over fields.
              if (
                event.key !== "Escape" ||
                event.target !== searchInput.current ||
                event.defaultPrevented ||
                event.repeat ||
                isImeKey(event.nativeEvent)
              ) {
                return;
              }
              event.preventDefault();
              search.onDismiss();
            }}
          >
            <InlineAutocomplete
              label={ariaLabel}
              search={{
                ref: searchInput,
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
              <Tabs.List
                activateOnFocus={!compact}
                loopFocus={false}
                aria-label={ariaLabel}
                {...stylex.props(vocab.scroller, styles.list)}
              >
                <HoverTrack>
                  {groups.map((group) => (
                    <NavGroup key={group.id} label={group.label}>
                      {group.items.map((item) => (
                        <Tabs.Tab
                          key={item.id}
                          value={item.id}
                          data-settings-page={item.id}
                          render={(tab, { active }) => (
                            <NavRow
                              {...tab}
                              icon={iconGlyph(item.icon)}
                              active={active}
                              trailing={compact && <Icon name="chevron-right" size="xs" />}
                            >
                              {item.label}
                            </NavRow>
                          )}
                        />
                      ))}
                    </NavGroup>
                  ))}
                </HoverTrack>
              </Tabs.List>
            </InlineAutocomplete>
          </AgentRail>
        </Retained>
        <Retained
          shown={activeId !== undefined}
          {...stylex.props(plane.work, styles.pages, compact ? styles.compactPart : seam.start)}
        >
          {items.map((item) => {
            const active = item.id === activeId;
            const onFocusTaken = active ? onSearchPaneFocus : undefined;
            return (
              <RetainedPage
                key={item.id}
                item={item}
                active={active}
                titled={!compact}
                takesFocus={compact || onFocusTaken !== undefined}
                onFocusTaken={onFocusTaken}
              />
            );
          })}
        </Retained>
      </Tabs>
    </div>
  );
}
