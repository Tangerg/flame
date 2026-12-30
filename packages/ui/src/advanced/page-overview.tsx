import { Check, Grid2 } from "@flame/icons/react";
import * as stylex from "@stylexjs/stylex";
import { useId, useRef, useState, type KeyboardEvent } from "react";
import { Button } from "../basic/button";
import { Icon } from "../basic/font-scale";
import { isImeKey } from "../keyboard";
import { Popover } from "../basic/popover";
import { color, radius, space, surface, type, weight } from "../tokens.stylex";
import { Tooltip } from "../basic/tooltip";

const columns = 5;
const styles = stylex.create({
  popup: {
    display: "flex",
    flexDirection: "column",
    width: "min(20rem, var(--available-width))",
    maxHeight: "min(24rem, var(--available-height))",
    borderRadius: radius.floatingPanel,
    overflow: "hidden",
  },
  grid: {
    overflowY: "auto",
    overscrollBehavior: "contain",
    padding: space.s2,
    scrollPaddingBlock: space.s2,
  },
  row: {
    display: "grid",
    gridTemplateColumns: `repeat(${columns}, minmax(0, 1fr))`,
    gap: space.s1,
    paddingBlock: space.s0_5,
  },
  page: {
    width: "100%",
    minWidth: 0,
    height: space.s10,
    gap: 0,
    padding: 0,
    borderRadius: radius.sm,
    fontVariantNumeric: "tabular-nums",
  },
  current: {
    backgroundColor: surface.accentSoft,
    color: color.accentSoftForeground,
    fontWeight: weight.semibold,
  },
  check: { color: color.successSoftForeground, flexShrink: 0 },
  mark: {
    width: space.s3,
    height: "3px",
    borderRadius: radius.sm,
    backgroundColor: color.accent,
    flexShrink: 0,
  },
  underline: { position: "absolute", bottom: space.s1 },
  legend: {
    display: "flex",
    flexWrap: "wrap",
    flexShrink: 0,
    columnGap: space.s4,
    rowGap: space.s1,
    paddingInline: space.s4,
    paddingBlockEnd: space.s2_5,
    color: color.muted,
  },
  key: { display: "inline-flex", alignItems: "center", gap: space.s1_5 },
});

export function PageOverview({
  page,
  pages,
  reviewed,
  selected,
  labels,
  onPageChange,
}: {
  page: number;
  pages: number;
  reviewed: ReadonlySet<number>;
  selected: ReadonlySet<number>;
  labels: {
    open: string;
    page(page: number): string;
    reviewed: string;
    selected: string;
  };
  onPageChange(page: number): void;
}) {
  const [cursor, setCursor] = useState<number | null>(null);
  const buttons = useRef<(HTMLElement | null)[]>([]);
  const reviewedId = useId();
  const selectedId = useId();
  if (pages < 2) return null;

  function navigate(event: KeyboardEvent<HTMLButtonElement>, number: number) {
    if (event.altKey || isImeKey(event.nativeEvent)) return;
    let next: number;
    switch (event.key) {
      case "ArrowLeft":
      case "ArrowRight": {
        const rtl = getComputedStyle(event.currentTarget).direction === "rtl";
        next = number + ((event.key === "ArrowRight") !== rtl ? 1 : -1);
        break;
      }
      case "ArrowUp":
        next = number - columns;
        break;
      case "ArrowDown":
        next = number + columns;
        break;
      case "Home":
        next = 1;
        break;
      case "End":
        next = pages;
        break;
      default:
        return;
    }
    event.preventDefault();
    event.stopPropagation();
    buttons.current[next]?.focus();
  }

  function cell(number: number) {
    const done = reviewed.has(number);
    const included = selected.has(number);
    const description = [done && reviewedId, included && selectedId]
      .filter(Boolean)
      .join(" ");
    return (
      <div role="gridcell" key={number}>
        <Button
          ref={(button) => {
            buttons.current[number] = button;
          }}
          tabIndex={cursor === number ? 0 : -1}
          aria-label={labels.page(number)}
          aria-current={number === page ? "page" : undefined}
          aria-describedby={description || undefined}
          variant="ghost"
          size="sm"
          onKeyDown={(event) => navigate(event, number)}
          onFocus={(event) => {
            setCursor(number);
            event.currentTarget.scrollIntoView({ block: "nearest" });
          }}
          onClick={() => {
            setCursor(null);
            if (number !== page) onPageChange(number);
          }}
          {...stylex.props(styles.page, number === page && styles.current)}
        >
          {number}
          {done && (
            <Icon glyph={Check} size="sm" {...stylex.props(styles.check)} />
          )}
          {included && (
            <span {...stylex.props(styles.mark, styles.underline)} />
          )}
        </Button>
      </div>
    );
  }

  return (
    <Popover
      open={cursor !== null}
      onOpenChange={(open) => setCursor(open ? page : null)}
    >
      <Tooltip.Button
        aria-label={labels.open}
        variant="ghost"
        size="sm"
        isIconOnly
      >
        <Icon glyph={Grid2} />
      </Tooltip.Button>
      <Popover.Content
        aria-label={labels.open}
        offset={6}
        initialFocus={() => buttons.current[page]}
        {...stylex.props(styles.popup)}
      >
        <div
          role="grid"
          aria-label={labels.open}
          {...stylex.props(styles.grid)}
        >
          {Array.from({ length: Math.ceil(pages / columns) }, (_, row) => (
            <div role="row" key={row} {...stylex.props(styles.row)}>
              {Array.from(
                { length: Math.min(columns, pages - row * columns) },
                (_, index) => cell(row * columns + index + 1),
              )}
            </div>
          ))}
        </div>
        {(reviewed.size > 0 || selected.size > 0) && (
          <div {...stylex.props(styles.legend, type.uiXs)}>
            {reviewed.size > 0 && (
              <span id={reviewedId} {...stylex.props(styles.key)}>
                <Icon glyph={Check} size="sm" {...stylex.props(styles.check)} />
                {labels.reviewed}
              </span>
            )}
            {selected.size > 0 && (
              <span id={selectedId} {...stylex.props(styles.key)}>
                <span {...stylex.props(styles.mark)} />
                {labels.selected}
              </span>
            )}
          </div>
        )}
      </Popover.Content>
    </Popover>
  );
}
