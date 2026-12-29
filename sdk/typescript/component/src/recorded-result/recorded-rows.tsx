import { useReaderTranslator } from "./translate";
import {
  Fragment,
  useLayoutEffect,
  useMemo,
  useRef,
  useState,
  type CSSProperties,
  type Ref,
} from "react";
import * as token from "@flame/ui/tokens.stylex";
import { Search } from "@flame/icons/react";
import { codeLabels, type Translate } from "@flame/component-sdk";
import {
  Button,
  CodeCaption,
  CodeFrame,
  Metadata,
  RecordBody,
  RecordMeta,
  copyReaderSelection,
  isFindKey,
  RecordSummary,
  selectAllInReader,
  Tooltip,
  Icon,
} from "@flame/ui";
import { containsQuery, enterFind, findBar, FindField } from "./find";
import { frameInset } from "./frame";
import { rowText, type Row } from "./rows";
import { renderLine } from "./terminal-line";
import { terminalLines } from "./terminal-text";

const RESULT_PAGE_ROWS = 40;

export function RecordedRows({
  label,
  source,
  recorded,
  continues,
  notice,
  emptyMessage,
  locale,
}: {
  label: string;
  source: string;
  recorded: Row[];
  continues?: boolean;
  notice?: string;
  emptyMessage?: string;
  locale: string;
}) {
  const t = useReaderTranslator(locale);
  const [unfilteredVisible, setUnfilteredVisible] = useState(RESULT_PAGE_ROWS);
  const [find, setFind] = useState<{ query: string; visible: number } | null>(
    null,
  );
  const finding = find !== null;
  const filter = find?.query ?? "";
  const visible = find?.query ? find.visible : unfilteredVisible;
  const viewport = useRef<HTMLDivElement>(null);
  const unfilteredScrollTop = useRef<number | null>(null);
  const search = useRef<HTMLInputElement>(null);
  const firstRevealed = useRef<HTMLDivElement>(null);
  const continuation = useRef<{
    origin: HTMLButtonElement;
    activeElement: Element | null;
  } | null>(null);
  useLayoutEffect(() => {
    const intent = continuation.current;
    continuation.current = null;
    const node = viewport.current;
    const row = firstRevealed.current;
    if (
      !intent ||
      !node ||
      !row ||
      (node.ownerDocument.activeElement !== intent.origin &&
        node.ownerDocument.activeElement !== intent.activeElement &&
        !(
          intent.activeElement === intent.origin &&
          !intent.origin.isConnected &&
          node.ownerDocument.activeElement === node.ownerDocument.body
        ))
    ) {
      return;
    }
    node.scrollTop +=
      row.getBoundingClientRect().top -
      node.getBoundingClientRect().top -
      node.clientTop;
    node.focus();
  }, [visible]);
  useLayoutEffect(() => {
    if (finding) enterFind(search.current);
  }, [finding]);
  useLayoutEffect(() => {
    const node = viewport.current;
    if (!node) return;
    if (filter) {
      node.scrollTop = 0;
    } else if (unfilteredScrollTop.current !== null) {
      node.scrollTop = unfilteredScrollTop.current;
      unfilteredScrollTop.current = null;
    }
  }, [filter]);
  function openFind() {
    setFind((current) => current ?? { query: "", visible: RESULT_PAGE_ROWS });
  }
  function changeFilter(query: string) {
    if (query === filter) return;
    // Empty Find still uses the normal reader and its current position.
    if (!filter) {
      unfilteredScrollTop.current = viewport.current?.scrollTop ?? null;
    }
    continuation.current = null;
    setFind({ query, visible: RESULT_PAGE_ROWS });
  }
  function closeFind() {
    if (filter) continuation.current = null;
    setFind(null);
    viewport.current?.focus({ preventScroll: true });
  }
  function showMore(origin: HTMLButtonElement) {
    continuation.current = {
      origin,
      activeElement: origin.ownerDocument.activeElement,
    };
    if (filter) {
      setFind((current) =>
        current?.query === filter
          ? { ...current, visible: current.visible + RESULT_PAGE_ROWS }
          : current,
      );
    } else {
      setUnfilteredVisible((current) => current + RESULT_PAGE_ROWS);
    }
  }
  const matching = useMemo(
    () =>
      filter
        ? recorded.filter((row) => containsQuery(rowText(row), filter))
        : recorded,
    [recorded, filter],
  );
  const presented = matching.slice(0, visible);
  const lastSource = recorded.findLast((row) => row.kind === "source");
  const numberWidth = `${String(lastSource?.number ?? 1).length}ch`;
  return (
    <div
      style={{
        display: "flex",
        flexDirection: "column",
        minWidth: 0,
        maxHeight: "min(50vh, 24rem)",
      }}
    >
      <CodeFrame data-slot="recorded-result">
        <CodeCaption
          language={label}
          code={source}
          labels={codeLabels(t, t("result.copy"))}
          wrappable={false}
        >
          {continues && <RecordMeta>{t("result.morePages")}</RecordMeta>}
          {notice && <RecordMeta>{notice}</RecordMeta>}
          {recorded.length > RESULT_PAGE_ROWS && (
            <span role="status" style={{ fontVariantNumeric: "tabular-nums" }}>
              {filter
                ? t("result.countMatches", {
                    shown: Math.min(visible, matching.length),
                    total: matching.length,
                  })
                : t("result.countRows", {
                    shown: Math.min(visible, matching.length),
                    total: matching.length,
                  })}
            </span>
          )}
          {!finding && (
            <Tooltip>
              <Button
                aria-label={t("find.open")}
                onClick={openFind}
                variant="ghost"
                isIconOnly
                size="sm"
              >
                <Icon glyph={Search} />
              </Button>
              <Tooltip.Content>{t("find.open")}</Tooltip.Content>
            </Tooltip>
          )}
        </CodeCaption>
        {finding && (
          <div data-slot="recorded-result-controls" style={findBar}>
            <FindField
              t={t}
              label={t("result.search")}
              fieldLabel={t("result.filter")}
              value={filter}
              fieldRef={search}
              onChange={changeFilter}
              onClose={closeFind}
            />
          </div>
        )}
        <div
          ref={viewport}
          data-slot="recorded-result-viewport"
          role="region"
          aria-label={t("result.region")}
          tabIndex={0}
          data-focus-inset=""
          style={{
            minWidth: 0,
            minHeight: 0,
            overflow: "auto",
            overscrollBehavior: "contain auto",
            scrollPaddingBlock: token.layout.controlGap,
            paddingInline: frameInset,
            paddingBlockEnd: frameInset,
          }}
          onKeyDown={(event) => {
            if (!event.defaultPrevented && isFindKey(event.nativeEvent)) {
              event.preventDefault();
              event.stopPropagation();
              openFind();
              enterFind(search.current);
            }
            selectAllInReader(event);
          }}
          onCopy={(event) =>
            copyReaderSelection(event, presented.map(rowText).join("\n"))
          }
        >
          {/* Select All bounds its Range by this region's child offsets, which
              filtering and paging would shift; one stable child keeps it whole. */}
          <div>
            {presented.map((row, index) => (
              <RecordedRow
                key={index}
                ref={
                  index === visible - RESULT_PAGE_ROWS
                    ? firstRevealed
                    : undefined
                }
                row={row}
                first={index === 0}
                numberWidth={numberWidth}
                t={t}
              />
            ))}
            {!recorded.length ? (
              <Metadata>{emptyMessage ?? t("result.empty")}</Metadata>
            ) : (
              !matching.length && <Metadata>{t("result.noMatches")}</Metadata>
            )}
            {matching.length > visible && (
              <Button
                onClick={(event) => showMore(event.currentTarget)}
                style={{ marginBlockStart: token.layout.controlGap }}
                variant="ghost"
              >
                {t("result.showMore", {
                  rows: Math.min(RESULT_PAGE_ROWS, matching.length - visible),
                })}
              </Button>
            )}
          </div>
        </div>
      </CodeFrame>
    </div>
  );
}

