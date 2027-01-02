import * as token from "@flame/ui/tokens.stylex";
import { Search } from "@flame/icons/react";
import {
  useCallback,
  useLayoutEffect,
  useMemo,
  useRef,
  type CSSProperties,
  type ReactNode,
  type RefObject,
} from "react";
import {
  CodeActions,
  FindBar,
  Icon,
  LatestButton,
  ReadingList,
  type ReadingListHandle,
  ScrollFrame,
  Tooltip,
  copyReaderSelection,
  isFindKey,
  markReaderSource,
  quoteSourceProps,
  readerLineProps,
  readingViewport,
  selectAllInReader,
  trackHorizontalScroll,
  useCodeWrap,
  useReadingState,
} from "@flame/ui";
import { codeLabels, type Translate } from "@flame/component-sdk";
import { enterFind } from "./find";
import { currentMatch, renderLine, type TextMatch } from "./terminal-line";
import { plainText, type TerminalLine } from "./terminal-text";

export const outputSource = quoteSourceProps({ kind: "tool-output" });

export const outputText: CSSProperties = {
  fontFamily: token.font.mono,
  fontVariantLigatures: "none",
  fontSize: token.fontSize.code,
  lineHeight: token.leading.relaxed,
};
// The first line shares the height of the controls beside it.
const besideControls = `calc((${token.layout.controlHeightSm} - 1lh) / 2)`;
export const outputHead: CSSProperties = {
  flex: 1,
  minWidth: 0,
  margin: 0,
  paddingBlock: besideControls,
};
const findPlace: CSSProperties = {
  position: "absolute",
  zIndex: 1,
  insetBlockStart: 0,
  insetInlineEnd: token.space.s2,
  width: `min(20rem, calc(100% - 2 * ${token.space.s2}))`,
  fontFamily: token.font.sans,
};

export function OutputCommand({
  text,
  prompt = "$",
  t,
}: {
  text: string;
  prompt?: string;
  t: Translate;
}) {
  return (
    <ScrollFrame
      bare
      label={t("output.command")}
      style={{
        ...outputText,
        maxHeight: `calc(8lh + 2 * ${besideControls})`,
        paddingBlock: besideControls,
      }}
    >
      <pre
        style={{
          margin: 0,
          font: "inherit",
          whiteSpace: "pre-wrap",
          overflowWrap: "anywhere",
          color: token.color.foreground,
          fontWeight: token.weight.medium,
        }}
      >
        <span
          aria-hidden="true"
          style={{ color: token.color.foregroundFaint, userSelect: "none" }}
        >
          {prompt + " "}
        </span>
        {text}
      </pre>
    </ScrollFrame>
  );
}

interface OutputMatch extends TextMatch {
  readonly line: number;
}

function findMatches(
  lines: readonly TerminalLine[],
  query: string,
): OutputMatch[] {
  if (!query) return [];
  const pattern = new RegExp(
    query.replace(/[.*+?^${}()|[\]\\]/g, "\\$&"),
    "gi",
  );
  return lines.flatMap(({ text }, line) =>
    Array.from(text.matchAll(pattern), ({ index, 0: found }) => ({
      line,
      start: index,
      end: index + found.length,
    })),
  );
}

/** What someone looks for. It lasts while the find bar is open. */
export interface OutputSearch {
  readonly query: string;
  readonly match: number;
}

export function OutputLine({
  line,
  index,
  inset,
  wrapped,
  matches,
  current,
}: {
  line: TerminalLine;
  index: number;
  inset: string;
  wrapped: boolean;
  matches?: readonly TextMatch[];
  current?: TextMatch;
}) {
  return (
    <div
      {...readerLineProps(index)}
      data-copyable=""
      style={{
        // WebKit paints a selected block from edge to edge, a flex item only as far as its words.
        display: "flex",
        minHeight: "1lh",
        whiteSpace: wrapped ? "pre-wrap" : "pre",
        overflowWrap: wrapped ? "anywhere" : undefined,
        minWidth: "100%",
        width: wrapped ? undefined : "max-content",
        paddingInline: inset,
      }}
    >
      <span>{renderLine(line, matches, current)}</span>
    </div>
  );
}

