import { ChevronDown, ChevronUp, X } from "@flame/icons/react";
import {
  useTranslator,
  type ClientCommandInput,
  type SessionComponentContext,
  type SessionComponentProps,
  type TranscriptSearchInput,
} from "@flame/component-sdk";
import {
  isConcealed,
  isImeKey,
  Button,
  Tooltip,
  Icon,
  SearchField,
} from "@flame/ui";
import { color, font, fontSize, space } from "@flame/ui/tokens.stylex";
import {
  useEffect,
  useEffectEvent,
  useId,
  useLayoutEffect,
  useMemo,
  useRef,
  useState,
  type CSSProperties,
  type KeyboardEvent,
} from "react";
import { catalogs } from "./catalogs";
import {
  findMessageMatches,
  observeMessageChanges,
  type MessageMatch,
} from "./messageRanges";
import { SearchHighlights } from "./searchHighlights";

const styles = {
  bar: {
    display: "flex",
    flexWrap: "wrap",
    alignItems: "center",
    gap: space.s1,
    minWidth: 0,
    flexShrink: 0,
    paddingBlock: space.s1_5,
  },
  field: { flex: "1 1 10rem", minWidth: 0 },
  actions: {
    display: "flex",
    alignItems: "center",
    gap: space.s1,
    marginInlineStart: "auto",
  },
  count: {
    // Reserve the digits independently of padding so stepping through 1…999 keeps the field still.
    boxSizing: "content-box",
    minInlineSize: "9ch",
    textAlign: "end",
    paddingInline: space.s1_5,
    whiteSpace: "nowrap",
    color: color.foregroundFaint,
    fontSize: fontSize.uiSm,
    fontFamily: font.mono,
  },
} satisfies Record<string, CSSProperties>;

export function ConversationSearch(
  props: SessionComponentProps<TranscriptSearchInput>,
) {
  if (!props.input) return null;
  return (
    <Search
      reader={props.input}
      context={props.context}
      locale={props.locale}
    />
  );
}

type SearchState = {
  query: string;
  matches: MessageMatch[];
  activeIndex: number;
};

const EMPTY_SEARCH: SearchState = {
  query: "",
  matches: [],
  activeIndex: 0,
};

