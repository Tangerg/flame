import * as stylex from "@stylexjs/stylex";
import { clsx } from "clsx";
import { Fragment, useRef, type ReactNode } from "react";
import { Autocomplete } from "../basic/autocomplete";
import { noticeMark } from "../basic/notice.stylex";
import { optionItem } from "../basic/option-item.styles";
import type { FilterBarProps } from "./filter-bar";
import { useSharedRef } from "../shared-ref";
import {
  color,
  layout,
  leading,
  radius,
  space,
  surface,
  type,
  weight,
} from "../tokens.stylex";
import { vocab } from "../vocabulary";

const gutter = "var(--density-navigation-gutter)";

// A card has an edge of its own, which lines up with the field's.
const HOLDS_NOTICE = `:has(> ${noticeMark.box})`;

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
  list: {
    minWidth: 0,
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
    minHeight: "var(--density-row-height)",
    boxSizing: "border-box",
    gap: `${space.s0_5} var(--density-row-gap)`,
    minWidth: 0,
    paddingBlock: space.s1,
    paddingInline: space.s2,
    borderRadius: radius.row,
    lineHeight: leading.tight,
    overflowWrap: "anywhere",
    cursor: "var(--cursor-interactive)",
  },
  highlighted: { backgroundColor: surface.hover },
  current: {
    color: color.accentSoftForeground,
    fontWeight: weight.medium,
  },
  compactRow: {
    minHeight: "var(--control-target-min)",
    lineHeight: "1.25rem",
    fontWeight: weight.regular,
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
  compactStatus: { paddingBlock: 0 },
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
      vocab.scroller,
      styles.list,
      menu && styles.menuList,
      compact && styles.compactList,
    ).className,
    listClassName,
  );
  return (
    <Autocomplete
      items={results}
      open={hasMatches}
      value={search.value}
      onValueChange={search.onValueChange}
    >
      <div
        {...stylex.props(
          styles.header,
          menu && styles.menuHeader,
          compact && styles.compactHeader,
        )}
      >
        <Autocomplete.Search
          ref={attach}
          viewport={listRef}
          label={search.label}
          placeholder={search.placeholder}
          onClear={() => search.onValueChange("")}
          clearLabel={search.clearLabel}
          size={compact ? "sm" : "md"}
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
                    {...stylex.props(styles.heading, type.uiXs)}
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
                  look={(state) =>
                    stylex.props(
                      type.uiMd,
                      menu
                        ? optionItem(state)
                        : [styles.row, state.highlighted && styles.highlighted],
                      current && styles.current,
                      compact && [styles.compactRow, type.uiSm],
                      !!item.context && !grouped && styles.wrap,
                    ).className
                  }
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
    </Autocomplete>
  );
}
