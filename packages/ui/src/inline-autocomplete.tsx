import { Autocomplete } from "@base-ui/react/autocomplete";
import * as stylex from "@stylexjs/stylex";
import { clsx } from "clsx";
import { Fragment, useRef, type ReactNode } from "react";
import { guardComboboxEnter } from "./combobox-enter";
import { floatingRow } from "./option-row";
import type { FilterBarProps } from "./panel";
import { SearchBox } from "./search-field";
import { useSharedRef } from "./shared-ref";
import {
  color,
  layout,
  leading,
  radius,
  space,
  surface,
  type,
  weight,
} from "./tokens.stylex";

const rowHeight = "var(--density-row-height, var(--control-height-md))";
const rowRadius = `min(${radius.field}, calc(${rowHeight} / 2))`;
const gutter = `var(--density-navigation-gutter, ${space.s2})`;
const inset = `calc(${layout.compactGutter} - ${layout.controlGap})`;
const highlighted = ":is([data-highlighted])";

// A card has an edge of its own, which lines up with the field's.
const HOLDS_NOTICE = ":has(> [data-slot='notice'])";

const styles = stylex.create({
  header: {
    flexShrink: 0,
    minWidth: 0,
    paddingInline: gutter,
    paddingBlock: `${space.s4} ${space.s2}`,
  },
  menuHeader: { padding: layout.menuInset },
  compactHeader: {
    paddingInline: layout.controlGap,
    paddingBlockStart: layout.controlGap,
    paddingBlockEnd: 0,
  },
  field: { borderRadius: rowRadius, "--search-field-inset": space.s2 },
  menuField: { borderRadius: radius.menu },
  compactField: {
    "--control-height-md": "var(--control-height-sm)",
    "--field-text-size": "var(--fs-ui-sm)",
    "--search-field-inset": inset,
    borderRadius: radius.row,
  },
  list: {
    minHeight: 0,
    minWidth: 0,
    flex: 1,
    overflowY: "auto",
    overscrollBehavior: "contain",
    paddingInline: gutter,
    paddingBlockEnd: space.s6,
  },
  menuList: {
    paddingInline: layout.menuInset,
    paddingBlockEnd: layout.menuInset,
    scrollPaddingBlock: layout.menuInset,
  },
  compactList: {
    paddingInline: layout.controlGap,
    paddingBlock: layout.controlGap,
    scrollPaddingBlock: layout.controlGap,
  },
  row: {
    display: "flex",
    alignItems: "center",
    minHeight: rowHeight,
    boxSizing: "border-box",
    gap: `${space.s0_5} var(--density-row-gap, ${space.s2})`,
    minWidth: 0,
    paddingBlock: space.s1,
    paddingInline: space.s2,
    borderRadius: rowRadius,
    lineHeight: leading.tight,
    overflowWrap: "anywhere",
    cursor: "var(--cursor-interactive)",
    backgroundColor: { default: null, [highlighted]: surface.navHover },
  },
  current: {
    color: color.accentSoftForeground,
    fontWeight: weight.medium,
  },
  compactRow: {
    minHeight: "var(--control-target-min, 0px)",
    lineHeight: "1.25rem",
    paddingInline: inset,
    borderRadius: radius.row,
    fontWeight: weight.regular,
  },
  menuRow: {
    gap: space.s2,
    backgroundColor: { default: "transparent", [highlighted]: surface.default },
  },
  wrap: { flexWrap: "wrap" },
  heading: {
    paddingInline: space.s2,
    paddingBlockStart: { default: space.s3, ":first-child": space.s1 },
    paddingBlockEnd: space.s1,
    color: color.muted,
    fontWeight: weight.medium,
    overflowWrap: "anywhere",
  },
  compactHeading: { paddingInline: inset },
  context: {
    minWidth: 0,
    maxWidth: "100%",
    marginInlineStart: "auto",
    textAlign: "end",
    color: color.muted,
  },
  status: {
    paddingInline: { default: space.s2, [HOLDS_NOTICE]: 0 },
    paddingBlock: space.s3,
    color: color.muted,
    overflowWrap: "anywhere",
  },
  menuStatus: { textAlign: "center", paddingBlock: space.s4 },
  compactStatus: {
    paddingInline: { default: inset, [HOLDS_NOTICE]: 0 },
    paddingBlock: 0,
  },
});

