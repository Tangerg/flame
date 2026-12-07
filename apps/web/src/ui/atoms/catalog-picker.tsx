import * as stylex from "@stylexjs/stylex";
import {
  type ComponentProps,
  type ReactElement,
  type ReactNode,
  type Ref,
  type RefObject,
  useEffect,
  useRef,
  useState,
} from "react";
import { MENU_SURFACE, SearchField } from "@flame/ui";
import { clsx } from "clsx";
import { color, edge, layout, radius, space, surface, type, weight } from "@flame/ui/tokens.stylex";
import { Combobox as ComboboxPrimitive } from "@base-ui/react/combobox";
import { Icon } from "@/ui/icons/index";
import { dress } from "@flame/ui/button";
import { Popover } from "@flame/ui";
import { floatingRow } from "@flame/ui";
import { guardComboboxEnter } from "@flame/ui";
import { searchWithWordSegmentation } from "@/lib/i18n/searchWords";

const styles = stylex.create({
  content: { display: "flex", flex: 1, minHeight: 0, flexDirection: "column", gap: space.s1 },
  hideWhenEmpty: { display: { default: null, ":empty": "none" } },
  // The glyph shares the option rows' text inset, so search and rows read as one column.
  searchBox: {
    flexShrink: 0,
    paddingInline: `calc(${space.s2} - ${edge.control})`,
    borderRadius: `var(--catalog-search-radius, ${radius.field})`,
  },

  row: { cursor: "default", userSelect: "none" },
  rowText: { minWidth: 0 },
  rowLine: { display: "flex", minWidth: 0, alignItems: "baseline", columnGap: space.s1_5 },
  captionedLine: { flexWrap: "wrap", rowGap: space.s0_5 },
  fitRowText: { maxInlineSize: "100%" },
  caption: { flexShrink: 0, color: color.fgFaint },
  mark: { color: color.accentText },

  popup: {
    "--catalog-search-radius": radius.menu,
    display: "flex",
    maxWidth: "var(--available-width)",
    flexDirection: "column",
    overflow: "hidden",
  },
  stackedPopup: {
    maxHeight: "min(480px, var(--available-height))",
    width: "300px",
  },
  rankedPopup: {
    width: "400px",
    maxHeight: "min(320px, var(--available-height))",
  },
  empty: {
    paddingInline: space.s2,
    paddingBlock: space.s6,
    textAlign: "center",
    color: color.fgFaint,
  },
  list: {
    minHeight: 0,
    flex: 1,
    overflowY: "auto",
    overscrollBehavior: "contain",
    scrollPaddingBlock: layout.menuInset,
  },
  hideWhenListEmpty: { display: { default: null, ":is([data-empty])": "none" } },
  groupedList: {
    display: "flex",
    flexDirection: "column",
    gap: space.s1_5,
  },
  group: {
    display: "flex",
    flexDirection: "column",
    flexShrink: 0,
    gap: space.s0_5,
  },
  groupLabel: {
    display: "flex",
    alignItems: "center",
    gap: space.s2,
    paddingInline: space.s2,
    paddingBlock: `${space.s1_5} ${space.s1}`,
    color: color.fgFaint,
    fontWeight: weight.medium,
    userSelect: "none",
  },
  footer: { flexShrink: 0, minWidth: 0, padding: space.s1 },
  optionPreview: {
    display: "flex",
    alignItems: "center",
    gap: space.s2,
    flexShrink: 0,
    minBlockSize: "var(--control-height-xs)",
    minInlineSize: 0,
    marginBlockStart: space.s1,
    paddingInline: space.s3,
  },
  optionSummary: {
    flex: "1 1 auto",
    minInlineSize: 0,
    color: color.fgMuted,
    overflowWrap: "anywhere",
  },
  feedback: { display: "grid", gap: space.s1, paddingInline: space.s1 },
  rowCurrent: {
    backgroundColor: {
      default: surface.selected,
      ":is([data-highlighted]):not(:disabled, [aria-disabled=true], [data-disabled])":
        surface.selectedHover,
    },
  },
});

interface CatalogPickerItem {
  id: string;
  label: string;
  leading?: ReactNode;
  keywords?: readonly string[];
  active?: boolean;
  caption?: string;
  summary?: string;
}

