import * as stylex from "@stylexjs/stylex";
import {
  memo,
  useEffect,
  useEffectEvent,
  useLayoutEffect,
  useMemo,
  useRef,
  useState,
  type CSSProperties,
  type KeyboardEvent,
  type MouseEvent,
  type Ref,
} from "react";
import { Announcement } from "../basic/announcement";
import { isImeKey } from "../keyboard";
import { SelectionBar, type SelectionBarProps } from "./selection-bar";
import { isSamePassage, passageAt, passageText, type Passage } from "./passage";
import {
  copyReaderSelection,
  nearestVerticalScrollport,
  readerLineProps,
  readerSourceProps,
  selectAllInReader,
  selectedSourceRange,
} from "../reader-selection";
import { useSharedRef } from "../shared-ref";
import {
  color,
  font,
  layout,
  leading,
  surface,
  type,
  weight,
} from "../tokens.stylex";
import { useArrival } from "../view-places";

const CHOSEN = "flame-passage";

const styles = stylex.create({
  reader: {
    fontFamily: font.mono,
    fontVariantLigatures: "none",
    lineHeight: leading.relaxed,
    textAutospace: "no-autospace",
    minWidth: 0,
  },
  row: { display: "flex", minWidth: 0 },
  number: {
    boxSizing: "content-box",
    flexShrink: 0,
    alignSelf: "stretch",
    width: "calc(var(--line-digits) * 1ch)",
    padding: 0,
    paddingInlineEnd: layout.contentGap,
    borderWidth: 0,
    backgroundColor: "transparent",
    color: {
      default: color.muted,
      ":hover": {
        default: null,
        "@media (hover: hover)": color.foreground,
      },
      ':is([aria-pressed="true"])': color.accentSoftForeground,
    },
    fontWeight: {
      default: null,
      ':is([aria-pressed="true"])': weight.semibold,
    },
    fontVariantNumeric: "tabular-nums",
    fontSize: "inherit",
    lineHeight: "inherit",
    // The number stands on the first of the rows its line takes.
    display: "flex",
    alignItems: "start",
    justifyContent: "end",
    cursor: "pointer",
    userSelect: "none",
  },
  line: {
    flex: 1,
    minWidth: 0,
    minHeight: "1lh",
    whiteSpace: "pre-wrap",
    overflowWrap: "anywhere",
    "::highlight(flame-passage)": {
      color: color.foreground,
      backgroundColor: surface.match,
    },
  },
});

/** One number at a time takes the focus with Tab. The arrow keys go on from there. */
const Line = memo(function Line({
  number,
  text,
  chosen,
  tabStop,
}: {
  number: number;
  text: string;
  chosen: boolean;
  tabStop?: Ref<HTMLButtonElement>;
}) {
  return (
    <div {...stylex.props(styles.row)}>
      <button
        type="button"
        aria-pressed={chosen}
        ref={tabStop}
        tabIndex={tabStop ? 0 : -1}
        {...stylex.props(styles.number)}
      >
        {number}
      </button>
      <span
        {...readerLineProps(number - 1)}
        data-copyable=""
        {...stylex.props(styles.line)}
      >
        {text}
      </span>
    </div>
  );
});

/** The number that was pressed, or that has the focus. */
const numberOf = (target: EventTarget) =>
  (target as Element).closest<HTMLButtonElement>("button");

const numberAt = (content: HTMLElement, line: number) =>
  content.children[line - 1]!.firstElementChild as HTMLButtonElement;

function rangeOf(content: HTMLElement, passage: Passage) {
  const { firstLine, lastLine, firstColumn, lastColumn } = passage;
  const lineAt = (line: number) =>
    content.children[line - 1]!.lastElementChild!;
  const range = content.ownerDocument.createRange();
  const first = lineAt(firstLine);
  if (firstColumn !== undefined && lastColumn !== undefined) {
    const characters = [...first.textContent];
    const offset = (count: number) =>
      characters.slice(0, count).join("").length;
    range.setStart(first.firstChild!, offset(firstColumn - 1));
    range.setEnd(first.firstChild!, offset(lastColumn));
    return range;
  }
  const last = lineAt(lastLine);
  range.setStart(first, 0);
  range.setEnd(last, last.childNodes.length);
  return range;
}

