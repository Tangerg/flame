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
import { SearchField, ButtonPrimitive } from "@flame/ui";
import { clsx } from "clsx";
import { color, motion, radius, space, surface, type, weight } from "@flame/ui/tokens.stylex";
import { Combobox as ComboboxPrimitive } from "@base-ui/react/combobox";
import { Icon } from "@/ui/icons/index";
import { dress } from "@flame/ui/button";
import { Popover } from "@flame/ui";
import { floatingRow } from "@flame/ui";
import { guardComboboxEnter } from "@flame/ui";

const styles = stylex.create({
  content: { display: "flex", flex: 1, minHeight: 0, flexDirection: "column", gap: space.s1 },
  hideWhenEmpty: { display: { default: null, ":empty": "none" } },
  // The glyph shares the option rows' text inset, so search and rows read as one column.
  searchBox: { flexShrink: 0, paddingInline: space.s2 },

  row: { cursor: "default", userSelect: "none" },
  rowText: { minWidth: 0 },
  rowLine: { display: "flex", minWidth: 0, alignItems: "baseline", columnGap: space.s1_5 },
  captionedLine: { flexWrap: "wrap", rowGap: space.s0_5 },
  fitRowText: { maxInlineSize: "100%" },
  caption: { flexShrink: 0, color: color.fgFaint },
  description: { display: "block", color: color.fgMuted },
  mark: { color: color.accentText },

  stackedPopup: {
    display: "flex",
    maxHeight: "min(420px, var(--available-height))",
    width: "300px",
    maxWidth: "var(--available-width)",
    flexDirection: "column",
    overflow: "hidden",
    padding: space.s1,
  },
  splitPopup: {
    display: "flex",
    width: "400px",
    maxWidth: "var(--available-width)",
    maxHeight: "var(--available-height)",
    flexDirection: "column",
    overflow: "hidden",
  },
  empty: {
    paddingInline: space.s2,
    paddingBlock: space.s6,
    textAlign: "center",
    color: color.fgFaint,
  },
  emptySplit: {
    flex: 1,
    paddingInline: space.s3,
    paddingBlock: space.s6,
    textAlign: "center",
    color: color.fgFaint,
  },
  list: {
    minHeight: 0,
    flex: 1,
    overflowY: "auto",
    overscrollBehavior: "contain",
    scrollPaddingBlock: space.s1,
  },
  listInset: { minWidth: 0, padding: space.s1 },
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
  groupCount: { marginLeft: "auto", fontVariantNumeric: "tabular-nums" },

  rail: {
    display: "flex",
    flexShrink: 0,
    flexDirection: "column",
    gap: space.s0_5,
    overflowY: "auto",
    scrollbarWidth: "none",
    padding: space.s1,
  },
  railBody: { display: "flex", maxHeight: "min(280px, var(--available-height))", minHeight: 0 },
  railColumn: { display: "flex", minWidth: 0, minHeight: 0, flex: 1, flexDirection: "column" },
  railFooter: { flexShrink: 0, minWidth: 0, padding: space.s2 },
  railHead: {
    display: "flex",
    flexShrink: 0,
    alignItems: "center",
    gap: space.s2,
    // Same inset as the option list (listInset), so the search fill lines up
    // with option fills and its glyph with the option marks.
    paddingInline: space.s1,
    paddingTop: space.s2,
    paddingBottom: space.s1,
  },
  railFeedback: { display: "grid", gap: space.s1, paddingInline: space.s1 },
  rowCurrent: {
    backgroundColor: {
      default: surface.selected,
      ":is([data-highlighted]):not(:disabled, [aria-disabled=true], [data-disabled])":
        surface.selectedHover,
    },
  },
  railRow: {
    display: "grid",
    height: space.s8,
    width: space.s8,
    placeItems: "center",
    borderRadius: radius.sm,
    transitionProperty: "color, background-color",
    transitionDuration: motion.color,
    transitionTimingFunction: motion.easeState,
  },
  railRowOn: {
    backgroundColor: { default: surface.selected, ":hover": surface.selectedHover },
    color: color.fg,
  },
  railRowOff: {
    color: { default: color.fgMuted, ":hover": color.fg },
    backgroundColor: { default: null, ":hover": surface.hover },
  },
});

