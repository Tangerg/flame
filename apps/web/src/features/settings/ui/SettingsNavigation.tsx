import * as stylex from "@stylexjs/stylex";
import { clsx } from "clsx";
import {
  use,
  useEffectEvent,
  useLayoutEffect,
  useRef,
  useState,
  type KeyboardEvent,
  type ReactNode,
} from "react";
import { createPortal } from "react-dom";
import {
  BackButton,
  ContentVisibility,
  focusBar,
  HeadingLevel,
  HoverTrack,
  InlineAutocomplete,
  isImeKey,
  NavGroup,
  NavRow,
  Panel,
  PanelTitle,
  panelViewport,
  Tabs,
  useContentVisible,
  useFieldVisibility,
  vocab,
} from "@flame/ui";
import { layout, space, surface } from "@flame/ui/tokens.stylex";
import { SettingsWindowTitleSlot } from "@/features/settings/public/windowTitle";
import { AgentDrawerSurface } from "@/ui/agent/index";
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
    paddingInline: "var(--density-navigation-gutter)",
    paddingBlockEnd: space.s6,
    scrollPaddingBlock: space.s6,
  },
  pages: {
    display: "grid",
    position: "relative",
    minWidth: 0,
    minHeight: 0,
    gridTemplateColumns: "minmax(0, 1fr)",
    gridTemplateRows: "minmax(0, 1fr)",
    backgroundColor: surface.canvas,
    backgroundImage: { default: null, ":is([data-paper-texture] *)": surface.texture },
  },
  seam: {
    boxShadow: {
      default: null,
      ":is([data-layout='classic'] *)": "inset 0.5px 0 0 0 var(--border-strong)",
    },
  },
  page: { gridArea: "1 / 1", scrollPaddingBlock: space.s4 },
  column: { "--layout-page-width": layout.readingWidth, "--layout-section-gap": space.s8 },
  sections: { display: "flex", flexDirection: "column", gap: layout.sectionGap, minWidth: 0 },
  hidden: { visibility: "hidden" },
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

/** An opened page keeps its drafts and its place while another one shows. */
function RetainedPage({
  item: { id, label, content },
  active,
  titled,
  takesFocus,
  onFocusTaken,
}: {
  item: SettingsItem;
  active: boolean;
  titled: boolean;
  takesFocus: boolean;
  onFocusTaken?: () => void;
}) {
  const [opened, setOpened] = useState(active);
  if (active && !opened) setOpened(true);
  const page = useRef<HTMLDivElement>(null);
  const visible = useContentVisible();
  useFieldVisibility(page, active);
  useLayoutEffect(() => {
    const element = page.current;
    if (!element || !visible || !active || !takesFocus) return;
    if (!element.contains(element.ownerDocument.activeElement)) {
      element.focus({ preventScroll: true });
    }
    onFocusTaken?.();
  }, [active, onFocusTaken, takesFocus, visible]);

  return (
    <Tabs.Panel
      ref={page}
      value={id}
      aria-label={label}
      keepMounted={opened}
      hidden={false}
      aria-hidden={!active || undefined}
      {...stylex.props(
        focusBar.pane,
        panelViewport.scroller,
        panelViewport.edge,
        styles.page,
        !active && styles.hidden,
      )}
    >
      <ContentVisibility visible={active}>
        <HeadingLevel value={1}>
          <Panel
            label={label}
            header={
              <PanelTitle size="md" className={titled ? undefined : "sr-only"}>
                {label}
              </PanelTitle>
            }
            {...stylex.props(styles.column)}
          >
            <div {...stylex.props(styles.sections)}>{content}</div>
          </Panel>
        </HeadingLevel>
      </ContentVisibility>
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
        onValueChange={(next: string) => onOpen(next)}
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
        <AgentDrawerSurface
          ref={rail}
          data-settings-rail=""
          inert={covering !== undefined}
          onKeyDown={(event: KeyboardEvent) => {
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
          {...stylex.props(styles.rail, compact && styles.compactPart, covering && styles.hidden)}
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
        </AgentDrawerSurface>
        <div
          className={clsx(
            "agent-workspace-surface",
            stylex.props(
              focusBar.surface,
              styles.pages,
              compact ? styles.compactPart : styles.seam,
              activeId === undefined && styles.hidden,
            ).className,
          )}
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
        </div>
      </Tabs>
    </div>
  );
}