function Search({
  reader,
  context,
  locale,
}: {
  reader: TranscriptSearchInput;
  context: SessionComponentContext;
  locale: string;
}) {
  const t = useTranslator(catalogs, locale);
  const { registerCommand, sessionId } = context;
  const highlightId = useId();
  const highlights = useMemo(
    () => new SearchHighlights(highlightId, reader.literalSource),
    [highlightId, reader.literalSource],
  );
  const { scrollport, requestComplete } = reader;
  const [open, setOpen] = useState(false);
  const [search, setSearch] = useState<SearchState>(EMPTY_SEARCH);
  useLayoutEffect(
    () => (open ? requestComplete() : undefined),
    [open, requestComplete],
  );
  const barRef = useRef<HTMLDivElement>(null);
  const inputRef = useRef<HTMLInputElement>(null);
  const openingInput = useRef<ClientCommandInput | undefined>(undefined);
  const focusReturn = useRef<(() => boolean) | null>(null);
  const readingWitness = useRef({ visible: false, frame: [] as number[] });

  const requestOpen = useEffectEvent((initial?: ClientCommandInput) => {
    if (isConcealed(scrollport)) return;

    // Repeated Find from inside the bar keeps the original opener.
    if (!open || !barRef.current?.contains(document.activeElement)) {
      focusReturn.current =
        initial?.restoreFocus ?? captureFocusReturn(context.captureFocusReturn);
    }
    if (!open) {
      openingInput.current = initial;
      if (initial?.value) changeQuery(initial.value);
      setOpen(true);
      return;
    }
    inputRef.current?.focus();
    inputRef.current?.select();
  });

  useEffect(
    () =>
      registerCommand({
        id: "find",
        label: t("command"),
        combo: "Mod+F",
        run(invocation) {
          if (invocation.sessionId === sessionId)
            requestOpen(invocation.initialInput);
        },
      }),
    [registerCommand, sessionId, t],
  );

  // Retire the old registry entries before a replacement reader paints the same names.
  useLayoutEffect(() => () => highlights.clear(), [highlights]);

  useLayoutEffect(() => {
    const input = inputRef.current;
    if (!open || !input) return;
    const initial = openingInput.current;
    openingInput.current = undefined;
    input.focus();
    if (initial)
      input.setSelectionRange(
        initial.selectionStart,
        initial.selectionEnd,
        initial.selectionDirection,
      );
    else input.select();
  }, [open]);

  const refreshMatches = useEffectEvent(() => {
    if (!open || !search.query) return;
    const root = scrollport;
    const matches = findMessageMatches(search.query, reader);
    const current = search.matches[search.activeIndex];
    const rendered = current
      ? matches.findIndex(
          (match) =>
            match.message === current.message &&
            match.range.startContainer === current.range.startContainer &&
            match.range.startOffset === current.range.startOffset &&
            match.range.endContainer === current.range.endContainer &&
            match.range.endOffset === current.range.endOffset,
        )
      : -1;
    // Replaced text retires its live boundaries; retain the message occurrence only as a fallback.
    const retained =
      rendered >= 0
        ? rendered
        : current
          ? matches.findIndex(
              (match) =>
                match.message === current.message &&
                match.occurrence === current.occurrence,
            )
          : -1;
    const activeIndex =
      retained >= 0
        ? retained
        : Math.max(0, Math.min(search.activeIndex, matches.length - 1));
    setSearch({ ...search, matches, activeIndex });
    highlights.paint(
      matches.map((match) => match.range),
      activeIndex,
      reader.isDiagramText,
    );
    const range = matches[activeIndex]?.range;
    const frame = range ? readingFrame(range, root) : [];
    // Host geometry publication also refreshes ranges; keep a pending reflow's visible witness.
    if (retained < 0 || sameFrame(readingWitness.current.frame, frame)) {
      readingWitness.current = {
        visible:
          !!range &&
          !!barRef.current?.contains(document.activeElement) &&
          isReadable(range, root),
        frame,
      };
    }
  });

  const observing = open && search.query !== "";
  useLayoutEffect(() => {
    if (!observing) return;
    const stop = observeMessageChanges(reader, refreshMatches);
    // Source rendering can finish between the first query and this subscription.
    refreshMatches();
    return stop;
  }, [observing, reader]);

  const currentRange = search.matches[search.activeIndex]?.range;

  useEffect(() => {
    const bar = barRef.current;
    const scroller = scrollport;
    if (!open || !currentRange || !bar) return;
    if (reader.indexOf(currentRange.startContainer) === undefined) return;
    const document = bar.ownerDocument;
    let live = true;
    const onResize = () => {
      if (!live) return;
      const frame = readingFrame(currentRange, scroller);
      if (!bar.contains(document.activeElement))
        readingWitness.current.visible = false;
      if (readingWitness.current.visible)
        reader.hold(currentRange.startContainer);
      if (sameFrame(readingWitness.current.frame, frame)) return;
      if (readingWitness.current.visible)
        revealMatch(reader, currentRange, "reflow", false);
      readingWitness.current.frame = readingFrame(currentRange, scroller);
    };
    const onScroll = () => {
      // Native reflow can deliver a clamped scroll before ResizeObserver; that is not reading.
      if (
        !live ||
        !sameFrame(
          readingWitness.current.frame,
          readingFrame(currentRange, scroller),
        )
      )
        return;
      readingWitness.current.visible =
        bar.contains(document.activeElement) &&
        isReadable(currentRange, scroller);
    };
    const onFocus = () => {
      if (live)
        readingWitness.current.visible =
          bar.contains(document.activeElement) &&
          isReadable(currentRange, scroller);
    };
    const observer = new ResizeObserver(onResize);
    if (scroller.firstElementChild)
      observer.observe(scroller.firstElementChild);
    const clips = clippingAncestors(currentRange, scroller);
    for (const element of clips) {
      observer.observe(element);
      // An inner reader's scroll event does not cross its shadow boundary.
      element.addEventListener("scroll", onScroll, { passive: true });
    }
    document.addEventListener("focusin", onFocus);
    return () => {
      live = false;
      observer.disconnect();
      for (const element of clips)
        element.removeEventListener("scroll", onScroll);
      document.removeEventListener("focusin", onFocus);
    };
  }, [open, currentRange, reader, scrollport]);

  const reset = () => {
    highlights.clear();
    focusReturn.current = null;
    readingWitness.current = { visible: false, frame: [] };
    setSearch(EMPTY_SEARCH);
    setOpen(false);
  };

  const close = () => {
    const bar = barRef.current;
    const active = document.activeElement;
    const ownsFocus =
      !active || active === document.body || !!bar?.contains(active);
    const restore = focusReturn.current;
    const region = owningRegion(bar);
    reset();
    if (ownsFocus && !restore?.()) region?.focus({ preventScroll: true });
  };

  const present = (range: Range | undefined) => {
    if (range)
      revealMatch(reader, range, "explicit", reader.prefersAnimatedReveal());
    readingWitness.current = {
      visible: !!range && isReadable(range, scrollport),
      frame: range ? readingFrame(range, scrollport) : [],
    };
  };

  const changeQuery = (query: string) => {
    const found = findMessageMatches(query, reader);
    setSearch({ query, matches: found, activeIndex: 0 });
    highlights.paint(
      found.map((match) => match.range),
      0,
      reader.isDiagramText,
    );
    present(found[0]?.range);
  };

  const move = (delta: number) => {
    const { matches, activeIndex } = search;
    if (matches.length === 0) return;
    const nextIndex = (activeIndex + delta + matches.length) % matches.length;
    setSearch({ ...search, activeIndex: nextIndex });
    highlights.paint(
      matches.map((match) => match.range),
      nextIndex,
      reader.isDiagramText,
    );
    present(matches[nextIndex]?.range);
  };

  const onKeyDown = (event: KeyboardEvent<HTMLElement>) => {
    if (event.defaultPrevented || isImeKey(event.nativeEvent)) return;
    if (event.key === "Escape") {
      event.preventDefault();
      event.stopPropagation();
      close();
    } else if (event.key === "Enter" && event.target === inputRef.current) {
      event.preventDefault();
      move(event.shiftKey ? -1 : 1);
    }
  };

  if (!open) return null;

  const { query, matches, activeIndex } = search;
  const total = matches.length;

  return (
    <div
      ref={barRef}
      role="search"
      aria-label={t("label")}
      onKeyDownCapture={onKeyDown}
      style={styles.bar}
    >
      <style>{highlights.stylesheet()}</style>
      <SearchField
        variant="secondary"
        value={query}
        onValueChange={changeQuery}
        style={styles.field}
      >
        <SearchField.Group>
          <SearchField.SearchIcon />
          <SearchField.Input
            ref={inputRef}
            aria-label={t("label")}
            placeholder={t("placeholder")}
            autoCapitalize="none"
            autoCorrect="off"
            spellCheck={false}
          />
        </SearchField.Group>
      </SearchField>
      <div style={styles.actions}>
        <span role="status" style={styles.count}>
          {total > 0 ? `${activeIndex + 1} / ${total}` : query ? "0 / 0" : ""}
        </span>
        <Tooltip>
          <Button
            aria-label={t("prev")}
            disabled={total === 0}
            focusableWhenDisabled
            onClick={() => move(-1)}
            variant="ghost"
            isIconOnly
            size="sm"
          >
            <Icon glyph={ChevronUp} size="xs" />
          </Button>
          <Tooltip.Content>{`${t("prev")} (⇧⏎)`}</Tooltip.Content>
        </Tooltip>
        <Tooltip>
          <Button
            aria-label={t("next")}
            disabled={total === 0}
            focusableWhenDisabled
            onClick={() => move(1)}
            variant="ghost"
            isIconOnly
            size="sm"
          >
            <Icon glyph={ChevronDown} size="xs" />
          </Button>
          <Tooltip.Content>{`${t("next")} (⏎)`}</Tooltip.Content>
        </Tooltip>
        <Tooltip>
          <Button
            aria-label={reader.closeLabel}
            onClick={close}
            variant="ghost"
            isIconOnly
            size="sm"
          >
            <Icon glyph={X} size="xs" />
          </Button>
          <Tooltip.Content>{`${reader.closeLabel} (Esc)`}</Tooltip.Content>
        </Tooltip>
      </div>
    </div>
  );
}