export interface CatalogPickerGroup {
  id: string;
  label: string;
  items: CatalogPickerItem[];
}

function rankedSearchItems(
  groups: CatalogPickerGroup[],
  query: string,
  contains: (name: string, term: string) => boolean,
) {
  const terms = query.split(/\s+/u);
  const exactQuery = terms.join(" ").toLocaleLowerCase();
  const items = groups.flatMap((group) => group.items);
  return searchWithWordSegmentation(terms, (searchTerms) => {
    const exact: CatalogPickerItem[] = [];
    const partial: CatalogPickerItem[] = [];
    for (const item of items) {
      const names = [item.label, ...(item.keywords ?? [])];
      if (names.some((name) => name.toLocaleLowerCase() === exactQuery)) {
        exact.push(item);
      } else if (searchTerms.every((term) => names.some((name) => contains(name, term)))) {
        partial.push(item);
      }
    }
    return [...exact, ...partial];
  });
}

function useCatalogSearch(groups: CatalogPickerGroup[]) {
  const [query, setQuery] = useState("");
  const { contains } = ComboboxPrimitive.useFilter();
  const trimmedQuery = query.trim();
  const searching = trimmedQuery.length > 0;
  const items = searching ? rankedSearchItems(groups, trimmedQuery, contains) : groups;
  return { query, setQuery, searching, items };
}

interface CatalogSurfaceProps {
  label: string;
  placeholder: string;
  emptyLabel: ReactNode;
  clearLabel: string;
  onSelect: (item: CatalogPickerItem) => void;
  className?: string;
  contentClassName?: string;
  trigger?: ReactElement;
  side?: "top" | "bottom" | "left" | "right";
  align?: "start" | "center" | "end";
}

function CatalogTrigger({
  trigger,
  label,
  className,
}: {
  trigger?: ReactElement;
  label: string;
  className?: string;
}) {
  if (trigger) return <Popover.Trigger render={trigger} />;
  const trig = stylex.props(dress({ variant: "ghost", size: "icon-sm" }));
  return (
    <Popover.Trigger
      aria-label={label}
      title={label}
      data-slot="button"
      data-variant="ghost"
      {...trig}
      className={clsx(trig.className, className)}
    >
      <Icon name="plus" size="sm" />
    </Popover.Trigger>
  );
}

function CatalogSearch({
  placeholder,
  clearLabel,
  onClear,
  ring,
  ref,
  listRef,
}: {
  placeholder: string;
  clearLabel: string;
  onClear: () => void;
  ring: boolean;
  ref?: Ref<HTMLInputElement>;
  listRef: RefObject<HTMLDivElement | null>;
}) {
  return (
    <ComboboxPrimitive.Input
      ref={ref}
      onKeyDown={(event) => guardComboboxEnter(event, listRef.current)}
      render={({ defaultValue: _defaultValue, ...input }) => (
        <SearchField
          {...input}
          aria-label={placeholder}
          placeholder={placeholder}
          value={"value" in input && typeof input.value === "string" ? input.value : ""}
          onClear={onClear}
          clearLabel={clearLabel}
          ring={ring}
          styles={styles.searchBox}
        />
      )}
    />
  );
}

function CatalogRow(item: CatalogPickerItem, groupLabel?: string) {
  const caption = item.caption === groupLabel ? undefined : item.caption;
  return (
    <ComboboxPrimitive.Item
      key={item.id}
      value={item}
      title={item.label}
      aria-description={item.summary}
      aria-current={item.active || undefined}
      data-current={item.active ? "" : undefined}
      {...stylex.props(
        floatingRow(item.leading ? "pick" : "pickPlain", "md"),
        styles.row,
        item.active && styles.rowCurrent,
      )}
    >
      {item.leading}
      <span {...stylex.props(styles.rowText)}>
        <span {...stylex.props(styles.rowLine, caption ? styles.captionedLine : undefined)}>
          <span {...stylex.props(styles.fitRowText)}>{item.label}</span>
          {caption && (
            <span {...stylex.props(styles.caption, styles.fitRowText, type.uiXs)}>{caption}</span>
          )}
        </span>
      </span>
      {item.active ? <Icon name="check" size="xs" {...stylex.props(styles.mark)} /> : <span />}
    </ComboboxPrimitive.Item>
  );
}

