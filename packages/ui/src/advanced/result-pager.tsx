import * as stylex from "@stylexjs/stylex";
import { useLayoutEffect, useRef, type RefObject } from "react";
import { Button } from "../basic/button";
import { handoffFocus } from "../focus";
import { StepButton } from "./page-stepper";
import { Toolbar } from "../basic/toolbar";
import { color, type } from "../tokens.stylex";

const styles = stylex.create({
  range: {
    color: color.muted,
    fontVariantNumeric: "tabular-nums",
    whiteSpace: "nowrap",
  },
});

/** A move relative to the results currently visible. */
export type PageDirection = "previous" | "next";

/** The selected page changes only once its results are ready. */
export interface ResultPagerProps {
  label: string;
  labels: Record<PageDirection, string>;
  previous: boolean;
  next: boolean;
  loading?: boolean | PageDirection;
  start?: { page: number; first: RefObject<HTMLElement | null> };
  range?: string;
  onMove(direction: PageDirection): void;
}

/** Returns one zero-based page, asking a bounded search for just one extra match. */
export function resultPage<Item>({
  items,
  page: requested,
  size,
  first,
  locale,
  onPageChange,
}: {
  items: readonly Item[] | ((limit: number) => readonly Item[]);
  page: number;
  size: number;
  first: RefObject<HTMLElement | null>;
  locale: string;
  onPageChange(page: number): void;
}) {
  if (!Number.isSafeInteger(size) || size < 1)
    throw new RangeError("Invalid page size");
  if (!Number.isSafeInteger(requested) || requested < 0)
    throw new RangeError("Invalid page index");
  const matches =
    typeof items === "function" ? items((requested + 1) * size + 1) : items;
  const page = Math.min(
    requested,
    Math.max(0, Math.ceil(matches.length / size) - 1),
  );
  const offset = page * size;
  const end = Math.min(matches.length, offset + size);
  const previous = page > 0;
  const next = end < matches.length;
  const numbers = new Intl.NumberFormat(locale);
  return {
    page,
    items: matches.slice(offset, end),
    controls: {
      previous,
      next,
      range:
        end > offset + 1
          ? numbers.formatRange(offset + 1, end)
          : numbers.format(end),
      start: { page, first },
      onMove(direction: PageDirection) {
        if (direction === "previous" ? previous : next) {
          onPageChange(page + (direction === "previous" ? -1 : 1));
        }
      },
    },
  };
}

/** Returns keyboard focus to the new results when the reader is still on the pager. */
export function ResultPager({
  label,
  labels,
  previous,
  next,
  loading,
  start,
  range,
  onMove,
}: ResultPagerProps) {
  const controls = useRef<HTMLDivElement>(null);
  useLayoutEffect(() => {
    const target = start?.first.current;
    if (controls.current && target && handoffFocus(controls.current, target)) {
      target.scrollIntoView({ block: "center" });
    }
  }, [start?.page, start?.first]);
  if (!previous && !next) return null;
  function step(to: PageDirection, exists: boolean) {
    const move = exists && !loading ? () => onMove(to) : undefined;
    if (range) {
      return (
        <StepButton
          previous={to === "previous"}
          label={labels[to]}
          onStep={move}
        />
      );
    }
    return (
      <Button
        variant="ghost"
        size="sm"
        disabled={!move}
        isPending={loading === to}
        focusableWhenDisabled
        onClick={move}
      >
        {labels[to]}
      </Button>
    );
  }
  return (
    <Toolbar ref={controls} label={label}>
      {step("previous", previous)}
      {range && <span {...stylex.props(styles.range, type.uiSm)}>{range}</span>}
      {step("next", next)}
    </Toolbar>
  );
}
