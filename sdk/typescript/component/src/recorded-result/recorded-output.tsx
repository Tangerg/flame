import { useReaderTranslator } from "./translate";
import {
  useLayoutEffect,
  useCallback,
  useMemo,
  useRef,
  useState,
  type Dispatch,
  type ReactNode,
  type RefObject,
  type SetStateAction,
} from "react";
import * as token from "@flame/ui/tokens.stylex";
import { ArrowDownToLine, CircleInfo, Search } from "@flame/icons/react";
import {
  ReadingList,
  type ReadingListHandle,
  Button,
  CodeCaption,
  CodeFrame,
  Metadata,
  Popover,
  copyReaderSelection,
  isImeKey,
  markReaderSource,
  quoteSourceProps,
  readerLineProps,
  readerSourceProps,
  scrollReaderWithForeignSelection,
  scrollWithHorizontalArrow,
  selectAllInReader,
  trackHorizontalScroll,
  useCodeWrap,
  Tooltip,
  Icon,
} from "@flame/ui";
import {
  codeLabels,
  type CapturedToolResult,
  type Translate,
} from "@flame/component-sdk";
import { ansiLineStyles, ansiText, renderAnsi } from "./ansi";
import {
  containsQuery,
  enterFind,
  findBar,
  FindField,
  isFindShortcut,
} from "./find";
import { frameInset } from "./frame";

const TOOL_OUTPUT_QUOTE_SOURCE = quoteSourceProps({ kind: "tool-output" });

const PREVIEW_LINES = 9;
const READER_HEIGHT_LIMIT = "min(24rem, 60vh)";

// Find exists only inside the expanded reader, and its query lives only while
// Find is open; one closed view keeps collapse and close from leaving either.
type OutputView =
  | { mode: "preview" }
  | { mode: "reading" }
  | { mode: "finding"; query: string; match: number };

const PREVIEW: OutputView = { mode: "preview" };
const READING: OutputView = { mode: "reading" };
const FINDING: OutputView = { mode: "finding", query: "", match: 0 };

function openFind(view: OutputView): OutputView {
  return view.mode === "finding" ? view : FINDING;
}

function matchingLines(lines: string[], query: string): number[] {
  if (!query) return [];
  return lines.flatMap((line, index) =>
    containsQuery(ansiText(line), query) ? [index] : [],
  );
}

type FindingView = Extract<OutputView, { mode: "finding" }>;

// Enter moves to the next match and Shift+Enter to the previous, wrapping.
function OutputFindBar({
  t,
  view,
  matchCount,
  fieldRef,
  onView,
  onClose,
}: {
  t: Translate;
  view: FindingView;
  matchCount: number;
  fieldRef: RefObject<HTMLInputElement | null>;
  onView: Dispatch<SetStateAction<OutputView>>;
  onClose(): void;
}) {
  return (
    <div data-slot="output-controls" style={findBar}>
      <FindField
        t={t}
        label={t("output.search")}
        fieldLabel={t("output.field")}
        value={view.query}
        fieldRef={fieldRef}
        status={
          view.query && (
            <span role="status">
              {matchCount
                ? t("output.matchCount", {
                    current: (view.match % matchCount) + 1,
                    total: matchCount,
                  })
                : t("output.noMatches")}
            </span>
          )
        }
        onChange={(query) => onView({ mode: "finding", query, match: 0 })}
        onClose={onClose}
        onEnter={(backward) => {
          if (matchCount)
            onView((current) =>
              current.mode === "finding"
                ? {
                    ...current,
                    match:
                      (current.match + (backward ? matchCount - 1 : 1)) %
                      matchCount,
                  }
                : current,
            );
        }}
      />
    </div>
  );
}

function OutputCaptionActions({
  t,
  view,
  hasEarlier,
  totalLines,
  atEnd,
  onToggle,
  onJumpToLatest,
  onFind,
}: {
  t: Translate;
  view: OutputView;
  hasEarlier: boolean;
  totalLines: number;
  atEnd: boolean | undefined;
  onToggle(origin: HTMLElement): void;
  onJumpToLatest(): void;
  onFind(): void;
}) {
  const expanded = view.mode !== "preview";
  return (
    <>
      {hasEarlier && (
        <Button
          aria-expanded={expanded}
          onClick={(event) => onToggle(event.currentTarget)}
          variant="ghost"
          size="sm"
        >
          {expanded
            ? t("output.collapse")
            : t("output.showAll", {
                total: totalLines,
              })}
        </Button>
      )}
      {expanded && atEnd === false && (
        <Tooltip>
          <Button
            aria-label={t("output.jumpToLatest")}
            onClick={onJumpToLatest}
            variant="ghost"
            isIconOnly
            size="sm"
          >
            <Icon glyph={ArrowDownToLine} size="xs" />
          </Button>
          <Tooltip.Content>{t("output.jumpToLatest")}</Tooltip.Content>
        </Tooltip>
      )}
      {expanded && view.mode !== "finding" && (
        <Tooltip>
          <Button
            aria-label={t("find.open")}
            onClick={onFind}
            variant="ghost"
            isIconOnly
            size="sm"
          >
            <Icon glyph={Search} size="xs" />
          </Button>
          <Tooltip.Content>{t("find.open")}</Tooltip.Content>
        </Tooltip>
      )}
    </>
  );
}