// Code-like rows keep the monospaced reading face; entries and prose do not.
const MONO_ROWS = new Set<Row["kind"]>(["source", "located"]);

function rowStyle(
  row: Row,
  first: boolean,
  numberWidth: string,
): CSSProperties {
  const mono = MONO_ROWS.has(row.kind);
  const grouped = row.kind === "located" || row.kind === "entry";
  return {
    display: "grid",
    gridTemplateColumns:
      row.kind === "source"
        ? `${numberWidth} minmax(0, 1fr)`
        : "minmax(0, 1fr)",
    columnGap: token.layout.contentGap,
    rowGap: token.layout.labelGap,
    paddingBlockStart:
      first || !grouped
        ? undefined
        : row.body === undefined
          ? token.layout.labelGap
          : `calc(${token.layout.rowPadding} * 2)`,
    minWidth: 0,
    fontFamily: mono ? token.font.mono : token.font.sans,
    fontSize: mono ? token.fontSize.code : token.fontSize.uiMd,
    lineHeight: token.leading.relaxed,
  };
}

// The leading cell: a source line number, a wrapped location, or an entry summary.
function RowLead({ row, t }: { row: Row; t: Translate }) {
  if (row.kind === "source") {
    return (
      <span
        style={{
          color: token.color.foregroundFaint,
          textAlign: "end",
          userSelect: "none",
          fontVariantNumeric: "tabular-nums",
        }}
      >
        <span className="sr-only">
          {t("result.line", { line: String(row.number) })}
        </span>
        <span aria-hidden="true">{row.number}</span>
      </span>
    );
  }
  if (row.kind === "located" && row.location !== undefined) {
    return (
      <Metadata style={{ whiteSpace: "pre-wrap" }}>
        {row.location.split("/").map((part, index) => (
          <Fragment key={index}>
            {index > 0 && "/"}
            {index > 0 && <wbr />}
            {part}
          </Fragment>
        ))}
      </Metadata>
    );
  }
  if (row.kind === "entry") {
    return (
      <RecordSummary
        title={<span style={{ whiteSpace: "pre-wrap" }}>{row.title}</span>}
        description={
          row.context === undefined ? undefined : (
            <span style={{ whiteSpace: "pre-wrap" }}>{row.context}</span>
          )
        }
      />
    );
  }
  return null;
}

