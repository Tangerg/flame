import {
  useTranslator,
  type ClientCommandInput,
  type SessionComponentContext,
  type SessionComponentProps,
  type TranscriptSearchInput,
} from "@flame/component-sdk";
import {
  FindBar,
  isConcealed,
  readingRangeLayout,
  type ReadingRangePosition,
} from "@flame/ui";
import {
  useEffect,
  useEffectEvent,
  useId,
  useLayoutEffect,
  useMemo,
  useRef,
  useState,
} from "react";
import { catalogs } from "./catalogs";
import {
  findMessageMatches,
  observeMessageChanges,
  type MessageMatch,
} from "./messageRanges";
import { SearchHighlights } from "./searchHighlights";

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
  const currentRange = search.matches[search.activeIndex]?.range;
  const readingWitness = useRef<{
    position?: ReadingRangePosition;
    frame: number[];
  }>({ frame: [] });
  useLayoutEffect(
    () =>
      open
        ? requestComplete(() => !!readingWitness.current.position)
        : undefined,
    [open, requestComplete],
  );
  const barRef = useRef<HTMLDivElement>(null);
  const inputRef = useRef<HTMLInputElement>(null);
  const openingInput = useRef<ClientCommandInput | undefined>(undefined);
  const focusReturn = useRef<(() => boolean) | null>(null);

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
        label: t("find"),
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
    // The same live range keeps its clipping observers through a fold's
    // layout. Replacing them during row measurement starts a second resize.
    if (current && rendered >= 0)
      matches[rendered] = { ...matches[rendered]!, range: current.range };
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
    const layout = range && readingRangeLayout(range, root);
    const frame = layout?.frame() ?? [];
    // Host geometry publication also refreshes ranges; keep a pending reflow's visible witness.
    if (retained < 0 || sameFrame(readingWitness.current.frame, frame)) {
      readingWitness.current = {
        position: layout?.visiblePosition(
          retained >= 0 ? readingWitness.current.position : undefined,
        ),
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

  useEffect(() => {
    const bar = barRef.current;
    const scroller = scrollport;
    if (!open || !currentRange || !bar) return;
    if (reader.indexOf(currentRange.startContainer) === undefined) return;
    const document = bar.ownerDocument;
    const layout = readingRangeLayout(currentRange, scroller);
    let live = true;
    const onResize = () => {
      if (!live) return;
      const frame = layout.frame();
      // The observer's initial delivery must not cancel an explicit Find jump.
      if (sameFrame(readingWitness.current.frame, frame)) return;
      // A keyboard toggle can move focus into the Dock. Preserve a visible
      // hit through layout, but only hold the transcript while Find owns focus.
      const { position } = readingWitness.current;
      if (position) {
        if (bar.contains(document.activeElement))
          reader.hold(currentRange.startContainer);
        revealMatch(reader, currentRange, position, false);
      }
      readingWitness.current.frame = layout.frame();
    };
    const onScroll = () => {
      // A resize can clamp the scroll position before ResizeObserver runs.
      if (live && sameFrame(readingWitness.current.frame, layout.frame()))
        readingWitness.current.position = layout.visiblePosition(
          readingWitness.current.position,
        );
    };
    const observer = new ResizeObserver(onResize);
    if (scroller.firstElementChild)
      observer.observe(scroller.firstElementChild);
    for (const element of layout.clips) {
      observer.observe(element);
      // An inner reader's scroll event does not cross its shadow boundary.
      element.addEventListener("scroll", onScroll, { passive: true });
    }
    return () => {
      live = false;
      observer.disconnect();
      for (const element of layout.clips)
        element.removeEventListener("scroll", onScroll);
    };
  }, [open, currentRange, reader, scrollport]);

  const reset = () => {
    highlights.clear();
    focusReturn.current = null;
    readingWitness.current = { frame: [] };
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
    const layout = range && readingRangeLayout(range, scrollport);
    readingWitness.current = {
      position: layout?.visiblePosition(),
      frame: layout?.frame() ?? [],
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
    // Wrapping the composer can shift the viewport center within the same
    // line. Stepping to that same hit should leave the page still.
    if (
      matches.length === 1 &&
      currentRange &&
      readingWitness.current.position
    ) {
      const hit = currentRange.getBoundingClientRect();
      const center =
        scrollport.getBoundingClientRect().top + scrollport.clientHeight / 2;
      if (hit.top <= center && hit.bottom >= center) return;
    }
    const nextIndex = (activeIndex + delta + matches.length) % matches.length;
    setSearch({ ...search, activeIndex: nextIndex });
    highlights.paint(
      matches.map((match) => match.range),
      nextIndex,
      reader.isDiagramText,
    );
    present(matches[nextIndex]?.range);
  };

  if (!open) return null;

  const { query, matches, activeIndex } = search;
  const total = matches.length;

  return (
    <>
      <style>{highlights.stylesheet()}</style>
      <FindBar
        ref={barRef}
        inputRef={inputRef}
        labels={{
          find: t("find"),
          previous: t("previous"),
          next: t("next"),
          close: reader.closeLabel,
        }}
        query={query}
        onQueryChange={changeQuery}
        current={total > 0 ? activeIndex + 1 : 0}
        total={total}
        onMove={(direction) => move(direction === "next" ? 1 : -1)}
        onClose={close}
      />
    </>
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

function sameFrame(previous: number[], next: number[]): boolean {
  return (
    previous.length === next.length &&
    previous.every((value, index) => value === next[index])
  );
}

// The plugin reveals nested text. The transcript alone moves its outer scrollport.
function revealMatch(
  reader: TranscriptSearchInput,
  range: Range,
  reason: "explicit" | ReadingRangePosition,
  animated: boolean,
): void {
  if (reader.indexOf(range.startContainer) === undefined) return;
  const word = readingRangeLayout(range, reader.scrollport).reveal(
    (element, words) =>
      reader.expandFold(element, reason === "explicit" ? words : undefined),
    reason === "explicit" ? "center" : reason,
  );
  if (!word) return;
  reader.reveal(range.startContainer, word, {
    center: reason === "explicit",
    animated,
    targetY: reason === "explicit" ? undefined : reason.centerY,
  });
}
