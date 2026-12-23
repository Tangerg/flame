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
import { ArrowLeft, Check, CircleInfo, Plus } from "@flame/icons/react";
import { Button } from "./button";
import { floatingRow } from "./option-row";
import { guardComboboxEnter } from "./combobox-enter";
import { isImeKey } from "./keyboard";
import { MENU_SURFACE } from "./control-surface";
import { Popover } from "./popover";
import { SearchField } from "./search-field";
import type { Placement as OverlayPlacement } from "./overlay-placement";
import { clsx } from "clsx";
import { motion } from "motion/react";
import { selectionTransition } from "./selection-motion";
import {
  color,
  layout,
  radius,
  space,
  surface,
  type,
  weight,
} from "./tokens.stylex";
import { Combobox as ComboboxPrimitive } from "@base-ui/react/combobox";
import {
  GridList,
  GridListHeader,
  GridListItem,
  GridListSection,
} from "react-aria-components";
import { Icon } from "./font-scale";
import { searchWithWordSegmentation } from "./search-words";

const hoverOnly = "@media (hover: hover) and (not (any-pointer: coarse))";
const focusedChoiceOrDetails =
  ':has(:focus-visible, [data-slot="button"]:focus)';

const styles = stylex.create({
  content: {
    display: "flex",
    flex: 1,
    minHeight: 0,
    flexDirection: "column",
    gap: space.s1,
  },
  hideWhenEmpty: { display: { default: null, ":empty": "none" } },
  searchBox: { flexShrink: 0 },
  searchGroup: {
    borderRadius: radius.menu,
  },
  searchIcon: { marginInlineStart: space.s2 },

  row: { cursor: "default", userSelect: "none" },
  rowText: { minWidth: 0 },
  rowLine: {
    display: "flex",
    minWidth: 0,
    alignItems: "baseline",
    columnGap: space.s1_5,
  },
  captionedLine: { flexWrap: "wrap", rowGap: space.s0_5 },
  fitRowText: { maxInlineSize: "100%" },
  caption: { flexShrink: 0, color: color.foregroundFaint },
  mark: { flexShrink: 0, color: color.accentSoftForeground },

  popup: {
    "--layout-menu-inset": space.s1_5,
    "--menu-item-radius": `max(0px, calc(${radius.floatingPanel} - ${layout.menuInset}))`,
    display: "flex",
    width: "300px",
    maxWidth: "var(--available-width)",
    flexDirection: "column",
    overflow: "hidden",
    borderRadius: radius.floatingPanel,
  },
  stackedPopup: {
    maxHeight: "min(38rem, var(--available-height))",
  },
  rankedPopup: {
    maxHeight:
      "min(320px + var(--control-target-min), var(--available-height))",
  },
  rankedBody: {
    display: { default: "flex", ":is([hidden])": "none" },
    flex: 1,
    flexDirection: "column",
    gap: space.s1,
    minHeight: 0,
    overflowY: "auto",
    overscrollBehavior: "contain",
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
  hideWhenListEmpty: {
    display: { default: null, ":is([data-empty])": "none" },
  },
  groupedList: {
    display: "flex",
    flexDirection: "column",
    gap: space.s1_5,
  },
  rankedList: {
    // Keep a choice reachable before the footer takes over the scrollport.
    minHeight: "max(var(--control-height-md), var(--control-target-min))",
    overscrollBehavior: "auto",
    gap: space.s0_5,
    "--catalog-info-opacity": { [hoverOnly]: "0" },
    "--catalog-info-events": { [hoverOnly]: "none" },
  },
  rankedEmpty: { paddingBlock: space.s2 },
  group: {
    display: "flex",
    flexDirection: "column",
    flexShrink: 0,
    gap: space.s0_5,
    // A heading sits closer to its own options than to the group above.
    marginBlockStart: { default: null, ":not(:first-child)": space.s2 },
  },
  groupLabel: {
    display: "flex",
    alignItems: "center",
    gap: space.s2,
    paddingInline: space.s2,
    paddingBlock: `${space.s1_5} ${space.s0_5}`,
    color: color.foregroundFaint,
    fontWeight: weight.medium,
    userSelect: "none",
  },
  rankedItem: {
    "--button-radius": radius.menu,
    display: "grid",
    gridTemplateColumns: "minmax(0, 1fr) auto",
    alignItems: "center",
    borderRadius: radius.menu,
  },
  focusedRow: {
    "--catalog-info-opacity": { [focusedChoiceOrDetails]: "1" },
    "--catalog-info-events": { [focusedChoiceOrDetails]: "auto" },
  },
  hoveredRow: {
    backgroundColor: surface.hover,
    "--catalog-info-opacity": "1",
    "--catalog-info-events": "auto",
  },
  modelChoice: {
    fontFamily: "inherit",
    gap: space.s2,
    paddingInlineEnd: space.s1,
  },
  modelDetailsAction: {
    color: color.muted,
    opacity: { default: "var(--catalog-info-opacity, 1)", ":focus-visible": 1 },
    pointerEvents: {
      default: "var(--catalog-info-events, auto)",
      ":focus-visible": "auto",
    },
  },
  insetFocus: {
    boxShadow: { ":focus-visible": "none" },
    outline: { ":focus-visible": "var(--focus-ring)" },
    outlineOffset: "var(--focus-inset-offset)",
  },
  optionWarning: { display: "block", color: color.muted },
  footer: {
    "--ghost-hang": 0,
    "--button-radius": radius.menu,
    display: "flex",
    alignItems: "center",
    justifyContent: "space-between",
    flexWrap: "wrap",
    gap: space.s1,
    flexShrink: 0,
    minInlineSize: 0,
    borderBlockStart: `1px solid ${surface.separator}`,
    paddingBlockStart: space.s1,
  },
  detail: {
    display: "flex",
    flexDirection: "column",
    minHeight: 0,
  },
  detailHeader: {
    display: "flex",
    alignItems: "center",
    gap: space.s2,
    flexShrink: 0,
    paddingInlineEnd: space.s2,
  },
  detailTitle: {
    margin: 0,
    fontWeight: weight.medium,
    overflowWrap: "anywhere",
  },
  detailBody: {
    minHeight: 0,
    overflowY: "auto",
    overscrollBehavior: "contain",
    paddingInline: space.s2,
    paddingBlock: `${space.s1_5} ${space.s2}`,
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
    const phrases: CatalogPickerItem[] = [];
    const partial: CatalogPickerItem[] = [];
    for (const item of items) {
      const names = [item.label, ...(item.keywords ?? [])];
      if (names.some((name) => name.toLocaleLowerCase() === exactQuery)) {
        exact.push(item);
      } else if (
        terms.length > 1 &&
        names.some((name) => contains(name, exactQuery))
      ) {
        phrases.push(item);
      } else if (
        searchTerms.every((term) => names.some((name) => contains(name, term)))
      ) {
        partial.push(item);
      }
    }
    return [...exact, ...phrases, ...partial];
  });
}

function useCatalogSearch(groups: CatalogPickerGroup[]) {
  const [query, setQuery] = useState("");
  const { contains } = ComboboxPrimitive.useFilter();
  const trimmedQuery = query.trim();
  const searching = trimmedQuery.length > 0;
  const items = searching
    ? rankedSearchItems(groups, trimmedQuery, contains)
    : groups;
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
function catalogTrigger(
  trigger: ReactElement | undefined,
  label: string,
  className?: string,
) {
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
        <Icon glyph={Plus} size="sm" />
      </Button>
    )
  );
}

