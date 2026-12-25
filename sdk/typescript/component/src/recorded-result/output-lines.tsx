import * as token from "@flame/ui/tokens.stylex";
import { Search } from "@flame/icons/react";
import {
  useCallback,
  useLayoutEffect,
  useMemo,
  useRef,
  useState,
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
  Tooltip,
  copyReaderSelection,
  isFindKey,
  markReaderSource,
  quoteSourceProps,
  readerLineProps,
  selectAllInReader,
  trackHorizontalScroll,
  useCodeWrap,
} from "@flame/ui";
import { codeLabels, type Translate } from "@flame/component-sdk";
import { enterFind } from "./find";
import { renderLine, type TextMatch } from "./terminal-line";
import { plainText, type TerminalLine } from "./terminal-text";

export const outputSource = quoteSourceProps({ kind: "tool-output" });

export const outputText: CSSProperties = {
  fontFamily: token.font.mono,
  fontSize: token.fontSize.code,
  lineHeight: token.leading.relaxed,
};
export const outputHead: CSSProperties = {
  flex: 1,
  minWidth: 0,
  margin: 0,
  // The first line shares the height of the controls beside it.
  paddingBlock: `calc((var(--control-height-sm) - 1lh) / 2)`,
};
const findPlace: CSSProperties = {
  position: "absolute",
  zIndex: 1,
  insetBlockStart: 0,
  insetInlineEnd: token.space.s2,
  width: `min(20rem, calc(100% - 2 * ${token.space.s2}))`,
  fontFamily: token.font.sans,
};

export function OutputCommand({ text }: { text: string }) {
  return (
    <pre
      style={{
        ...outputText,
        ...outputHead,
        maxHeight: "8lh",
        overflowY: "auto",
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
        {"$ "}
      </span>
      {text}
    </pre>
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
      style={{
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
  search,
  onSearch,
  t,
}: {
  reader: RefObject<ReadingListHandle | null>;
  lines: readonly TerminalLine[];
  inset: string;
  footer?: ReactNode;
  search: OutputSearch | null;
  onSearch(search: OutputSearch | null): void;
  t: Translate;
}) {
  const wrapped = useCodeWrap();
  const field = useRef<HTMLInputElement>(null);
  const [followed, setFollowed] = useState<{
    list: ReadingListHandle;
    atEnd: boolean;
  }>();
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
      .then(() =>
        list
          .getScrollableNode()
          ?.querySelector("mark[data-current]")
          ?.scrollIntoView({ block: "nearest", inline: "nearest" }),
      );
  }, [reader, search, currentLine, currentStart]);
  const finding = search !== null;
  useLayoutEffect(() => {
    if (finding) enterFind(field.current);
  }, [finding]);
  useLayoutEffect(() => {
    const viewport = reader.current?.getScrollableNode();
    if (viewport) return trackHorizontalScroll(viewport).disconnect;
  }, [reader]);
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
              reader.current
                ?.getScrollableNode()
                ?.focus({ preventScroll: true });
            }}
          />
        </div>
      )}
      <ReadingList
        ref={reader}
        className={
          wrapped
            ? "reading-focus-edge"
            : "reading-focus-edge reading-unwrapped-rows"
        }
        style={wrapped ? { flexDirection: "column" } : undefined}
        data={rows}
        footer={footer}
        keyExtractor={String}
        label={t("output.region")}
        maintainScrollAtEndThreshold={0}
        onFollowChange={(list, atEnd) => {
          setFollowed({ list, atEnd: atEnd !== false });
          const node = list.getScrollableNode();
          if (node) markReaderSource(node);
        }}
        renderItem={renderRow}
      />
      <LatestButton
        label={t("output.jumpToLatest")}
        list={followed?.list}
        atEnd={followed?.atEnd !== false}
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
  children,
  t,
}: {
  lines: readonly TerminalLine[];
  children?: ReactNode;
  t: Translate;
}) {
  const copied = useCallback(() => plainText(lines), [lines]);
  return (
    <CodeActions code={copied} labels={codeLabels(t, t("output.copy"))}>
      {children}
    </CodeActions>
  );
}