interface CatalogPickerItem {
  id: string;
  label: string;
  leading?: ReactNode;
  description?: string;
  keywords?: readonly string[];
  active?: boolean;
  caption?: string;
  title?: string;
}

export interface CatalogPickerGroup {
  id: string;
  label: string;
  leading?: ReactNode;
  count?: number;
  items: CatalogPickerItem[];
}

function railSearchItems(groups: CatalogPickerGroup[], normalizedQuery: string) {
  const uniqueItems = new Map(
    groups.flatMap((group) => group.items).map((item) => [item.id, item]),
  );
  const exact: CatalogPickerItem[] = [];
  const remaining: CatalogPickerItem[] = [];
  for (const item of uniqueItems.values()) {
    const names = [item.label, ...(item.keywords ?? [])];
    const matches = names.some((name) => name.toLocaleLowerCase() === normalizedQuery);
    (matches ? exact : remaining).push(item);
  }
  return [...exact, ...remaining];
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

function CatalogRow(item: CatalogPickerItem, groupLabel?: string, size: "sm" | "md" = "sm") {
  const caption = item.caption === groupLabel ? undefined : item.caption;
  return (
    <ComboboxPrimitive.Item
      key={item.id}
      value={item}
      title={item.title ?? item.label}
      aria-current={item.active || undefined}
      data-current={item.active ? "" : undefined}
      {...stylex.props(
        floatingRow(item.leading ? "pick" : "pickPlain", item.description ? "lg" : size),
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
        {item.description && (
          <span {...stylex.props(styles.description, type.uiXs)}>{item.description}</span>
        )}
      </span>
      {item.active ? <Icon name="check" size="xs" {...stylex.props(styles.mark)} /> : <span />}
    </ComboboxPrimitive.Item>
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
  const [query, setQuery] = useState("");
  const listRef = useRef<HTMLDivElement>(null);
  return (
    <ComboboxPrimitive.Root<CatalogPickerItem>
      items={groups}
      value={null}
      inputValue={query}
      onInputValueChange={setQuery}
      onValueChange={(item) => {
        if (item) onSelect(item);
      }}
      itemToStringLabel={(item) => [item.label, ...(item.keywords ?? [])].join(" ")}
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
        <ComboboxPrimitive.Empty
          className={stylex.props(styles.empty, styles.hideWhenEmpty, type.uiSm).className}
        >
          {emptyLabel}
        </ComboboxPrimitive.Empty>
        <ComboboxPrimitive.List
          ref={listRef}
          aria-label={label}
          {...stylex.props(styles.list, styles.groupedList, styles.hideWhenListEmpty)}
        >
          {(group: CatalogPickerGroup) => (
            <ComboboxPrimitive.Group
              key={group.id}
              items={group.items}
              {...stylex.props(styles.group)}
            >
              <ComboboxPrimitive.GroupLabel {...stylex.props(styles.groupLabel, type.uiXs)}>
                {group.leading}
                <span>{group.label}</span>
                {group.count !== undefined && (
                  <span {...stylex.props(styles.groupCount)}>{group.count}</span>
                )}
              </ComboboxPrimitive.GroupLabel>
              <ComboboxPrimitive.Collection>
                {(item: CatalogPickerItem) => CatalogRow(item, undefined, "md")}
              </ComboboxPrimitive.Collection>
            </ComboboxPrimitive.Group>
          )}
        </ComboboxPrimitive.List>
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
        className={clsx(stylex.props(styles.stackedPopup).className, contentClassName)}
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

type CatalogFooterState = {
  searchMiss: boolean;
  clearSearch: () => void;
};

function RailCatalogFooter({
  searching,
  clearSearch,
  render,
}: {
  searching: boolean;
  clearSearch: () => void;
  render: (state: CatalogFooterState) => ReactNode;
}) {
  const filteredItems = ComboboxPrimitive.useFilteredItems<CatalogPickerItem>();
  return (
    <div {...stylex.props(styles.railFooter)}>
      {render({ searchMiss: searching && filteredItems.length === 0, clearSearch })}
    </div>
  );
}

export function RailCatalogPicker({
  anchor,
  popupRef,
  onOpenChange,
  finalFocus,
  groups,
  openAtGroupId,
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
    openAtGroupId?: string;
    feedback?: ReactNode;
    footer?: (state: CatalogFooterState) => ReactNode;
  }) {
  const [open, setOpen] = useState(false);
  const [query, setQuery] = useState("");
  const [groupId, setGroupId] = useState<string | undefined>(openAtGroupId);
  const listRef = useRef<HTMLDivElement>(null);
  const searchRef = useRef<HTMLInputElement>(null);

  const clearSearch = () => {
    searchRef.current?.focus();
    setQuery("");
  };
  const normalizedQuery = query.trim().toLocaleLowerCase();
  const searching = normalizedQuery.length > 0;
  const active =
    groups.find((group) => group.id === groupId) ??
    groups.find((group) => group.id === openAtGroupId) ??
    groups[0];
  const items = searching ? railSearchItems(groups, normalizedQuery) : (active?.items ?? []);

  useEffect(() => {
    if (!open) return;
    const frame = requestAnimationFrame(() => searchRef.current?.focus());
    return () => cancelAnimationFrame(frame);
  }, [open]);

  useEffect(() => {
    if (!open) return;
    const frame = requestAnimationFrame(() =>
      listRef.current?.querySelector("[data-current]")?.scrollIntoView({ block: "center" }),
    );
    return () => cancelAnimationFrame(frame);
  }, [open, groupId]);

  return (
    <Popover.Root
      open={open}
      onOpenChange={(nextOpen) => {
        setOpen(nextOpen);
        onOpenChange?.(nextOpen);
        if (nextOpen) setGroupId(openAtGroupId);
        setQuery("");
      }}
    >
      <CatalogTrigger trigger={trigger} label={label} className={className} />

      <Popover.Content
        ref={popupRef}
        anchor={anchor}
        finalFocus={finalFocus}
        aria-label={label}
        align={align}
        side={side}
        sideOffset={8}
        className={clsx(stylex.props(styles.splitPopup).className, contentClassName)}
      >
        <ComboboxPrimitive.Root<CatalogPickerItem>
          items={items}
          value={null}
          inputValue={query}
          onInputValueChange={setQuery}
          onValueChange={(item) => {
            if (!item) return;
            onSelect(item);
            setOpen(false);
          }}
          itemToStringLabel={(item) => [item.label, ...(item.keywords ?? [])].join(" ")}
          autoHighlight
          inline
          open
        >
          <div data-slot="catalog-body" {...stylex.props(styles.railBody)}>
            {!searching && groups.length > 1 && (
              <div {...stylex.props(styles.rail)}>
                {groups.map((group) => (
                  <ButtonPrimitive
                    key={group.id}
                    aria-pressed={group.id === active?.id}
                    aria-label={group.label}
                    title={group.label}
                    onClick={() => {
                      setGroupId(group.id);
                    }}
                    className={
                      stylex.props(
                        styles.railRow,
                        group.id === active?.id ? styles.railRowOn : styles.railRowOff,
                      ).className
                    }
                  >
                    {group.leading}
                  </ButtonPrimitive>
                ))}
              </div>
            )}

            <div {...stylex.props(styles.railColumn)}>
              <div {...stylex.props(styles.railHead)}>
                <CatalogSearch
                  ref={searchRef}
                  listRef={listRef}
                  placeholder={placeholder}
                  clearLabel={clearLabel}
                  onClear={clearSearch}
                  ring={false}
                />
              </div>
              <div {...stylex.props(styles.railFeedback, styles.hideWhenEmpty)}>{feedback}</div>
              <ComboboxPrimitive.Empty
                className={
                  stylex.props(styles.emptySplit, styles.hideWhenEmpty, type.uiSm).className
                }
              >
                {emptyLabel}
              </ComboboxPrimitive.Empty>
              <ComboboxPrimitive.List
                ref={listRef}
                className={
                  stylex.props(styles.hideWhenListEmpty, styles.list, styles.listInset).className
                }
              >
                {(item: CatalogPickerItem) =>
                  CatalogRow(item, searching ? undefined : active?.label)
                }
              </ComboboxPrimitive.List>
            </div>
          </div>
          {footer && (
            <RailCatalogFooter searching={searching} clearSearch={clearSearch} render={footer} />
          )}
        </ComboboxPrimitive.Root>
      </Popover.Content>
    </Popover.Root>
  );
}