function CatalogSearchField({
  placeholder,
  clearLabel,
  value,
  input,
  onClear,
  onValueChange,
}: {
  placeholder: string;
  clearLabel: string;
  value: string;
  input: ComponentProps<typeof SearchField.Input>;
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
        <SearchField.SearchIcon {...stylex.props(styles.searchIcon)} />
        <SearchField.Input
          {...input}
          aria-label={placeholder}
          placeholder={placeholder}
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
          value={
            "value" in input && typeof input.value === "string"
              ? input.value
              : ""
          }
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
        <span
          {...stylex.props(
            styles.rowLine,
            caption ? styles.captionedLine : undefined,
          )}
        >
          <span {...stylex.props(styles.fitRowText)}>{item.label}</span>
          {caption && (
            <span
              {...stylex.props(styles.caption, styles.fitRowText, type.uiXs)}
            >
              {caption}
            </span>
          )}
        </span>
        {item.warning && (
          <span
            aria-hidden="true"
            {...stylex.props(styles.optionWarning, type.uiXs)}
          >
            {item.warning}
          </span>
        )}
      </span>
      {item.active && (
        <Icon glyph={Check} size="xs" {...stylex.props(styles.mark)} />
      )}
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
    <ComboboxPrimitive.Group
      items={group.items}
      {...stylex.props(styles.group)}
    >
      {group.label && (
        <ComboboxPrimitive.GroupLabel
          {...stylex.props(styles.groupLabel, type.uiXs)}
        >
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
      <ComboboxPrimitive.Empty
        {...stylex.props(styles.empty, styles.hideWhenEmpty, type.uiSm)}
      >
        {emptyLabel}
      </ComboboxPrimitive.Empty>
      <ComboboxPrimitive.List
        ref={listRef}
        aria-label={label}
        {...stylex.props(
          styles.list,
          styles.groupedList,
          styles.hideWhenListEmpty,
        )}
      >
        {searching
          ? (item: CatalogPickerItem) => CatalogRow(item)
          : (group: CatalogPickerGroup) => (
              <CatalogGroup key={group.id} group={group} />
            )}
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
}: Pick<
  CatalogSurfaceProps,
  "label" | "placeholder" | "emptyLabel" | "clearLabel" | "onSelect"
> & {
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
  const selection = useRef<{
    active: boolean;
    deliver: (() => void) | undefined;
  } | null>(null);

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
        finalFocus={() => selection.current?.active ?? true}
        placement={placement}
        offset={6}
        className={clsx(
          stylex.props(MENU_SURFACE.content, styles.popup, styles.stackedPopup)
            .className,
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
            selection.current = {
              active: item.active === true,
              deliver: () => onSelect(item),
            };
            setOpen(false);
          }}
        />
      </Popover.Content>
    </Popover>
  );
}

export function RankedCatalogPicker({
  popupRef,
  onOpenChange,
  finalFocus,
  groups,
  renderDetails,
  detailsText,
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
  Pick<ComponentProps<typeof Popover.Content>, "finalFocus"> & {
    popupRef: RefObject<HTMLDivElement | null>;
    onOpenChange?: (open: boolean) => void;
    groups: CatalogPickerGroup[];
    renderDetails: (
      item: CatalogPickerItem,
    ) => CatalogPickerDetails | undefined;
    detailsText: string;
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
  const [hoveredId, setHoveredId] = useState<string>();
  const [heldHeight, setHeldHeight] = useState<number>();
  const [details, setDetails] = useState<CatalogPickerDetails>();
  const showingDetails = details !== undefined;

  const changeOpen = (next: boolean) => {
    setOpen(next);
    setHoveredId(undefined);
    onOpenChange?.(next);
    if (!next) return;
    setQuery("");
    setHeldHeight(undefined);
    setDetails(undefined);
  };
  const updateQuery = (value: string) => {
    if (!searching && value.trim() && groups.length > 0) {
      setHeldHeight(popupRef.current?.offsetHeight);
    }
    setHoveredId(undefined);
    setQuery(value);
  };
  function confirmChoice(item: CatalogPickerItem) {
    onSelect(item);
    changeOpen(false);
  }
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
      // Enter through the row so GridList updates its focused key before focusing the child.
      const choices = listRef.current?.querySelectorAll<HTMLElement>(
        '[data-slot="catalog-row"]',
      );
      const choice =
        event.key === "ArrowDown"
          ? choices?.[0]
          : choices?.[choices.length - 1];
      if (choice) {
        event.preventDefault();
        choice.focus();
      }
    }
    if (event.key === "Enter") {
      event.preventDefault();
      event.stopPropagation();
      const first = items[0];
      if (!event.repeat && searching && first && !("items" in first))
        confirmChoice(first);
    }
  };
  useLayoutEffect(() => {
    if (open && showingDetails)
      detailBackRef.current?.focus({ preventScroll: true });
    if (open && !showingDetails && wasShowingDetails.current) {
      const target = detailOrigin.current?.isConnected
        ? detailOrigin.current
        : searchRef.current;
      target?.focus({ preventScroll: true });
    }
    wasShowingDetails.current = open && showingDetails;
  }, [open, showingDetails]);
  useEffect(() => {
    if (!open || searching) return;
    const frame = requestAnimationFrame(() =>
      listRef.current
        ?.querySelector("[data-current]")
        ?.scrollIntoView({ block: "nearest" }),
    );
    return () => cancelAnimationFrame(frame);
  }, [open, searching, groups]);

  const renderModelItem = (item: CatalogPickerItem, groupLabel?: string) => (
    <GridListItem
      key={item.id}
      id={item.id}
      data-slot="catalog-row"
      textValue={item.label}
      focusMode="child"
      allowsArrowNavigation
      onPointerMove={(event) => {
        if (hoveredId !== item.id && event.pointerType !== "touch")
          setHoveredId(item.id);
      }}
      onPointerLeave={() => setHoveredId(undefined)}
      {...stylex.props(
        styles.rankedItem,
        hoveredId === undefined && styles.focusedRow,
        hoveredId === item.id && styles.hoveredRow,
        item.active && styles.rowCurrent,
      )}
    >
      <button
        type="button"
        data-current={item.active ? "" : undefined}
        data-focus-inset=""
        title={item.label}
        aria-current={item.active || undefined}
        aria-description={item.warning}
        onClick={(event) => {
          // Pointer users can adjust the adjacent controls in the same visit.
          // A keyboard or assistive activation finishes the choice.
          if (event.detail === 0) confirmChoice(item);
          else onSelect(item);
        }}
        {...stylex.props(
          floatingRow(item.leading ? "pick" : "pickPlain", "md"),
          styles.modelChoice,
        )}
      >
        <CatalogChoiceContents item={item} groupLabel={groupLabel} />
      </button>
      {item.detailsLabel && (
        <Button
          aria-label={item.detailsLabel}
          title={detailsText}
          variant="ghost"
          isIconOnly
          size="sm"
          {...stylex.props(styles.modelDetailsAction, styles.insetFocus)}
          onClick={(event) => {
            const content = renderDetails(item);
            if (!content) return;
            detailOrigin.current = event.currentTarget;
            setHoveredId(undefined);
            setDetails(content);
          }}
        >
          <Icon glyph={CircleInfo} size="sm" />
        </Button>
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
        changeOpen(nextOpen);
      }}
    >
      {catalogTrigger(trigger, label, className)}

      <Popover.Content
        ref={popupRef}
        initialFocus={searchRef}
        finalFocus={finalFocus}
        aria-label={label}
        placement={placement}
        style={
          heldHeight && searching && !showingDetails
            ? { height: `min(${heldHeight}px, var(--available-height))` }
            : undefined
        }
        className={clsx(
          stylex.props(MENU_SURFACE.content, styles.popup, styles.rankedPopup)
            .className,
          contentClassName,
        )}
      >
        <motion.div
          hidden={showingDetails}
          initial={false}
          animate={
            showingDetails ? { x: -10, opacity: 0 } : { x: 0, opacity: 1 }
          }
          transition={selectionTransition}
          onFocusCapture={(event) => {
            // A stationary pointer must not highlight another row during keyboard navigation.
            if (event.target.matches(":focus-visible")) setHoveredId(undefined);
          }}
          onKeyDownCapture={(event) => {
            // GridList's tab navigation stops key events from its row buttons.
            if (
              event.key !== "Escape" ||
              isImeKey(event.nativeEvent) ||
              !listRef.current?.contains(event.target as Node)
            )
              return;
            event.preventDefault();
            event.stopPropagation();
            changeOpen(false);
          }}
          className={stylex.props(styles.rankedBody).className}
        >
          <CatalogSearchField
            value={query}
            placeholder={placeholder}
            clearLabel={clearLabel}
            onValueChange={updateQuery}
            input={{
              ref: searchRef,
              "aria-controls": listId,
              onKeyDown: navigateFromSearch,
            }}
          />
          <div {...stylex.props(styles.feedback, styles.hideWhenEmpty)}>
            {feedback}
          </div>
          <GridList
            ref={listRef}
            id={listId}
            aria-label={label}
            disallowTypeAhead
            keyboardNavigationBehavior="tab"
            {...stylex.props(
              styles.list,
              styles.groupedList,
              styles.rankedList,
            )}
            renderEmptyState={() =>
              emptyLabel == null ? null : (
                <div
                  {...stylex.props(styles.empty, styles.rankedEmpty, type.uiSm)}
                >
                  {emptyLabel}
                </div>
              )
            }
          >
            {items.flatMap((item) => {
              if (!("items" in item)) return renderModelItem(item);
              if (!item.label)
                return item.items.map((model) => renderModelItem(model));
              return (
                <GridListSection
                  key={item.id}
                  id={item.id}
                  {...stylex.props(styles.group)}
                >
                  <GridListHeader
                    {...stylex.props(styles.groupLabel, type.uiXs)}
                  >
                    {item.label}
                  </GridListHeader>
                  {item.items.map((model) =>
                    renderModelItem(model, item.label),
                  )}
                </GridListSection>
              );
            })}
          </GridList>
          {actions && <div {...stylex.props(styles.footer)}>{actions}</div>}
        </motion.div>
        {details && (
          <motion.div
            className={stylex.props(styles.detail).className}
            initial={{ x: 10, opacity: 0 }}
            animate={{ x: 0, opacity: 1 }}
            transition={selectionTransition}
          >
            <div {...stylex.props(styles.detailHeader)}>
              <Button
                ref={detailBackRef}
                {...stylex.props(styles.insetFocus)}
                aria-label={backLabel}
                title={backLabel}
                variant="ghost"
                isIconOnly
                size="sm"
                onClick={() => setDetails(undefined)}
              >
                <Icon glyph={ArrowLeft} size="sm" />
              </Button>
              <h2 {...stylex.props(styles.detailTitle, type.uiMd)}>
                {details.title}
              </h2>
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
          </motion.div>
        )}
      </Popover.Content>
    </Popover>
  );
}