type OutputPage = NonNullable<CapturedToolResult["outputPage"]>;

function OutputPageDetails({ page, t }: { page: OutputPage; t: Translate }) {
  const label = t("output.details");
  return (
    <Popover>
      <Tooltip.Button aria-label={label} variant="ghost" isIconOnly size="sm">
        <Icon glyph={CircleInfo} size="xs" />
      </Tooltip.Button>
      <Popover.Content placement="top end" aria-label={label}>
        <Popover.Dialog>
          <div
            style={{
              display: "grid",
              gap: token.space.s1,
              padding: token.space.s2,
            }}
          >
            <Metadata>
              {t("output.byteRange", {
                start: String(page.offset),
                end: String(page.nextOffset),
              })}
            </Metadata>
            {page.shellId && (
              <Metadata>{t("output.shell", { id: page.shellId })}</Metadata>
            )}
            {page.status && <Metadata>{page.status}</Metadata>}
          </div>
        </Popover.Dialog>
      </Popover.Content>
    </Popover>
  );
}

export function RecordedOutput({
  text,
  page,
  locale,
}: {
  text: string;
  page?: OutputPage;
  locale: string;
}) {
  const t = useReaderTranslator(locale);
  const details = page && <OutputPageDetails page={page} t={t} />;
  const notices = [];
  if (page?.hasMore) notices.push(t("result.morePages"));
  else if (page && page.offset > 0) notices.push(t("output.partial"));
  if (page?.dropped) notices.push(t("output.incomplete"));
  if (page?.status === "still running") notices.push(t("output.running"));

  return (
    <>
      {notices.length > 0 && (
        <Metadata style={{ marginBlockEnd: token.space.s1_5 }}>
          {notices.join(" · ")}
        </Metadata>
      )}
      {text === "" ? (
        <div
          style={{
            display: "flex",
            flexWrap: "wrap",
            alignItems: "center",
            gap: token.space.s1_5,
          }}
        >
          <Metadata>{t("output.empty")}</Metadata>
          {details}
        </div>
      ) : (
        <OutputReader text={text} details={details} t={t} />
      )}
    </>
  );
}

