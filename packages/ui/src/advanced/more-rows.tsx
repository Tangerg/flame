import { ChevronDown } from "@flame/icons/react";
import * as stylex from "@stylexjs/stylex";
import { useLayoutEffect, useRef, useState } from "react";
import { Button } from "../basic/button";
import { Icon } from "../basic/font-scale";
import { vocab } from "../vocabulary";

const styles = stylex.create({
  // A line of its own under the rows, whose text it stands in line with.
  line: { "--ghost-hang": 1, display: "flex" },
});

export function useNewRowFocus<Item extends object>(
  items: readonly Item[],
  start: number | undefined,
) {
  const first = useRef<HTMLElement>(null);
  useLayoutEffect(() => {
    if (start !== undefined) first.current?.focus();
  }, [start]);

  function capture(element: HTMLElement | null) {
    first.current = element;
  }

  return (item: Item) =>
    start !== undefined && item === items[start] ? capture : undefined;
}

export function useMoreRows<Item extends object>(
  items: readonly Item[],
  options?: { initial: number; step?: number; label(count: number): string },
) {
  const [page, setPage] = useState<{ start: number; end: number }>();
  const refFor = useNewRowFocus(items, options ? page?.start : undefined);
  const limit = options ? (page?.end ?? options.initial) : items.length;
  const count = Math.min(options?.step ?? Infinity, items.length - limit);

  return {
    rows: items.length > limit ? items.slice(0, limit) : items,
    refFor,
    more:
      options && count > 0 ? (
        <div {...stylex.props(styles.line)}>
          <Button
            size="sm"
            variant="ghost"
            {...stylex.props(vocab.muted)}
            onClick={() =>
              setPage({ start: limit, end: limit + (options.step ?? Infinity) })
            }
          >
            {options.label(count)}
            <Icon glyph={ChevronDown} size="xs" />
          </Button>
        </div>
      ) : null,
  };
}