function paint(range: Range) {
  const { highlights } = CSS;
  if (!highlights.has(CHOSEN)) highlights.set(CHOSEN, new Highlight());
  const chosen = highlights.get(CHOSEN)!;
  chosen.add(range);
  return () => void chosen.delete(range);
}

function bringIntoView(
  target: Range | HTMLElement,
  region: HTMLElement,
  bar: HTMLElement | null,
) {
  const box = target.getBoundingClientRect();
  const view = region.getBoundingClientRect();
  const top = view.top + 4;
  const bottom =
    Math.min(view.bottom, bar?.getBoundingClientRect().top ?? view.bottom) - 4;
  if (box.top >= top && box.bottom <= bottom) return;
  const room = bottom - top - box.height;
  const lead =
    target instanceof Range
      ? Math.max(0, room / 2)
      : box.top < top
        ? 0
        : Math.max(0, room);
  region.scrollBy({ top: box.top - top - lead, behavior: "instant" });
}

export interface PassageReaderProps {
  /** The lines, for a view that selects them all from its own keys. */
  ref?: Ref<HTMLDivElement>;
  label: string;
  /** Give each text its own `key`: a selection does not carry over to the next. */
  text: string;
  passage: Passage | undefined;
  onPassageChange(passage: Passage | undefined): void;
  /** Says a place aloud once it is chosen, such as "Lines 12–14". */
  nameOf(passage: Passage): string;
  actions?: {
    clearLabel: string;
    items(passage: Passage, excerpt: string): SelectionBarProps["actions"];
  };
}

/**
 * A text to cite from, exactly as it was written. Its reader chooses a passage by
 * selecting the text, or by the numbers of its lines, where Shift extends it. A
 * passage that comes from elsewhere is brought into view.
 */
