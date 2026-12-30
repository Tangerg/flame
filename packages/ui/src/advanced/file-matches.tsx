import * as stylex from "@stylexjs/stylex";
import { useMemo, useState, type KeyboardEvent } from "react";
import { ButtonPrimitive } from "../basic/button-primitive";
import { CodeFrame } from "./code-block";
import { FileRow, fileRow } from "./file-row";
import { isImeKey } from "../keyboard";
import { ScrollFrame } from "../basic/scroll-frame";
import {
  color,
  face,
  leading,
  radius,
  space,
  surface,
  type,
  weight,
} from "../tokens.stylex";
import { Tooltip } from "../basic/tooltip";
import { vocab } from "../vocabulary";

const styles = stylex.create({
  list: { padding: space.s1_5 },
  line: {
    gap: space.s3,
    minHeight: "max(var(--control-height-xs), var(--control-target-min))",
    paddingInlineStart: `calc(${space.s2_5} + var(--icon-md) + ${space.s2})`,
    lineHeight: leading.snug,
    color: color.muted,
  },
  number: {
    flexShrink: 0,
    textAlign: "end",
    userSelect: "none",
    color: color.foregroundFaint,
  },
  code: { display: "flex", minWidth: 0, whiteSpace: "pre" },
  fragment: { overflow: "hidden", textOverflow: "ellipsis" },
  preserveTrailingSpace: {
    "::after": { content: '""', display: "inline-block" },
  },
  first: { flexShrink: 0, maxWidth: "100%" },
  found: {
    color: color.foreground,
    fontWeight: weight.medium,
    backgroundColor: surface.match,
    borderRadius: radius.mark,
  },
  more: {
    margin: 0,
    paddingInline: space.s2_5,
    paddingBlock: space.s1,
    color: color.muted,
  },
});

export interface FileMatch {
  path: string;
  line?: number;
  text?: string;
}

export interface FileMatchesProps {
  label: string;
  hits: readonly FileMatch[];
  highlight?: { words: readonly string[]; ignoreCase?: boolean };
  more?: string;
  onOpen(
    path: string,
    line: number | undefined,
    origin: HTMLButtonElement,
  ): void;
}

interface MatchGroup {
  path: string;
  line?: number;
  lines: { line?: number; text: string }[];
}

function groupedHits(hits: readonly FileMatch[]) {
  const files = new Map<string, MatchGroup>();
  for (const { path, line, text } of hits) {
    const file: MatchGroup = files.get(path) ?? { path, line, lines: [] };
    files.set(path, file);
    if (text !== undefined) file.lines.push({ line, text: text.trim() });
  }
  return [...files.values()];
}

const rowsOf = (group: Element) => [
  ...group.querySelectorAll<HTMLElement>("button"),
];

function move(event: KeyboardEvent<HTMLDivElement>) {
  if (
    event.defaultPrevented ||
    isImeKey(event.nativeEvent) ||
    event.metaKey ||
    event.ctrlKey ||
    event.altKey
  ) {
    return;
  }
  if (!["ArrowDown", "ArrowUp", "Home", "End"].includes(event.key)) return;
  const rows = rowsOf(event.currentTarget);
  const index = rows.findIndex((row) => row === event.target);
  if (index < 0) return;
  const next = {
    ArrowDown: rows[index + 1],
    ArrowUp: rows[index - 1],
    Home: rows[0],
    End: rows.at(-1),
  }[event.key];
  event.preventDefault();
  event.stopPropagation();
  next?.focus();
}

function clipped(row: Element) {
  return [...row.querySelectorAll("[data-match-text]")].some(
    (part) => part.scrollWidth > part.clientWidth,
  );
}

function matchWords(highlight: FileMatchesProps["highlight"]) {
  const words = highlight?.words
    .filter(Boolean)
    .map((word) => word.replace(/[\\^$.*+?()[\]{}|]/g, "\\$&"));
  if (words?.length) {
    return new RegExp(
      `(${words.join("|")})`,
      highlight?.ignoreCase ? "iu" : "u",
    );
  }
}

function MatchedText({ text, words }: { text: string; words?: RegExp }) {
  const [lead, first, ...rest] = words ? text.split(words) : [text];
  return (
    <span dir="ltr" {...stylex.props(styles.code)}>
      {first && lead && (
        <span dir="rtl" data-match-text="" {...stylex.props(styles.fragment)}>
          <bdi dir="ltr" {...stylex.props(styles.preserveTrailingSpace)}>
            {lead}
          </bdi>
        </span>
      )}
      {first && (
        <mark
          data-match-text=""
          {...stylex.props(styles.found, styles.fragment, styles.first)}
        >
          {first}
        </mark>
      )}
      <span data-match-text="" {...stylex.props(styles.fragment)}>
        {first
          ? rest.map((part, index) =>
              index % 2 ? (
                <mark key={index} {...stylex.props(styles.found)}>
                  {part}
                </mark>
              ) : (
                part
              ),
            )
          : text}
      </span>
    </span>
  );
}

export function FileMatches({
  label,
  hits,
  highlight,
  more,
  onOpen,
}: FileMatchesProps) {
  const files = useMemo(() => groupedHits(hits), [hits]);
  const words = useMemo(() => matchWords(highlight), [highlight]);
  const [position, setPosition] = useState(0);
  const count = files.reduce((total, file) => total + 1 + file.lines.length, 0);
  const active = Math.min(position, count - 1);
  let row = 0;
  if (!count && !more) return null;
  return (
    <CodeFrame styles={vocab.previewHeight}>
      <ScrollFrame
        role="group"
        aria-label={label}
        tabIndex={-1}
        onKeyDown={move}
        onFocus={({ currentTarget, target }) => {
          const at = rowsOf(currentTarget).findIndex(
            (candidate) => candidate === target,
          );
          if (at >= 0) setPosition(at);
        }}
        contentElement={<div role="presentation" style={{ minWidth: 0 }} />}
        {...stylex.props(styles.list, type.uiMd)}
      >
        {files.map(({ path, line, lines }) => {
          const width = `${Math.max(...lines.map(({ line }) => String(line ?? "").length), 1)}ch`;
          return (
            <div key={path} role="group" aria-label={path}>
              <FileRow
                file={{ path }}
                tabIndex={row++ === active ? 0 : -1}
                onOpen={(origin) => onOpen(path, line, origin)}
              />
              {lines.map(({ line, text }, index) => (
                <Tooltip key={index} canOpen={clipped}>
                  <ButtonPrimitive
                    tabIndex={row++ === active ? 0 : -1}
                    aria-label={line === undefined ? text : `${line} ${text}`}
                    onClick={({ currentTarget }) =>
                      onOpen(path, line, currentTarget)
                    }
                    {...stylex.props(
                      fileRow.row,
                      fileRow.action,
                      styles.line,
                      face.mono,
                      type.code,
                    )}
                  >
                    {line !== undefined && (
                      <span
                        style={{ minWidth: width }}
                        {...stylex.props(styles.number)}
                      >
                        {line}
                      </span>
                    )}
                    <MatchedText text={text} words={words} />
                  </ButtonPrimitive>
                  <Tooltip.Content placement="top start">
                    <bdi dir="ltr" {...stylex.props(face.mono, type.code)}>
                      {text}
                    </bdi>
                  </Tooltip.Content>
                </Tooltip>
              ))}
            </div>
          );
        })}
        {more && <p {...stylex.props(styles.more, type.uiSm)}>{more}</p>}
      </ScrollFrame>
    </CodeFrame>
  );
}