function OutputReader({
  text,
  details,
  t,
}: {
  text: string;
  details?: ReactNode;
  t: Translate;
}) {
  const wrapped = useCodeWrap();
  const lines = useMemo(() => text.replace(/\n$/, "").split("\n"), [text]);
  const lineIndices = useMemo(
    () => lines.map((_line, index) => index),
    [lines],
  );
  const lineStyles = useMemo(() => ansiLineStyles(text), [text]);
  const source = useMemo(() => ansiText(text), [text]);
  const [view, setView] = useState<OutputView>(PREVIEW);
  const expanded = view.mode !== "preview";
  const finding = view.mode === "finding";
  const query = finding ? view.query : "";
  const [atEnd, setAtEnd] = useState<boolean>();
  const preview = useRef<HTMLDivElement>(null);
  const reader = useRef<ReadingListHandle>(null);
  const search = useRef<HTMLInputElement>(null);
  const expansion = useRef<{ origin: HTMLElement; source: string } | null>(
    null,
  );
  const matches = useMemo(() => matchingLines(lines, query), [lines, query]);
  const selected =
    finding && matches.length
      ? matches[view.match % matches.length]
      : undefined;
  useLayoutEffect(() => {
    if (selected !== undefined)
      void reader.current?.scrollToKey({
        key: String(selected),
        animated: false,
        viewPosition: 0.5,
      });
  }, [view, selected]);
  useLayoutEffect(() => {
    const intent = expansion.current;
    if (
      !expanded ||
      !intent ||
      intent.source !== text ||
      intent.origin.ownerDocument.activeElement !== intent.origin
    )
      return;
    expansion.current = null;
    reader.current?.getScrollableNode()?.focus({ preventScroll: true });
  }, [expanded, text]);
  useLayoutEffect(() => {
    const viewport = expanded
      ? reader.current?.getScrollableNode()
      : preview.current;
    if (viewport) return trackHorizontalScroll(viewport).disconnect;
  }, [expanded, text]);
  useLayoutEffect(() => {
    const viewport = preview.current;
    // A wrapped tail can be taller than the preview. Start with its latest line.
    if (!expanded && wrapped && viewport)
      viewport.scrollTop = viewport.scrollHeight;
  }, [expanded, wrapped, text]);
  useLayoutEffect(() => {
    if (finding) enterFind(search.current);
  }, [finding]);
  const closeFind = () => {
    setView(READING);
    reader.current?.getScrollableNode()?.focus({ preventScroll: true });
  };
  const previewStart = Math.max(0, lines.length - PREVIEW_LINES);
  const row = useCallback(
    (index: number) => (
      <div
        data-slot="search-line"
        {...readerLineProps(expanded ? index : index - previewStart)}
        data-current-match={selected === index ? "" : undefined}
        style={{
          minHeight: "1lh",
          whiteSpace: wrapped ? "pre-wrap" : "pre",
          overflowWrap: wrapped ? "anywhere" : undefined,
          minWidth: "100%",
          width: wrapped ? undefined : "max-content",
          paddingInline: expanded
            ? `calc(${frameInset} - ${token.edge.focusInset})`
            : frameInset,
          backgroundColor:
            selected === index ? token.surface.selected : undefined,
        }}
      >
        <span data-output-line={index}>
          {renderAnsi(lines[index]!, lineStyles[index]!)}
        </span>
      </div>
    ),
    [expanded, selected, previewStart, lines, lineStyles, wrapped],
  );
  return (
    <CodeFrame>
      <CodeCaption
        language={t("output.caption")}
        code={source}
        labels={codeLabels(t, t("output.copy"))}
      >
        {details}
        <OutputCaptionActions
          t={t}
          view={view}
          hasEarlier={previewStart > 0}
          totalLines={lines.length}
          atEnd={atEnd}
          onToggle={(origin) => {
            if (expanded) {
              origin.focus({ preventScroll: true });
              expansion.current = null;
              setView(PREVIEW);
            } else {
              expansion.current = { origin, source: text };
              setView(READING);
            }
          }}
          onJumpToLatest={() => {
            void reader.current?.scrollToEnd({ animated: false });
            reader.current?.getScrollableNode()?.focus({ preventScroll: true });
          }}
          onFind={() => setView(openFind)}
        />
      </CodeCaption>
      {view.mode === "finding" && (
        <OutputFindBar
          t={t}
          view={view}
          matchCount={matches.length}
          fieldRef={search}
          onView={setView}
          onClose={closeFind}
        />
      )}
      <div
        ref={preview}
        role={expanded ? undefined : "region"}
        aria-label={expanded ? undefined : t("output.preview")}
        tabIndex={expanded ? undefined : 0}
        {...(expanded ? undefined : readerSourceProps)}
        {...TOOL_OUTPUT_QUOTE_SOURCE}
        onKeyDown={(event) => {
          selectAllInReader(event);
          if (!expanded) {
            if (event.cancelable && !isImeKey(event.nativeEvent))
              scrollWithHorizontalArrow(event);
            scrollReaderWithForeignSelection(event, "both", "nearest");
          }
          if (expanded && isFindShortcut(event)) {
            event.preventDefault();
            event.stopPropagation();
            setView(openFind);
            enterFind(search.current);
          }
        }}
        onCopy={(event) =>
          copyReaderSelection(
            event,
            expanded
              ? source
              : lines.slice(previewStart).map(ansiText).join("\n"),
          )
        }
        style={{
          fontFamily: token.font.mono,
          fontSize: token.fontSize.code,
          lineHeight: token.leading.relaxed,
          minHeight: 0,
          display: "flex",
          flexDirection: "column",
          height:
            expanded && !wrapped
              ? `calc(${lines.length}lh + ${frameInset} + 2 * ${token.edge.focusInset})`
              : undefined,
          maxHeight: expanded || wrapped ? READER_HEIGHT_LIMIT : undefined,
          overflowX: expanded ? undefined : "auto",
          overscrollBehaviorX: expanded ? undefined : "contain",
          paddingBlockEnd: expanded ? undefined : frameInset,
        }}
      >
        {expanded ? (
          <ReadingList
            ref={reader}
            className={
              wrapped
                ? "reading-focus-edge"
                : "reading-focus-edge reading-unwrapped-rows"
            }
            style={wrapped ? { flexDirection: "column" } : undefined}
            data={lineIndices}
            keyExtractor={String}
            label={t("output.region")}
            maintainScrollAtEndThreshold={0}
            onFollowChange={(list, value) => {
              setAtEnd(value);
              const node = list.getScrollableNode();
              if (node) markReaderSource(node);
            }}
            renderItem={row}
          />
        ) : (
          lines
            .slice(previewStart)
            .map((_line, offset) => (
              <div key={previewStart + offset}>
                {row(previewStart + offset)}
              </div>
            ))
        )}
      </div>
    </CodeFrame>
  );
}