function owningRegion(bar: HTMLElement | null): HTMLElement | null {
  return bar?.closest<HTMLElement>('[role="region"]') ?? null;
}

function captureFocusReturn(
  captureEditorFocus: SessionComponentContext["captureFocusReturn"],
): (() => boolean) | null {
  const element = document.activeElement;
  if (!(element instanceof HTMLElement) || element === document.body)
    return null;
  const restoreEditor = captureEditorFocus?.(element);
  return () => {
    if (!element.isConnected || isConcealed(element)) return false;
    if (restoreEditor) restoreEditor();
    else element.focus({ preventScroll: true });
    // A focus call on unrendered material is a no-op; only a landed focus counts.
    return document.activeElement === element;
  };
}

type Edges = { left: number; right: number; top: number; bottom: number };

const CLIPPING_OVERFLOW = new Set(["auto", "scroll", "hidden", "clip"]);

function composedParent(node: Node): Element | null {
  if ((node instanceof Element || node instanceof Text) && node.assignedSlot)
    return node.assignedSlot;
  const parent = node.parentNode;
  return parent instanceof ShadowRoot ? parent.host : node.parentElement;
}

// Innermost first, ending with the reader's own scrollport.
function clippingAncestors(range: Range, scroller: HTMLElement): Element[] {
  const clips: Element[] = [];
  for (
    let at = composedParent(range.startContainer);
    at;
    at = composedParent(at)
  ) {
    if (at === scroller) {
      clips.push(at);
      break;
    }
    const style = getComputedStyle(at);
    if (
      CLIPPING_OVERFLOW.has(style.overflowX) ||
      CLIPPING_OVERFLOW.has(style.overflowY)
    ) {
      clips.push(at);
    }
  }
  return clips;
}