// Compiler-style diagnostics keep their severity colour in recorded output.
function diagnosticInk(body: string): string | undefined {
  if (/^error\b/.test(body)) return token.color.dangerSoftForeground;
  if (/^warning\b/.test(body)) return token.color.warningSoftForeground;
  return undefined;
}

function RowBody({ row }: { row: Row }) {
  if (row.kind === "notice") return <Metadata>{row.body}</Metadata>;
  if (row.body === undefined) return null;
  if (row.kind === "entry" || row.kind === "prose") {
    return <RecordBody>{row.body || " "}</RecordBody>;
  }
  return (
    <pre
      style={{
        whiteSpace: "pre-wrap",
        overflowWrap: "anywhere",
        margin: 0,
        color: diagnosticInk(row.body),
      }}
    >
      {terminalLines(row.body || " ").map((line, index) => (
        <Fragment key={index}>
          {index > 0 && "\n"}
          {renderLine(line)}
        </Fragment>
      ))}
    </pre>
  );
}

function RecordedRow({
  ref,
  row,
  first,
  numberWidth,
  t,
}: {
  ref?: Ref<HTMLDivElement>;
  row: Row;
  first: boolean;
  numberWidth: string;
  t: Translate;
}) {
  return (
    <div ref={ref} style={rowStyle(row, first, numberWidth)}>
      <RowLead row={row} t={t} />
      <RowBody row={row} />
    </div>
  );
}