export interface InlineResult {
  id: string;
  label: ReactNode;
  context?: string;
}

export interface InlineAutocompleteProps<Item extends InlineResult> {
  label: string;
  search: Pick<
    FilterBarProps["search"],
    "value" | "onValueChange" | "label" | "placeholder" | "clearLabel" | "ref"
  >;
  results: readonly Item[] | undefined;
  currentId?: string | null;
  onSelect(item: Item, input: HTMLInputElement): void;
  empty: ReactNode;
  children?: ReactNode;
  variant?: "navigation" | "menu" | "compact";
  listClassName?: string;
}

export function InlineAutocomplete<Item extends InlineResult>({
  label,
  search,
  results,
  currentId,
  onSelect,
  empty,
  children,
  variant = "navigation",
  listClassName,
}: InlineAutocompleteProps<Item>) {
  const field = useRef<HTMLInputElement>(null);
  const attach = useSharedRef(field, search.ref);
  const listRef = useRef<HTMLDivElement>(null);
  const hasMatches = Boolean(results?.length);
  const compact = variant === "compact";
  const menu = variant === "menu";
  const list = clsx(
    stylex.props(
      styles.list,
      menu && styles.menuList,
      compact && styles.compactList,
    ).className,
    listClassName,
  );
  return (
    <Autocomplete.Root
      inline={hasMatches}
      open={hasMatches}
      mode="none"
      items={results}
      autoHighlight="always"
      value={search.value}
      onValueChange={search.onValueChange}
      itemToStringValue={(result) => result.id}
    >
      <div
        {...stylex.props(
          styles.header,
          menu && styles.menuHeader,
          compact && styles.compactHeader,
        )}
      >
        <Autocomplete.Input
          ref={attach}
          onKeyDown={(event) => guardComboboxEnter(event, listRef.current)}
          render={({ defaultValue: _defaultValue, ...input }) => (
            <SearchBox
              variant="secondary"
              input={{
                ...input,
                placeholder: search.placeholder ?? search.label,
                "aria-label": search.label,
              }}
              onClear={() => search.onValueChange("")}
              clearLabel={search.clearLabel}
              {...stylex.props(
                !menu && styles.field,
                menu && styles.menuField,
                compact && styles.compactField,
              )}
            />
          )}
        />
      </div>
      {results === undefined ? (
        children
      ) : hasMatches ? (
        <Autocomplete.List ref={listRef} aria-label={label} className={list}>
          {(item: Item, index: number) => {
            const current = item.id === currentId;
            const first = item.context !== results[index - 1]?.context;
            const grouped =
              item.context &&
              (!first || item.context === results[index + 1]?.context);
            return (
              <Fragment key={item.id}>
                {grouped && first && (
                  <div
                    aria-hidden="true"
                    {...stylex.props(
                      styles.heading,
                      type.uiXs,
                      compact && styles.compactHeading,
                    )}
                  >
                    {item.context}
                  </div>
                )}
                <Autocomplete.Item
                  value={item}
                  index={index}
                  tabIndex={-1}
                  aria-current={current ? "location" : undefined}
                  onClick={() => {
                    if (field.current) onSelect(item, field.current);
                  }}
                  {...stylex.props(
                    menu ? floatingRow("flex", "md") : [styles.row, type.uiMd],
                    menu && styles.menuRow,
                    current && styles.current,
                    compact && styles.compactRow,
                    compact && type.uiSm,
                    !!item.context && !grouped && styles.wrap,
                  )}
                >
                  {item.context ? (
                    <>
                      <span>{item.label}</span>
                      <span
                        className={
                          grouped
                            ? "sr-only"
                            : stylex.props(styles.context, type.uiXs).className
                        }
                      >
                        {item.context}
                      </span>
                    </>
                  ) : (
                    item.label
                  )}
                </Autocomplete.Item>
              </Fragment>
            );
          }}
        </Autocomplete.List>
      ) : (
        <div className={list}>
          <div
            role={typeof empty === "string" ? "status" : undefined}
            {...stylex.props(
              styles.status,
              type.uiSm,
              menu && styles.menuStatus,
              compact && styles.compactStatus,
            )}
          >
            {empty}
          </div>
        </div>
      )}
    </Autocomplete.Root>
  );
}