function clipEdges(element: Element): Edges {
  const box = element.getBoundingClientRect();
  const style = getComputedStyle(element);
  const left = box.left + element.clientLeft;
  const top = box.top + element.clientTop;
  return {
    left: left + (parseFloat(style.scrollPaddingLeft) || 0),
    right:
      left + element.clientWidth - (parseFloat(style.scrollPaddingRight) || 0),
    top: top + (parseFloat(style.scrollPaddingTop) || 0),
    bottom:
      top + element.clientHeight - (parseFloat(style.scrollPaddingBottom) || 0),
  };
}

function rangeEdges(range: Range): Edges | null {
  const boxes = [...range.getClientRects()].filter(
    (box) => box.width > 0 && box.height > 0,
  );
  if (boxes.length === 0) return null;
  return {
    left: Math.min(...boxes.map((box) => box.left)),
    right: Math.max(...boxes.map((box) => box.right)),
    top: Math.min(...boxes.map((box) => box.top)),
    bottom: Math.max(...boxes.map((box) => box.bottom)),
  };
}

function isReadable(range: Range, scroller: HTMLElement): boolean {
  const word = rangeEdges(range);
  return (
    !!word &&
    clippingAncestors(range, scroller).every((element) => {
      const clip = clipEdges(element);
      return (
        word.left >= clip.left - 0.5 &&
        word.right <= clip.right + 0.5 &&
        word.top >= clip.top - 0.5 &&
        word.bottom <= clip.bottom + 0.5
      );
    })
  );
}

function readingFrame(range: Range, scroller: HTMLElement): number[] {
  return clippingAncestors(range, scroller).flatMap((element) => {
    const box = element.getBoundingClientRect();
    const clip = clipEdges(element);
    // Relative clip edges stay unchanged when a reader deliberately scrolls its ancestors.
    return [
      box.width,
      box.height,
      clip.left - box.left,
      clip.right - box.left,
      clip.top - box.top,
      clip.bottom - box.top,
    ];
  });
}

function sameFrame(previous: number[], next: number[]): boolean {
  return (
    previous.length === next.length &&
    previous.every((value, index) => value === next[index])
  );
}

function edgeDelta(
  start: number,
  end: number,
  min: number,
  max: number,
): number {
  if (start >= min - 0.5 && end <= max + 0.5) return 0;
  return start < min || end - start > max - min
    ? Math.floor(start - min)
    : Math.ceil(end - max);
}

// Scrolls each clipping reader inside the row until the match is visible;
// false when the match has no layout to reveal.
function revealWithinRow(
  range: Range,
  scroller: HTMLElement,
  reason: "explicit" | "reflow",
  expandFold: TranscriptSearchInput["expandFold"],
): boolean {
  for (const element of clippingAncestors(range, scroller)) {
    if (element === scroller) break;
    if (
      element instanceof HTMLElement &&
      expandFold(element, reason === "explicit" ? range : undefined)
    )
      continue;
    const word = rangeEdges(range);
    if (!word) return false;
    const clip = clipEdges(element);
    const left = edgeDelta(word.left, word.right, clip.left, clip.right);
    const top = edgeDelta(word.top, word.bottom, clip.top, clip.bottom);
    if (left === 0 && top === 0) continue;
    element.scrollTo({
      left: element.scrollLeft + left,
      top: element.scrollTop + top,
      behavior: "instant",
    });
  }
  return true;
}

// The plugin reveals nested text. The transcript alone moves its outer scrollport.
function revealMatch(
  reader: TranscriptSearchInput,
  range: Range,
  reason: "explicit" | "reflow",
  animated: boolean,
): void {
  if (reader.indexOf(range.startContainer) === undefined) return;
  if (!revealWithinRow(range, reader.scrollport, reason, reader.expandFold))
    return;
  const word = rangeEdges(range);
  if (word)
    reader.reveal(range.startContainer, word, {
      center: reason === "explicit",
      animated,
    });
}