function CatalogGroup({ group }: { group: CatalogPickerGroup }) {
  return (
    <ComboboxPrimitive.Group items={group.items} {...stylex.props(styles.group)}>
      <ComboboxPrimitive.GroupLabel {...stylex.props(styles.groupLabel, type.uiXs)}>
        {group.label}
      </ComboboxPrimitive.GroupLabel>
      <ComboboxPrimitive.Collection>
        {(item: CatalogPickerItem) => CatalogRow(item, group.label)}
      </ComboboxPrimitive.Collection>
    </ComboboxPrimitive.Group>
  );
}

function CatalogResults({
  label,
  emptyLabel,
  searching,
  listRef,
}: {
  label: string;
  emptyLabel: ReactNode;
  searching: boolean;
  listRef: RefObject<HTMLDivElement | null>;
}) {
  return (
    <>
      <ComboboxPrimitive.Empty {...stylex.props(styles.empty, styles.hideWhenEmpty, type.uiSm)}>
        {emptyLabel}
      </ComboboxPrimitive.Empty>
      <ComboboxPrimitive.List
        ref={listRef}
        aria-label={label}
        {...stylex.props(styles.list, styles.groupedList, styles.hideWhenListEmpty)}
      >
        {searching
          ? (item: CatalogPickerItem) => CatalogRow(item)
          : (group: CatalogPickerGroup) => <CatalogGroup key={group.id} group={group} />}
      </ComboboxPrimitive.List>
    </>
  );
}

export function CatalogList({
  groups,
  label,
  placeholder,
  emptyLabel,
  clearLabel,
  onSelect,
  inputRef,
  searchRing = true,
}: Pick<CatalogSurfaceProps, "label" | "placeholder" | "emptyLabel" | "clearLabel" | "onSelect"> & {
  groups: CatalogPickerGroup[];
  inputRef?: Ref<HTMLInputElement>;
  searchRing?: boolean;
}) {
  const { query, setQuery, searching, items } = useCatalogSearch(groups);
  const listRef = useRef<HTMLDivElement>(null);
  return (
    <ComboboxPrimitive.Root<CatalogPickerItem>
      items={items}
      filter={null}
      value={null}
      inputValue={query}
      onInputValueChange={setQuery}
      onValueChange={(item) => {
        if (item) onSelect(item);
      }}
      itemToStringLabel={(item) => item.label}
      autoHighlight
      inline
      open
    >
      <div {...stylex.props(styles.content)}>
        <CatalogSearch
          ref={inputRef}
          listRef={listRef}
          placeholder={placeholder}
          clearLabel={clearLabel}
          onClear={() => setQuery("")}
          ring={searchRing}
        />
        <CatalogResults
          label={label}
          emptyLabel={emptyLabel}
          searching={searching}
          listRef={listRef}
        />
      </div>
    </ComboboxPrimitive.Root>
  );
}

export function CatalogPicker({
  groups,
  label,
  placeholder,
  emptyLabel,
  clearLabel,
  onSelect,
  className,
  contentClassName,
  trigger,
  side = "bottom",
  align = "end",
}: CatalogSurfaceProps & { groups: CatalogPickerGroup[] }) {
  const [open, setOpen] = useState(false);
  const selection = useRef<{ deliver: (() => void) | undefined } | null>(null);

  return (
    <Popover.Root
      open={open}
      onOpenChange={(nextOpen) => {
        setOpen(nextOpen);
        if (nextOpen) selection.current = null;
      }}
      onOpenChangeComplete={(open) => {
        if (open) return;
        // Keep the selection marker: Base UI may settle focus after this delivery.
        const select = selection.current?.deliver;
        if (selection.current) selection.current.deliver = undefined;
        select?.();
      }}
    >
      <CatalogTrigger trigger={trigger} label={label} className={className} />

      <Popover.Content
        aria-label={label}
        finalFocus={() => selection.current === null}
        align={align}
        side={side}
        sideOffset={6}
        className={clsx(
          stylex.props(MENU_SURFACE.content, styles.popup, styles.stackedPopup).className,
          contentClassName,
        )}
      >
        <CatalogList
          groups={groups}
          label={label}
          placeholder={placeholder}
          emptyLabel={emptyLabel}
          clearLabel={clearLabel}
          searchRing={false}
          onSelect={(item) => {
            selection.current = { deliver: () => onSelect(item) };
            setOpen(false);
          }}
        />
      </Popover.Content>
    </Popover.Root>
  );
}

