import { Fragment, useEffect, useRef, useState } from "react";
import * as stylex from "@stylexjs/stylex";
import { Search } from "@flame/icons/react";
import { FindBar, Icon, Toolbar, Tooltip, isFindKey, useFindBar } from "@flame/ui";
import { color, radius, space, surface } from "@flame/ui/tokens.stylex";
import { foundationMessages } from "./foundationMessages";
import { foundationViews as views } from "./foundationVariants";
import type { LabExampleProps } from "./story";

const styles = stylex.create({
  reader: { display: "flex", flexDirection: "column", minWidth: 0, gap: space.s3 },
  bar: { display: "flex", justifyContent: "end" },
  log: { whiteSpace: "pre-wrap", fontVariantNumeric: "tabular-nums", lineHeight: 2 },
  match: { backgroundColor: surface.match, color: "inherit", borderRadius: radius.mark },
  current: {
    backgroundColor: surface.accent,
    color: color.accentForeground,
    textDecoration: "underline",
  },
});

export function FindBarExample({ locale, variant, observe }: LabExampleProps) {
  const copy = foundationMessages[locale];
  const pending = variant === views.pending.id;
  const forward = variant === views.forward.id;
  const opener = useRef<HTMLButtonElement>(null);
  const { open, show, bar, close } = useFindBar({ returnFocus: () => opener.current?.focus() });
  const [query, setQuery] = useState(copy.findQuery);
  const [index, setIndex] = useState(0);
  const parts = open && query && !pending ? copy.findSample.split(query) : [copy.findSample];
  const total = parts.length - 1;
  useEffect(() => {
    show();
  }, [show]);
  function onMove(direction: "previous" | "next") {
    if (!total) return;
    const next = (index + total + (direction === "next" ? 1 : -1)) % total;
    setIndex(next);
    observe("match", next + 1);
  }
  function start() {
    show();
    observe("find");
  }
  return (
    <div
      {...stylex.props(styles.reader)}
      onKeyDown={(event) => {
        if (event.defaultPrevented || !isFindKey(event.nativeEvent)) return;
        event.preventDefault();
        start();
      }}
    >
      <Toolbar
        label={copy.readerTitle}
        actions={
          <Tooltip.Button
            ref={opener}
            aria-label={copy.findText}
            aria-expanded={open}
            variant="ghost"
            size="sm"
            isIconOnly
            onClick={start}
          >
            <Icon glyph={Search} />
          </Tooltip.Button>
        }
      >
        {copy.readerTitle}
      </Toolbar>
      {open && (
        <div {...stylex.props(styles.bar)}>
          <FindBar
            {...bar}
            labels={{
              find: copy.findText,
              previous: forward ? undefined : copy.findPrevious,
              next: copy.findNext,
              close: copy.close,
            }}
            query={query}
            onQueryChange={(value) => {
              setQuery(value);
              setIndex(0);
              observe("query", value.length);
            }}
            {...(pending
              ? { pending: copy.findWaiting }
              : forward
                ? { status: query && !total ? copy.findNone : "", onMove }
                : { current: total ? index + 1 : 0, total, onMove })}
            onClose={() => {
              close();
              observe("close");
            }}
          />
        </div>
      )}
      <div {...stylex.props(styles.log)}>
        {parts.map((part, i) => (
          <Fragment key={i}>
            {part}
            {i < total && (
              <mark
                {...stylex.props(styles.match, i === index && styles.current)}
                aria-current={i === index ? "true" : undefined}
              >
                {query}
              </mark>
            )}
          </Fragment>
        ))}
      </div>
    </div>
  );
}
