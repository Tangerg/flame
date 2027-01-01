import * as token from "@flame/ui/tokens.stylex";
import { ChevronDown, ChevronUp } from "@flame/icons/react";
import { useLayoutEffect, useRef, useState, type CSSProperties } from "react";
import {
  Button,
  CodeFrame,
  copyReaderSelection,
  Icon,
  readerSourceProps,
  readingViewport,
  type ReadingListHandle,
  ScrollFrame,
  selectAllInReader,
  trackHorizontalScroll,
  useCodeWrap,
} from "@flame/ui";
import type { Translate } from "@flame/component-sdk";
import type { CommandOutputPage } from "@flame/runtime-client/wire";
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
import { plainText, type TerminalLine } from "./terminal-text";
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

const NOTHING: readonly TerminalLine[] = [];

function pageNotices(page: CommandOutputPage, t: Translate): string[] {
  const notices = [];
  if (page.offset > 0) {
    notices.push(t("output.laterPart"));
  } else if (page.hasMore) {
    notices.push(t("output.firstPart"));
  }
  if (page.dropped) notices.push(t("output.incomplete"));
  if (page.status === "still running") notices.push(t("output.running"));
  if (page.problem) notices.push(page.problem);
  return notices;
}

/** A command as it was typed, then what it wrote. More lines can come in while it runs. */
export function CommandOutput({
  command,
  prompt,
  written,
  page,
  locale,
}: {
  command?: string;
  /** Stands before the command. Without one it is a shell that took it. */
  prompt?: string;
  /** Undefined until there is something to show, empty for a command that ended without a word. */
  written: readonly TerminalLine[] | undefined;
  /** Which part of the output this is. */
  page?: CommandOutputPage;
  locale: string;
}) {
  const t = useReaderTranslator(locale);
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
  const lines = written ?? NOTHING;
  const hidden = Math.max(0, lines.length - PREVIEW_LINES);
  const isEmpty = lines.length === 0;
  const notice = [
    ...(written && isEmpty ? [t("output.empty")] : []),
    ...(page ? pageNotices(page, t) : []),
  ].join(" · ");
  const caption = isEmpty && notice ? notice : t("output.caption");
  return (
    <CodeFrame>
      <div style={head}>
        {command ? (
          <OutputCommand text={command} prompt={prompt} t={t} />
        ) : (
          <span style={{ ...quiet, ...outputHead }}>{caption}</span>
        )}
        {/* It holds its place, so that the first line does not wrap the command anew. */}
        <span
          style={{ flexShrink: 0, visibility: isEmpty ? "hidden" : undefined }}
        >
          <OutputActions lines={lines} quiet t={t}>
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
              : `calc(${lines.length}lh + ${frameInset})`,
            maxHeight: READER_HEIGHT_LIMIT,
          }}
        >
          <OutputLines
            reader={reader}
            lines={lines}
            inset={frameInset}
            endRoom={frameInset}
            search={search}
            onSearch={setSearch}
            t={t}
          />
        </div>
      ) : (
        !isEmpty && (
          <LastLines lines={lines.slice(hidden)} wrapped={wrapped} t={t} />
        )
      )}
      {notice && (command || !isEmpty) && (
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
      return trackHorizontalScroll(viewport.current);
    }
  }, [text]);
  useLayoutEffect(() => {
    const node = viewport.current;
    // Wrapped lines can be taller than the preview. Start with the latest one.
    if (wrapped && node) node.scrollTop = node.scrollHeight;
  }, [wrapped, text]);
  return (
    <ScrollFrame
      ref={viewport}
      label={t("output.preview")}
      focusMode="always"
      {...readerSourceProps}
      {...outputSource}
      onKeyDown={(event) => selectAllInReader(event)}
      onCopy={(event) => copyReaderSelection(event, text)}
      style={{
        ...outputText,
        maxHeight: wrapped ? READER_HEIGHT_LIMIT : undefined,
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
    </ScrollFrame>
  );
}