export function RankedCatalogPicker({
  anchor,
  popupRef,
  onOpenChange,
  finalFocus,
  groups,
  renderPreviewAction,
  feedback,
  footer,
  label,
  placeholder,
  emptyLabel,
  clearLabel,
  onSelect,
  className,
  contentClassName,
  trigger,
  side = "bottom",
  align = "end",
}: CatalogSurfaceProps &
  Pick<ComponentProps<typeof Popover.Content>, "anchor" | "finalFocus"> & {
    popupRef?: Ref<HTMLDivElement>;
    onOpenChange?: (open: boolean) => void;
    groups: CatalogPickerGroup[];
    renderPreviewAction?: (item: CatalogPickerItem) => ReactNode;
    feedback?: ReactNode;
    footer?: ReactNode;
  }) {
  const [open, setOpen] = useState(false);
  const { query, setQuery, searching, items } = useCatalogSearch(groups);
  const listRef = useRef<HTMLDivElement>(null);
  const searchRef = useRef<HTMLInputElement>(null);
  const [highlightedId, setHighlightedId] = useState<string>();
  const options = items.flatMap((item) => ("items" in item ? item.items : [item]));
  const preview =
    options.find((item) => item.id === highlightedId) ??
    (searching ? undefined : options.find((item) => item.active));
  const previewAction = preview && renderPreviewAction?.(preview);

  const clearSearch = () => {
    searchRef.current?.focus();
    setQuery("");
  };
  useEffect(() => {
    if (!open || searching) return;
    const frame = requestAnimationFrame(() =>
      listRef.current?.querySelector("[data-current]")?.scrollIntoView({ block: "nearest" }),
    );
    return () => cancelAnimationFrame(frame);
  }, [open, searching, groups]);

  return (
    <Popover.Root
      open={open}
      onOpenChange={(nextOpen) => {
        setOpen(nextOpen);
        onOpenChange?.(nextOpen);
        setQuery("");
        setHighlightedId(undefined);
      }}
    >
      <CatalogTrigger trigger={trigger} label={label} className={className} />

      <Popover.Content
        ref={popupRef}
        anchor={anchor}
        initialFocus={searchRef}
        finalFocus={finalFocus}
        aria-label={label}
        align={align}
        side={side}
        sideOffset={8}
        className={clsx(
          stylex.props(MENU_SURFACE.content, styles.popup, styles.rankedPopup).className,
          contentClassName,
        )}
      >
        <ComboboxPrimitive.Root<CatalogPickerItem>
          items={items}
          filter={null}
          value={null}
          inputValue={query}
          onInputValueChange={setQuery}
          onItemHighlighted={(item) => {
            if (item) setHighlightedId(item.id);
          }}
          onValueChange={(item) => {
            if (!item) return;
            onSelect(item);
            setOpen(false);
          }}
          itemToStringLabel={(item) => item.label}
          autoHighlight
          inline
          open
        >
          <div {...stylex.props(styles.content)}>
            <CatalogSearch
              ref={searchRef}
              listRef={listRef}
              placeholder={placeholder}
              clearLabel={clearLabel}
              onClear={clearSearch}
              ring={false}
            />
            <div {...stylex.props(styles.feedback, styles.hideWhenEmpty)}>{feedback}</div>
            <CatalogResults
              label={label}
              emptyLabel={emptyLabel}
              searching={searching}
              listRef={listRef}
            />
          </div>
          {(previewAction || options.some((item) => item.summary)) && (
            <div {...stylex.props(styles.optionPreview)}>
              <span {...stylex.props(styles.optionSummary, type.uiXs)}>{preview?.summary}</span>
              {previewAction}
            </div>
          )}
          {footer && <div {...stylex.props(styles.footer)}>{footer}</div>}
        </ComboboxPrimitive.Root>
      </Popover.Content>
    </Popover.Root>
  );
}
