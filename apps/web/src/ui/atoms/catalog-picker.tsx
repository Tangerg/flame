import * as stylex from "@stylexjs/stylex";
import {
  type ComponentProps,
  type KeyboardEvent,
  type ReactElement,
  type ReactNode,
  type Ref,
  type RefObject,
  useEffect,
  useId,
  useLayoutEffect,
  useRef,
  useState,
} from "react";
import {
  Button,
  floatingRow,
  guardComboboxEnter,
  isImeKey,
  MENU_SURFACE,
  Popover,
  SearchField,
  Tooltip,
  type OverlayPlacement,
} from "@flame/ui";
import { clsx } from "clsx";
import { color, layout, radius, space, surface, type, weight } from "@flame/ui/tokens.stylex";
import { Combobox as ComboboxPrimitive } from "@base-ui/react/combobox";
import { GridList, GridListHeader, GridListItem, GridListSection } from "react-aria-components";
import { Icon } from "@/ui/icons/index";
import { searchWithWordSegmentation } from "@/lib/i18n/searchWords";

const styles = stylex.create({
  content: { display: "flex", flex: 1, minHeight: 0, flexDirection: "column", gap: space.s1 },
  hideWhenEmpty: { display: { default: null, ":empty": "none" } },
  searchBox: { flexShrink: 0 },
  searchGroup: {
    height: "max(var(--control-height-md), var(--control-target-min))",
    borderRadius: radius.menu,
  },
  searchIcon: { marginInlineStart: space.s2 },
  plainSearchInput: {
    paddingInlineStart: `calc(${space.s2} - var(--field-border-width, var(--border-width)))`,
  },

  row: { cursor: "default", userSelect: "none" },
  rowText: { minWidth: 0 },
  rowLine: { display: "flex", minWidth: 0, alignItems: "baseline", columnGap: space.s1_5 },
  captionedLine: { flexWrap: "wrap", rowGap: space.s0_5 },
  fitRowText: { maxInlineSize: "100%" },
  caption: { flexShrink: 0, color: color.foregroundFaint },
  mark: { color: color.accentSoftForeground },

  popup: {
    display: "flex",
    maxWidth: "var(--available-width)",
    flexDirection: "column",
    overflow: "hidden",
  },
  stackedPopup: {
    maxHeight: "min(38rem, var(--available-height))",
    width: "300px",
  },
  rankedPopup: {
    "--menu-item-radius": `max(0px, calc(${radius.floatingPanel} - ${space.s2}))`,
    width: "336px",
    maxHeight: "min(320px, var(--available-height))",
    borderRadius: radius.floatingPanel,
    padding: space.s2,
  },
  rankedBody: {
    display: { default: "flex", ":is([hidden])": "none" },
    flex: 1,
    flexDirection: "column",
    gap: space.s1,
    minHeight: 0,
  },
  empty: {
    paddingInline: space.s2,
    paddingBlock: space.s6,
    textAlign: "center",
    color: color.foregroundFaint,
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
    color: color.foregroundFaint,
    fontWeight: weight.medium,
    userSelect: "none",
  },
  rankedItem: {
    "--button-radius": radius.menu,
    display: "grid",
    gridTemplateColumns: "minmax(0, 1fr) auto",
    alignItems: "center",
    columnGap: space.s1,
  },
  modelChoice: {
    fontFamily: "inherit",
    backgroundColor: {
      "@media (hover: hover)": { ":hover": surface.default },
      ':is([aria-current="true"])': surface.selected,
    },
  },
  modelDetailsAction: { color: color.muted, marginInlineEnd: space.s1 },
  optionWarning: { display: "block", color: color.muted },
  footer: {
    "--ghost-hang": 0,
    "--button-radius": `max(0px, calc(${radius.menu} - ${space.s1}))`,
    display: "flex",
    alignItems: "center",
    justifyContent: "space-between",
    flexWrap: "wrap",
    gap: space.s2,
    flexShrink: 0,
    minInlineSize: 0,
    padding: space.s1,
  },
  detailHeader: {
    display: "flex",
    alignItems: "center",
    gap: space.s2,
    flexShrink: 0,
    padding: space.s1,
  },
  detailTitle: { margin: 0, fontWeight: weight.medium, overflowWrap: "anywhere" },
  detailBody: {
    flex: 1,
    minHeight: 0,
    overflowY: "auto",
    overscrollBehavior: "contain",
    paddingInline: space.s2,
    paddingBlock: space.s1,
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
  warning?: string;
  detailsLabel?: string;
}

export interface CatalogPickerGroup {
  id: string;
  label?: string;
  items: CatalogPickerItem[];
}

interface CatalogPickerDetails {
  title: string;
  body: ReactNode;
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
  placement?: OverlayPlacement;
}

// A direct child of Popover, so the root makes it the trigger.
function catalogTrigger(trigger: ReactElement | undefined, label: string, className?: string) {
  return (
    trigger ?? (
      <Button
        aria-label={label}
        title={label}
        variant="ghost"
        isIconOnly
        size="sm"
        className={className}
      >
        <Icon name="plus" size="sm" />
      </Button>
    )
  );
}

function CatalogSearchField({
  placeholder,
  clearLabel,
  value,
  input,
  showIcon = true,
  onClear,
  onValueChange,
}: {
  placeholder: string;
  clearLabel: string;
  value: string;
  input: ComponentProps<typeof SearchField.Input>;
  showIcon?: boolean;
  onClear?: () => void;
  onValueChange?: (value: string) => void;
}) {
  return (
    <SearchField
      variant="secondary"
      value={value}
      onClear={onClear}
      onValueChange={onValueChange}
      {...stylex.props(styles.searchBox)}
    >
      <SearchField.Group {...stylex.props(styles.searchGroup)}>
        {showIcon && <SearchField.SearchIcon {...stylex.props(styles.searchIcon)} />}
        <SearchField.Input
          {...input}
          aria-label={placeholder}
          placeholder={placeholder}
          className={clsx(
            input.className,
            stylex.props(!showIcon && styles.plainSearchInput).className,
          )}
        />
        <SearchField.ClearButton aria-label={clearLabel} />
      </SearchField.Group>
    </SearchField>
  );
}

function CatalogSearch({
  placeholder,
  clearLabel,
  onClear,
  ref,
  listRef,
}: {
  placeholder: string;
  clearLabel: string;
  onClear: () => void;
  ref?: Ref<HTMLInputElement>;
  listRef: RefObject<HTMLDivElement | null>;
}) {
  return (
    <ComboboxPrimitive.Input
      ref={ref}
      onKeyDown={(event) => guardComboboxEnter(event, listRef.current)}
      render={({ defaultValue: _defaultValue, ...input }) => (
        <CatalogSearchField
          placeholder={placeholder}
          clearLabel={clearLabel}
          value={"value" in input && typeof input.value === "string" ? input.value : ""}
          onClear={onClear}
          input={input}
        />
      )}
    />
  );
}

function CatalogChoiceContents({
  item,
  groupLabel,
}: {
  item: CatalogPickerItem;
  groupLabel?: string;
}) {
  const caption = item.caption === groupLabel ? undefined : item.caption;
  return (
    <>
      {item.leading}
      <span {...stylex.props(styles.rowText)}>
        <span {...stylex.props(styles.rowLine, caption ? styles.captionedLine : undefined)}>
          <span {...stylex.props(styles.fitRowText)}>{item.label}</span>
          {caption && (
            <span {...stylex.props(styles.caption, styles.fitRowText, type.uiXs)}>{caption}</span>
          )}
        </span>
        {item.warning && (
          <span aria-hidden="true" {...stylex.props(styles.optionWarning, type.uiXs)}>
            {item.warning}
          </span>
        )}
      </span>
      {item.active ? <Icon name="check" size="xs" {...stylex.props(styles.mark)} /> : <span />}
    </>
  );
}

function CatalogRow(item: CatalogPickerItem, groupLabel?: string) {
  return (
    <ComboboxPrimitive.Item
      key={item.id}
      value={item}
      title={item.label}
      aria-description={item.warning}
      aria-current={item.active || undefined}
      data-current={item.active ? "" : undefined}
      {...stylex.props(
        floatingRow(item.leading ? "pick" : "pickPlain", "md"),
        styles.row,
        item.active && styles.rowCurrent,
      )}
    >
      <CatalogChoiceContents item={item} groupLabel={groupLabel} />
    </ComboboxPrimitive.Item>
  );
}

function CatalogGroup({ group }: { group: CatalogPickerGroup }) {
  return (
    <ComboboxPrimitive.Group items={group.items} {...stylex.props(styles.group)}>
      {group.label && (
        <ComboboxPrimitive.GroupLabel {...stylex.props(styles.groupLabel, type.uiXs)}>
          {group.label}
        </ComboboxPrimitive.GroupLabel>
      )}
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
}: Pick<CatalogSurfaceProps, "label" | "placeholder" | "emptyLabel" | "clearLabel" | "onSelect"> & {
  groups: CatalogPickerGroup[];
  inputRef?: Ref<HTMLInputElement>;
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
  placement = "bottom end",
}: CatalogSurfaceProps & { groups: CatalogPickerGroup[] }) {
  const [open, setOpen] = useState(false);
  const selection = useRef<{ deliver: (() => void) | undefined } | null>(null);

  return (
    <Popover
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
      {catalogTrigger(trigger, label, className)}

      <Popover.Content
        aria-label={label}
        finalFocus={() => selection.current === null}
        placement={placement}
        offset={6}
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
          onSelect={(item) => {
            selection.current = { deliver: () => onSelect(item) };
            setOpen(false);
          }}
        />
      </Popover.Content>
    </Popover>
  );
}

export function RankedCatalogPicker({
  anchor,
  popupRef,
  onOpenChange,
  finalFocus,
  groups,
  renderDetails,
  backLabel,
  feedback,
  actions,
  label,
  placeholder,
  emptyLabel,
  clearLabel,
  onSelect,
  className,
  contentClassName,
  trigger,
  placement = "bottom end",
}: CatalogSurfaceProps &
  Pick<ComponentProps<typeof Popover.Content>, "anchor" | "finalFocus"> & {
    popupRef: RefObject<HTMLDivElement | null>;
    onOpenChange?: (open: boolean) => void;
    groups: CatalogPickerGroup[];
    renderDetails: (item: CatalogPickerItem) => CatalogPickerDetails | undefined;
    backLabel: string;
    feedback?: ReactNode;
    actions?: ReactNode;
  }) {
  const [open, setOpen] = useState(false);
  const { query, setQuery, searching, items } = useCatalogSearch(groups);
  const listId = useId();
  const listRef = useRef<HTMLDivElement>(null);
  const searchRef = useRef<HTMLInputElement>(null);
  const detailBackRef = useRef<HTMLButtonElement>(null);
  const detailOrigin = useRef<HTMLButtonElement | null>(null);
  const wasShowingDetails = useRef(false);
  const [heldHeight, setHeldHeight] = useState<number>();
  const [details, setDetails] = useState<CatalogPickerDetails>();
  const showingDetails = details !== undefined;
  const showSearchIcon =
    !groups.length || groups.some((group) => group.items.some((item) => item.leading));

  const updateQuery = (value: string) => {
    if (!searching && value.trim() && groups.length > 0) {
      setHeldHeight(popupRef.current?.offsetHeight);
    }
    setQuery(value);
  };
  const choose = (item: CatalogPickerItem) => {
    onSelect(item);
    setOpen(false);
  };
  const navigateFromSearch = (event: KeyboardEvent<HTMLInputElement>) => {
    if (
      isImeKey(event.nativeEvent) ||
      event.ctrlKey ||
      event.metaKey ||
      event.altKey ||
      event.shiftKey
    )
      return;
    if (event.key === "ArrowDown" || event.key === "ArrowUp") {
      const choices = listRef.current?.querySelectorAll<HTMLButtonElement>(
        '[data-slot="catalog-choice"]',
      );
      const choice = event.key === "ArrowDown" ? choices?.[0] : choices?.[choices.length - 1];
      if (choice) {
        event.preventDefault();
        choice.focus();
      }
    }
    if (event.key === "Enter") {
      event.preventDefault();
      event.stopPropagation();
      const first = items[0];
      if (!event.repeat && searching && first && !("items" in first)) choose(first);
    }
  };
  useLayoutEffect(() => {
    if (open && showingDetails) detailBackRef.current?.focus({ preventScroll: true });
    if (open && !showingDetails && wasShowingDetails.current) {
      const target = detailOrigin.current?.isConnected ? detailOrigin.current : searchRef.current;
      target?.focus({ preventScroll: true });
    }
    wasShowingDetails.current = open && showingDetails;
  }, [open, showingDetails]);
  useEffect(() => {
    if (!open || searching) return;
    const frame = requestAnimationFrame(() =>
      listRef.current?.querySelector("[data-current]")?.scrollIntoView({ block: "nearest" }),
    );
    return () => cancelAnimationFrame(frame);
  }, [open, searching, groups]);

  const renderModelItem = (item: CatalogPickerItem, groupLabel?: string) => (
    <GridListItem
      key={item.id}
      id={item.id}
      textValue={item.label}
      focusMode="child"
      allowsArrowNavigation
      {...stylex.props(styles.rankedItem)}
    >
      <button
        type="button"
        data-slot="catalog-choice"
        data-current={item.active ? "" : undefined}
        data-focus-inset=""
        title={item.label}
        aria-current={item.active || undefined}
        aria-description={item.warning}
        onClick={() => choose(item)}
        {...stylex.props(
          floatingRow(item.leading ? "pick" : "pickPlain", "md"),
          styles.modelChoice,
        )}
      >
        <CatalogChoiceContents item={item} groupLabel={groupLabel} />
      </button>
      {item.detailsLabel && (
        <Tooltip>
          <Button
            aria-label={item.detailsLabel}
            variant="ghost"
            isIconOnly
            size="sm"
            {...stylex.props(styles.modelDetailsAction)}
            onClick={(event) => {
              const content = renderDetails(item);
              if (!content) return;
              if (!searching) setHeldHeight(popupRef.current?.offsetHeight);
              detailOrigin.current = event.currentTarget;
              setDetails(content);
            }}
          >
            <Icon name="info" size="sm" />
          </Button>
          <Tooltip.Content>{item.detailsLabel}</Tooltip.Content>
        </Tooltip>
      )}
    </GridListItem>
  );

  return (
    <Popover
      open={open}
      onOpenChange={(nextOpen, event) => {
        if (!nextOpen && event.reason === "escape-key" && showingDetails) {
          event.cancel();
          setDetails(undefined);
          return;
        }
        setOpen(nextOpen);
        onOpenChange?.(nextOpen);
        setQuery("");
        setHeldHeight(undefined);
        setDetails(undefined);
      }}
    >
      {catalogTrigger(trigger, label, className)}

      <Popover.Content
        ref={popupRef}
        anchor={anchor}
        initialFocus={searchRef}
        finalFocus={finalFocus}
        aria-label={label}
        placement={placement}
        style={
          heldHeight && (searching || showingDetails)
            ? { height: `min(${heldHeight}px, var(--available-height))` }
            : undefined
        }
        className={clsx(
          stylex.props(MENU_SURFACE.content, styles.popup, styles.rankedPopup).className,
          contentClassName,
        )}
      >
        <div hidden={showingDetails} {...stylex.props(styles.rankedBody)}>
          <CatalogSearchField
            value={query}
            placeholder={placeholder}
            clearLabel={clearLabel}
            showIcon={showSearchIcon}
            onValueChange={updateQuery}
            input={{
              ref: searchRef,
              "aria-controls": listId,
              onKeyDown: navigateFromSearch,
            }}
          />
          <div {...stylex.props(styles.feedback, styles.hideWhenEmpty)}>{feedback}</div>
          <GridList
            ref={listRef}
            id={listId}
            aria-label={label}
            disallowTypeAhead
            keyboardNavigationBehavior="tab"
            {...stylex.props(styles.list, styles.groupedList)}
            renderEmptyState={() =>
              emptyLabel == null ? null : (
                <div {...stylex.props(styles.empty, type.uiSm)}>{emptyLabel}</div>
              )
            }
          >
            {items.flatMap((item) => {
              if (!("items" in item)) return renderModelItem(item);
              if (!item.label) return item.items.map((model) => renderModelItem(model));
              return (
                <GridListSection key={item.id} id={item.id} {...stylex.props(styles.group)}>
                  <GridListHeader {...stylex.props(styles.groupLabel, type.uiXs)}>
                    {item.label}
                  </GridListHeader>
                  {item.items.map((model) => renderModelItem(model, item.label))}
                </GridListSection>
              );
            })}
          </GridList>
          {actions && <div {...stylex.props(styles.footer)}>{actions}</div>}
        </div>
        {details && (
          <>
            <div {...stylex.props(styles.detailHeader)}>
              <Button
                ref={detailBackRef}
                aria-label={backLabel}
                title={backLabel}
                variant="ghost"
                isIconOnly
                size="sm"
                onClick={() => setDetails(undefined)}
              >
                <Icon name="arrow-left" size="sm" />
              </Button>
              <h2 {...stylex.props(styles.detailTitle, type.uiSm)}>{details.title}</h2>
            </div>
            <div
              role="region"
              aria-label={details.title}
              tabIndex={0}
              data-focus-inset=""
              {...stylex.props(styles.detailBody)}
            >
              {details.body}
            </div>
          </>
        )}
      </Popover.Content>
    </Popover>
  );
}
