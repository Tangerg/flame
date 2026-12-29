import * as stylex from "@stylexjs/stylex";
import {
  type ComponentProps,
  type KeyboardEvent,
  type ReactElement,
  type ReactNode,
  type RefObject,
  useCallback,
  useEffect,
  useId,
  useLayoutEffect,
  useMemo,
  useRef,
  useState,
} from "react";
import { Check, ChevronLeft, CircleInfo } from "@flame/icons/react";
import { Button } from "./button";
import { ButtonPrimitive } from "./button-primitive";
import { handoffFocus } from "./focus";
import { floatingRow } from "./option-row";
import { isImeKey } from "./keyboard";
import { MENU_SURFACE } from "./control-surface";
import { Popover } from "./popover";
import { SearchField } from "./search-field";
import type { Placement as OverlayPlacement } from "./overlay-placement";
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
import { rankedMatches, type Searchable } from "./search-words";

const hoverOnly = "@media (hover: hover) and (not (any-pointer: coarse))";
const focusedChoiceOrDetails =
  ':has(:focus-visible, [data-slot="button"]:focus)';

const styles = stylex.create({
  hideWhenEmpty: { display: { default: null, ":empty": "none" } },
  search: {
    flexShrink: 0,
    borderRadius: radius.menu,
    "--search-field-inset": space.s2,
  },

  rowText: { minWidth: 0, overflowWrap: "anywhere" },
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
    width: "max(300px, 22em)",
    maxWidth: "var(--available-width)",
    maxHeight:
      "min(max(320px, 23em) + var(--control-target-min), var(--available-height))",
    flexDirection: "column",
    overflow: "hidden",
    borderRadius: radius.floatingPanel,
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
  choice: {
    fontFamily: "inherit",
    gap: space.s2,
    paddingInlineEnd: space.s1,
  },
  detailsAction: {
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

export interface CatalogPickerItem extends Searchable {
  id: string;
  group?: { id: string; label: string };
  leading?: ReactNode;
  active?: boolean;
  warning?: string;
}

interface CatalogSection<Item> {
  heading?: { id: string; label: string; recent?: boolean };
  items: Item[];
}

function catalogSections<Item extends CatalogPickerItem>(
  items: readonly Item[],
  recentIds: readonly string[],
  recentLabel?: string,
): CatalogSection<Item>[] {
  const rest = new Map(items.map((item) => [item.id, item]));
  const recent: Item[] = [];
  for (const id of recentIds) {
    const item = rest.get(id);
    if (!item) continue;
    recent.push(item);
    rest.delete(id);
  }
  if (!items.some((item) => item.group)) {
    return [{ items: [...recent, ...rest.values()] }];
  }

  const sections: CatalogSection<Item>[] = [];
  if (recent.length) {
    sections.push({
      heading: recentLabel
        ? { id: "recent", label: recentLabel, recent: true }
        : undefined,
      items: recent,
    });
  }
  const groups = Map.groupBy(rest.values(), (item) => item.group?.id);
  for (const options of groups.values()) {
    const group = options[0]!.group;
    sections.push({
      heading: group && { id: `group:${group.id}`, label: group.label },
      items: options,
    });
  }
  return sections;
}

interface CatalogPickerDetails {
  title: string;
  body: ReactNode;
}

export interface RankedCatalogPickerProps<
  Item extends CatalogPickerItem,
> extends Pick<ComponentProps<typeof Popover.Content>, "finalFocus"> {
  label: string;
  placeholder: string;
  emptyLabel: ReactNode;
  clearLabel: string;
  items: readonly Item[];
  recent?: { label: string; ids: readonly string[] };
  details?: {
    label(item: Item): string;
    title: string;
    backLabel: string;
    render(item: Item): CatalogPickerDetails;
  };
  onSelect(item: Item): void;
  onOpenChange?(open: boolean): void;
  popupRef?: RefObject<HTMLDivElement | null>;
  feedback?: ReactNode;
  actions?: ReactNode;
  trigger: ReactElement;
  placement?: OverlayPlacement;
}

function CatalogChoiceContents({
  item,
  caption,
}: {
  item: CatalogPickerItem;
  caption?: string;
}) {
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

export function RankedCatalogPicker<Item extends CatalogPickerItem>({
  popupRef: suppliedRef,
  onOpenChange,
  finalFocus,
  items,
  recent,
  details,
  feedback,
  actions,
  label,
  placeholder,
  emptyLabel,
  clearLabel,
  onSelect,
  trigger,
  placement = "bottom end",
}: RankedCatalogPickerProps<Item>) {
  const ownRef = useRef<HTMLDivElement>(null);
  const popupRef = suppliedRef ?? ownRef;
  const [open, setOpen] = useState(false);
  const [recentIds, setRecentIds] = useState<readonly string[]>([]);
  const [query, setQuery] = useState("");
  const matcher = ComboboxPrimitive.useFilter();
  const searching = query.trim().length > 0;
  const sections = useMemo(
    () => catalogSections(items, recentIds, recent?.label),
    [items, recentIds, recent?.label],
  );
  const results = searching
    ? rankedMatches(
        sections.flatMap((section) => section.items),
        query,
        matcher,
      )
    : undefined;
  const listId = useId();
  const listRef = useRef<HTMLDivElement>(null);
  const searchRef = useRef<HTMLInputElement>(null);
  const releaseActions = useCallback((footer: HTMLDivElement | null) => {
    if (footer) return () => void handoffFocus(footer, searchRef.current);
  }, []);
  const detailBackRef = useRef<HTMLButtonElement>(null);
  const detailOrigin = useRef<HTMLButtonElement | null>(null);
  const wasShowingDetails = useRef(false);
  const [hoveredId, setHoveredId] = useState<string>();
  const [heldHeight, setHeldHeight] = useState<number>();
  const [detailId, setDetailId] = useState<string>();
  const selected =
    detailId === undefined
      ? undefined
      : items.find((item) => item.id === detailId);
  const detail = selected && details?.render(selected);
  const showingDetails = detail !== undefined;

  function changeOpen(next: boolean) {
    setOpen(next);
    setHoveredId(undefined);
    onOpenChange?.(next);
    if (!next) return;
    setRecentIds(recent?.ids ?? []);
    setQuery("");
    setHeldHeight(undefined);
    setDetailId(undefined);
  }
  function updateQuery(value: string) {
    if (!searching && value.trim() && items.length > 0) {
      setHeldHeight(popupRef.current?.offsetHeight);
    }
    setHoveredId(undefined);
    setQuery(value);
  }
  function confirmChoice(item: Item) {
    onSelect(item);
    changeOpen(false);
  }
  function navigateFromSearch(event: KeyboardEvent<HTMLInputElement>) {
    if (
      isImeKey(event.nativeEvent) ||
      event.ctrlKey ||
      event.metaKey ||
      event.altKey ||
      event.shiftKey
    ) {
      return;
    }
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
      const first = results?.[0];
      if (!event.repeat && first) confirmChoice(first);
    }
  }
  useLayoutEffect(() => {
    if (open && showingDetails) {
      detailBackRef.current?.focus({ preventScroll: true });
    }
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
  }, [open, searching, sections]);

  const renderItem = (item: Item, grouped = false) => (
    <GridListItem
      key={item.id}
      id={item.id}
      data-slot="catalog-row"
      textValue={item.label}
      focusMode="child"
      allowsArrowNavigation
      onPointerMove={(event) => {
        if (hoveredId !== item.id && event.pointerType !== "touch") {
          setHoveredId(item.id);
        }
      }}
      onPointerLeave={() => setHoveredId(undefined)}
      {...stylex.props(
        styles.rankedItem,
        hoveredId === undefined && styles.focusedRow,
        hoveredId === item.id && styles.hoveredRow,
        item.active && styles.rowCurrent,
      )}
    >
      {({ state }) => {
        const focusRow = () => state.selectionManager.setFocusedKey(item.id);
        return (
          <>
            <ButtonPrimitive
              onFocus={focusRow}
              data-current={item.active ? "" : undefined}
              data-focus-inset=""
              title={item.label}
              aria-current={item.active || undefined}
              aria-description={item.warning}
              onClick={(event) => {
                if (!actions || event.detail === 0) {
                  confirmChoice(item);
                } else {
                  onSelect(item);
                }
              }}
              {...stylex.props(
                floatingRow(item.leading ? "pick" : "pickPlain", "md"),
                styles.choice,
              )}
            >
              <CatalogChoiceContents
                item={item}
                caption={grouped ? undefined : item.group?.label}
              />
            </ButtonPrimitive>
            {details && (
              <Button
                onFocus={focusRow}
                aria-label={details.label(item)}
                title={details.title}
                variant="ghost"
                isIconOnly
                size="sm"
                {...stylex.props(styles.detailsAction, styles.insetFocus)}
                onClick={(event) => {
                  detailOrigin.current = event.currentTarget;
                  setHoveredId(undefined);
                  setDetailId(item.id);
                }}
              >
                <Icon glyph={CircleInfo} size="sm" />
              </Button>
            )}
          </>
        );
      }}
    </GridListItem>
  );

  return (
    <Popover
      open={open}
      onOpenChange={(nextOpen, event) => {
        if (!nextOpen && event.reason === "escape-key" && showingDetails) {
          event.cancel();
          setDetailId(undefined);
          return;
        }
        changeOpen(nextOpen);
      }}
    >
      {trigger}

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
        {...stylex.props(MENU_SURFACE.content, styles.popup, type.uiMd)}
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
            ) {
              return;
            }
            event.preventDefault();
            event.stopPropagation();
            changeOpen(false);
          }}
          className={stylex.props(styles.rankedBody).className}
        >
          <SearchField
            ref={searchRef}
            variant="secondary"
            aria-label={placeholder}
            aria-controls={listId}
            clearLabel={clearLabel}
            value={query}
            onValueChange={updateQuery}
            onKeyDown={navigateFromSearch}
            {...stylex.props(styles.search)}
          />
          <div
            data-slot="catalog-feedback"
            {...stylex.props(styles.feedback, styles.hideWhenEmpty)}
          >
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
            {results
              ? results.map((item) => renderItem(item))
              : sections.flatMap(({ heading, items }) => {
                  if (!heading) return items.map((item) => renderItem(item));
                  return (
                    <GridListSection
                      key={heading.id}
                      id={heading.id}
                      {...stylex.props(styles.group)}
                    >
                      <GridListHeader
                        {...stylex.props(styles.groupLabel, type.uiXs)}
                      >
                        {heading.label}
                      </GridListHeader>
                      {items.map((item) => renderItem(item, !heading.recent))}
                    </GridListSection>
                  );
                })}
          </GridList>
          {actions && (
            <div ref={releaseActions} {...stylex.props(styles.footer)}>
              {actions}
            </div>
          )}
        </motion.div>
        {detail && details && (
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
                aria-label={details.backLabel}
                title={details.backLabel}
                variant="ghost"
                isIconOnly
                size="sm"
                onClick={() => setDetailId(undefined)}
              >
                <Icon glyph={ChevronLeft} size="sm" />
              </Button>
              <h2 {...stylex.props(styles.detailTitle, type.uiMd)}>
                {detail.title}
              </h2>
            </div>
            <div
              role="region"
              aria-label={detail.title}
              tabIndex={0}
              data-focus-inset=""
              {...stylex.props(styles.detailBody)}
            >
              {detail.body}
            </div>
          </motion.div>
        )}
      </Popover.Content>
    </Popover>
  );
}