/** Every line of an output, from its end. It keeps up with lines that are added. */
export function OutputLines({
  reader,
  lines,
  inset,
  footer,
  endRoom,
  search,
  onSearch,
  t,
}: {
  reader: RefObject<ReadingListHandle | null>;
  lines: readonly TerminalLine[];
  inset: string;
  footer?: ReactNode;
  /** Stays free below the last line. */
  endRoom: string;
  search: OutputSearch | null;
  onSearch(search: OutputSearch | null): void;
  t: Translate;
}) {
  const wrapped = useCodeWrap();
  const field = useRef<HTMLInputElement>(null);
  const [followed, follow] = useReadingState();
  const rows = useMemo(() => lines.map((_line, index) => index), [lines]);
  const query = search?.query ?? "";
  const matches = useMemo(() => findMatches(lines, query), [lines, query]);
  const matchesByLine = useMemo(
    () => Map.groupBy(matches, ({ line }) => line),
    [matches],
  );
  const position =
    search && matches.length ? search.match % matches.length : -1;
  const current = matches[position];
  const currentLine = current?.line;
  const currentStart = current?.start;
  useLayoutEffect(() => {
    const list = reader.current;
    if (currentLine === undefined || !list) return;
    void list
      .scrollToKey({
        key: String(currentLine),
        animated: false,
        viewPosition: 0.5,
      })
      .then(() => {
        const viewport = readingViewport(list);
        if (!viewport) return;
        currentMatch(viewport)?.scrollIntoView({
          block: "nearest",
          inline: "nearest",
        });
      });
  }, [reader, search, currentLine, currentStart]);
  const finding = search !== null;
  useLayoutEffect(() => {
    if (finding) enterFind(field.current);
  }, [finding]);
  useLayoutEffect(() => {
    const viewport = readingViewport(followed?.list);
    if (!viewport) return;
    markReaderSource(viewport);
    return trackHorizontalScroll(viewport);
  }, [followed?.list]);
  const renderRow = useCallback(
    (index: number) => (
      <OutputLine
        line={lines[index]!}
        index={index}
        inset={inset}
        wrapped={wrapped}
        matches={matchesByLine.get(index)}
        current={current}
      />
    ),
    [lines, inset, wrapped, matchesByLine, current],
  );
  return (
    <div
      {...outputSource}
      onKeyDown={(event) => {
        selectAllInReader(event);
        if (event.defaultPrevented || !isFindKey(event.nativeEvent)) return;
        event.preventDefault();
        event.stopPropagation();
        onSearch(search ?? { query: "", match: 0 });
        enterFind(field.current);
      }}
      onCopy={(event) => copyReaderSelection(event, plainText(lines))}
      style={{
        ...outputText,
        position: "relative",
        display: "flex",
        flex: 1,
        flexDirection: "column",
        minHeight: 0,
      }}
    >
      {search && (
        <div style={findPlace}>
          <FindBar
            inputRef={field}
            labels={{
              find: t("output.field"),
              previous: t("find.previous"),
              next: t("find.next"),
              close: t("find.close"),
            }}
            query={query}
            current={position + 1}
            total={matches.length}
            onQueryChange={(query) => onSearch({ query, match: 0 })}
            onMove={(direction) => {
              const step = direction === "next" ? 1 : matches.length - 1;
              onSearch({ query, match: (position + step) % matches.length });
            }}
            onClose={() => {
              onSearch(null);
              readingViewport(reader.current)?.focus({ preventScroll: true });
            }}
          />
        </div>
      )}
      <ReadingList
        ref={reader}
        wrapped={wrapped}
        data={rows}
        footer={footer}
        endRoom={endRoom}
        keyExtractor={String}
        label={t("output.region")}
        maintainScrollAtEndThreshold={0}
        onFollowChange={follow}
        renderItem={renderRow}
      />
      <LatestButton
        label={t("output.jumpToLatest")}
        reader={followed}
        isInstant
      />
    </div>
  );
}

/** Opens and closes the find bar of an output that is open in full. */
export function OutputFind({
  search,
  onSearch,
  t,
}: {
  search: OutputSearch | null;
  onSearch(search: OutputSearch | null): void;
  t: Translate;
}) {
  return (
    <Tooltip.Button
      aria-label={t("find.open")}
      aria-expanded={search !== null}
      onClick={() => onSearch(search ? null : { query: "", match: 0 })}
      variant="ghost"
      isIconOnly
      size="sm"
    >
      <Icon glyph={Search} />
    </Tooltip.Button>
  );
}

export function OutputActions({
  lines,
  quiet,
  children,
  t,
}: {
  lines: readonly TerminalLine[];
  quiet?: boolean;
  children?: ReactNode;
  t: Translate;
}) {
  return (
    <CodeActions
      code={() => plainText(lines)}
      labels={codeLabels(t, t("output.copy"))}
      quiet={quiet}
    >
      {children}
    </CodeActions>
  );
}
