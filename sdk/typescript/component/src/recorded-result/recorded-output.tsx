import * as token from "@flame/ui/tokens.stylex";
import { ChevronDown, ChevronUp } from "@flame/icons/react";
import {
  useLayoutEffect,
  useMemo,
  useRef,
  useState,
  type CSSProperties,
} from "react";
import {
  Button,
  CodeFrame,
  copyReaderSelection,
  Icon,
  isImeKey,
  readerSourceProps,
  readingViewport,
  type ReadingListHandle,
  scrollReaderWithForeignSelection,
  scrollWithHorizontalArrow,
  selectAllInReader,
  trackHorizontalScroll,
  useCodeWrap,
} from "@flame/ui";
import type { CapturedToolResult, Translate } from "@flame/component-sdk";
import { frameInset } from "./frame";
import {
  OutputActions,
  OutputCommand,
  OutputFind,
  outputHead,
  OutputLine,
  OutputLines,
  type OutputSearch,
  outputSource,
  outputText,
} from "./output-lines";
import { plainText, type TerminalLine, terminalLines } from "./terminal-text";
import { useReaderTranslator } from "./translate";

const PREVIEW_LINES = 9;
const READER_HEIGHT_LIMIT = "min(24rem, 60vh)";

const quiet: CSSProperties = {
  fontFamily: token.font.sans,
  fontSize: token.fontSize.uiSm,
  lineHeight: token.leading.body,
  color: token.color.muted,
};
const head: CSSProperties = {
  display: "flex",
  flexShrink: 0,
  alignItems: "flex-start",
  gap: token.space.s2,
  minWidth: 0,
  paddingBlock: token.space.s1_5,
  paddingInline: `${frameInset} ${token.space.s1_5}`,
};

type OutputPage = NonNullable<CapturedToolResult["outputPage"]>;

function pageNotice(page: OutputPage | undefined, t: Translate) {
  if (!page) return undefined;
  const notices = [];
  if (page.offset > 0) {
    notices.push(t("output.laterPart"));
  } else if (page.hasMore) {
    notices.push(t("output.firstPart"));
  }
  if (page.dropped) notices.push(t("output.incomplete"));
  if (page.status === "still running") notices.push(t("output.running"));
  if (page.problem) notices.push(page.problem);
  return notices.join(" · ") || undefined;
}

/** A command as it was typed, then what it wrote. */
export function RecordedOutput({
  text,
  command,
  page,
  locale,
}: {
  text: string;
  command?: string;
  page?: OutputPage;
  locale: string;
}) {
  const t = useReaderTranslator(locale);
  const notice = pageNotice(page, t);
  const lines = useMemo(() => terminalLines(text), [text]);
  return lines.length === 0 ? (
    <CodeFrame>
      <div style={{ ...head, flexDirection: "column", gap: 0 }}>
        {command && <OutputCommand text={command} />}
        <span style={{ ...quiet, ...outputHead }}>
          {[t("output.empty"), notice].filter(Boolean).join(" · ")}
        </span>
      </div>
    </CodeFrame>
  ) : (
    <RecordedLines lines={lines} command={command} notice={notice} t={t} />
  );
}