export function PassageReader({
  ref,
  label,
  text,
  passage,
  onPassageChange,
  nameOf,
  actions,
}: PassageReaderProps) {
  const lines = useMemo(() => text.split("\n"), [text]);
  const content = useRef<HTMLDivElement>(null);
  const tabStop = useRef<HTMLButtonElement>(null);
  const bar = useRef<HTMLDivElement>(null);
  const excerpt = passage && passageText(text, passage);
  const chosenHere = useRef<Passage>(undefined);
  const anchor = useRef<number>(undefined);
  const [place, setPlace] = useState(passage?.firstLine ?? 1);
  const arriveAt = useArrival();

  function choose(next: Passage | undefined) {
    chosenHere.current = next;
    onPassageChange(next);
  }

  function extendTo(line: number) {
    const from = (anchor.current ??= passage?.firstLine ?? line);
    choose({
      firstLine: Math.min(from, line),
      lastLine: Math.max(from, line),
    });
  }

  const takeSelection = useEffectEvent((pressed: boolean) => {
    const reader = content.current!;
    const selection = reader.ownerDocument.getSelection();
    if (!selection?.rangeCount || !reader.contains(selection.anchorNode)) {
      return;
    }
    const selected = selectedSourceRange(reader, text);
    // Only a press takes the choice back. A selection also collapses by itself,
    // once the text it was in goes.
    if (!selected && !pressed) return;
    const next = selected ? passageAt(text, ...selected) : undefined;
    anchor.current = next?.firstLine;
    if (next) setPlace(next.firstLine);
    if (!isSamePassage(next, passage)) choose(next);
  });

  useEffect(() => {
    const reader = content.current!;
    const page = reader.ownerDocument;
    const listening = new AbortController();
    const { signal } = listening;
    let pressed = false;
    const release = () => {
      if (!pressed) return;
      pressed = false;
      // A press on a selection drops it only after the pointer is up.
      setTimeout(() => {
        if (!signal.aborted) takeSelection(true);
      });
    };
    reader.addEventListener(
      "pointerdown",
      ({ button, target }) => {
        pressed = button === 0 && !numberOf(target!);
      },
      { signal },
    );
    page.addEventListener("pointerup", release, { signal });
    page.addEventListener("pointercancel", release, { signal });
    page.addEventListener(
      "selectionchange",
      () => {
        if (!pressed) takeSelection(false);
      },
      { signal },
    );
    return () => listening.abort();
  }, []);

  useLayoutEffect(() => {
    const reader = content.current!;
    const isOwn = isSamePassage(passage, chosenHere.current);
    chosenHere.current = passage;
    if (!passage) {
      const selection = reader.ownerDocument.getSelection();
      if (!isOwn && reader.contains(selection?.anchorNode ?? null)) {
        selection!.removeAllRanges();
      }
      return;
    }
    if (excerpt === undefined) return;
    const range = rangeOf(reader, passage);
    if (!isOwn) {
      anchor.current = passage.firstLine;
      setPlace(passage.firstLine);
      const body = nearestVerticalScrollport(reader);
      if (body) {
        bringIntoView(range, body, bar.current);
        arriveAt(body);
      }
    }
    return paint(range);
  }, [
    text,
    passage?.firstLine,
    passage?.lastLine,
    passage?.firstColumn,
    passage?.lastColumn,
  ]);

  useLayoutEffect(() => {
    const line = tabStop.current;
    if (!line || line.ownerDocument.activeElement !== line) return;
    const region = nearestVerticalScrollport(line);
    if (region) {
      bringIntoView(line, region, bar.current);
    } else {
      line.scrollIntoView({ block: "nearest" });
    }
  }, [place, excerpt]);

  function pressNumber(event: MouseEvent<HTMLElement>) {
    const number = numberOf(event.target);
    if (!number) return;
    const line = Number(number.textContent);
    number.focus({ preventScroll: true });
    number.ownerDocument.getSelection()?.removeAllRanges();
    setPlace(line);
    if (event.shiftKey) return extendTo(line);
    anchor.current = line;
    const whole = { firstLine: line, lastLine: line };
    choose(isSamePassage(passage, whole) ? undefined : whole);
  }

  function moveAmongNumbers(event: KeyboardEvent<HTMLElement>) {
    selectAllInReader(event, content.current!);
    if (
      event.key === "Escape" &&
      passage &&
      !event.defaultPrevented &&
      !isImeKey(event.nativeEvent)
    ) {
      event.preventDefault();
      event.stopPropagation();
      if (!event.repeat) onPassageChange(undefined);
      return;
    }
    if (
      event.defaultPrevented ||
      event.altKey ||
      event.ctrlKey ||
      event.metaKey ||
      !numberOf(event.target)
    ) {
      return;
    }
    const next = {
      ArrowUp: place - 1,
      ArrowDown: place + 1,
      Home: 1,
      End: lines.length,
    }[event.key];
    if (next === undefined) return;
    event.preventDefault();
    if (next < 1 || next > lines.length) return;
    const number = numberAt(content.current!, next);
    number.focus({ preventScroll: true });
    setPlace(next);
    if (event.shiftKey) {
      extendTo(next);
    } else {
      anchor.current = next;
    }
  }

  return (
    <>
      <Announcement>{passage && nameOf(passage)}</Announcement>
      <div
        ref={useSharedRef(content, ref)}
        role="group"
        aria-label={label}
        dir="ltr"
        {...readerSourceProps}
        onMouseDown={(event) => {
          // A press on a number would start a selection of the text.
          if (numberOf(event.target)) event.preventDefault();
        }}
        onClick={pressNumber}
        onCopy={(event) => copyReaderSelection(event, text)}
        onKeyDown={moveAmongNumbers}
        {...stylex.props(styles.reader, type.code)}
        style={
          { "--line-digits": String(lines.length).length } as CSSProperties
        }
      >
        {lines.map((line, index) => {
          const number = index + 1;
          return (
            <Line
              key={number}
              number={number}
              text={line}
              chosen={
                passage !== undefined &&
                passage.firstLine <= number &&
                number <= passage.lastLine
              }
              tabStop={number === place ? tabStop : undefined}
            />
          );
        })}
      </div>
      {actions && passage && excerpt?.trim() && (
        <SelectionBar
          ref={bar}
          label={nameOf(passage)}
          clearLabel={actions.clearLabel}
          onClear={() => onPassageChange(undefined)}
          returnFocus={tabStop}
          actions={actions.items(passage, excerpt)}
        />
      )}
    </>
  );
}