function RecordedLines({
  lines,
  command,
  notice,
  t,
}: {
  lines: readonly TerminalLine[];
  command?: string;
  notice?: string;
  t: Translate;
}) {
  const wrapped = useCodeWrap();
  const [expanded, setExpanded] = useState(false);
  // Find exists only inside the expanded reader, and leaves with it.
  const [search, setSearch] = useState<OutputSearch | null>(null);
  const reader = useRef<ReadingListHandle>(null);
  const expansion = useRef<HTMLElement | null>(null);
  useLayoutEffect(() => {
    const origin = expansion.current;
    expansion.current = null;
    if (!expanded || !origin || origin.ownerDocument.activeElement !== origin) {
      return;
    }
    readingViewport(reader.current)?.focus({ preventScroll: true });
  }, [expanded]);
  const hidden = Math.max(0, lines.length - PREVIEW_LINES);
  return (
    <CodeFrame>
      <div style={head}>
        {command ? (
          <OutputCommand text={command} />
        ) : (
          <span style={{ ...quiet, ...outputHead }}>{t("output.caption")}</span>
        )}
        <span
          style={{
            flexShrink: 0,
            opacity: "var(--code-wrap-opacity, 1)",
            transition: `opacity ${token.motion.fast} ${token.motion.easeState}`,
          }}
        >
          <OutputActions lines={lines} t={t}>
            {expanded && (
              <OutputFind search={search} onSearch={setSearch} t={t} />
            )}
          </OutputActions>
        </span>
      </div>
      {hidden > 0 && (
        <Button
          aria-expanded={expanded}
          onClick={(event) => {
            const origin = event.currentTarget;
            if (expanded) {
              origin.focus({ preventScroll: true });
              setSearch(null);
            } else {
              expansion.current = origin;
            }
            setExpanded(!expanded);
          }}
          variant="ghost"
          size="sm"
          style={{
            ...quiet,
            alignSelf: "flex-start",
            flexShrink: 0,
            // The fill bleeds past the text edge it shares with the lines.
            marginInlineStart: `calc(${frameInset} - ${token.space.s2})`,
            marginBlockEnd: token.space.s1,
            paddingInline: token.space.s2,
          }}
        >
          {expanded
            ? t("output.collapse")
            : t("output.earlier", { count: hidden })}
          <Icon glyph={expanded ? ChevronDown : ChevronUp} size="xs" />
        </Button>
      )}
      {expanded ? (
        <div
          style={{
            ...outputText,
            display: "flex",
            minHeight: 0,
            height: wrapped
              ? undefined
              : `calc(${lines.length}lh + ${frameInset} + 2 * ${token.edge.focusInset})`,
            maxHeight: READER_HEIGHT_LIMIT,
          }}
        >
          <OutputLines
            reader={reader}
            lines={lines}
            inset={`calc(${frameInset} - ${token.edge.focusInset})`}
            footer={<div style={{ height: frameInset }} />}
            search={search}
            onSearch={setSearch}
            t={t}
          />
        </div>
      ) : (
        <LastLines lines={lines.slice(hidden)} wrapped={wrapped} t={t} />
      )}
      {notice && (
        <div
          style={{
            ...quiet,
            flexShrink: 0,
            paddingInline: frameInset,
            paddingBlockEnd: token.space.s2,
          }}
        >
          {notice}
        </div>
      )}
    </CodeFrame>
  );
}

function LastLines({
  lines,
  wrapped,
  t,
}: {
  lines: readonly TerminalLine[];
  wrapped: boolean;
  t: Translate;
}) {
  const viewport = useRef<HTMLDivElement>(null);
  const text = plainText(lines);
  useLayoutEffect(() => {
    if (viewport.current) {
      return trackHorizontalScroll(viewport.current).disconnect;
    }
  }, [text]);
  useLayoutEffect(() => {
    const node = viewport.current;
    // Wrapped lines can be taller than the preview. Start with the latest one.
    if (wrapped && node) node.scrollTop = node.scrollHeight;
  }, [wrapped, text]);
  return (
    <div
      ref={viewport}
      role="region"
      aria-label={t("output.preview")}
      tabIndex={0}
      {...readerSourceProps}
      {...outputSource}
      onKeyDown={(event) => {
        selectAllInReader(event);
        if (event.cancelable && !isImeKey(event.nativeEvent)) {
          scrollWithHorizontalArrow(event);
        }
        scrollReaderWithForeignSelection(event, "both", "nearest");
      }}
      onCopy={(event) => copyReaderSelection(event, text)}
      style={{
        ...outputText,
        position: "relative",
        display: "flex",
        flexDirection: "column",
        minHeight: 0,
        maxHeight: wrapped ? READER_HEIGHT_LIMIT : undefined,
        overflowX: "auto",
        overscrollBehaviorX: "contain",
        paddingBlockEnd: frameInset,
      }}
    >
      {lines.map((line, index) => (
        <OutputLine
          key={index}
          line={line}
          index={index}
          inset={frameInset}
          wrapped={wrapped}
        />
      ))}
    </div>
  );
}
