import * as stylex from "@stylexjs/stylex";
import {
  Fragment,
  memo,
  useEffect,
  useMemo,
  useSyncExternalStore,
  type CSSProperties,
  type ReactNode,
  type Ref,
} from "react";
import { codeInk } from "../code-syntax.stylex";
import { readerLineProps, readerSourceProps } from "../reader-selection";
import { color, room } from "../tokens.stylex";
import { useOpenSyntax, type SyntaxPart } from "./source-renderers";

// Every number has room for the digits of the last one.
const DIGITS = "--code-digits";
const GUTTER = `calc((var(${DIGITS}) + 4) * 1ch)`;

const GROUP_LINES = 32;
// Each line holds its break, so the text of the lines is the source.
const linesOf = (text: string) => text.match(/(?!$)[^\n]*\n?/g) ?? [text];

const styles = stylex.create({
  source: { display: "block" },
  // The body scrolls over the whole width of lines that do not wrap.
  unwrapped: { width: "max-content", minWidth: "100%" },
  group: { display: "block" },
  line: { display: "block", minHeight: "1lh" },
  numbered: {
    paddingInlineStart: GUTTER,
    "::before": {
      content: 'attr(data-number) / ""',
      position: "sticky",
      insetInlineStart: 0,
      boxSizing: "border-box",
      display: "inline-block",
      width: GUTTER,
      marginInlineStart: `calc(-1 * ${GUTTER})`,
      paddingInlineEnd: "2ch",
      // Long lines pass beneath it.
      backgroundColor: room.ground,
      color: color.muted,
      fontVariantNumeric: "tabular-nums",
      textAlign: "end",
    },
  },
});

const inks = stylex.create({
  comment: { color: codeInk.comment },
  keyword: { color: codeInk.keyword },
  string: { color: codeInk.string },
  parameter: { color: codeInk.parameter },
  function: { color: codeInk.function },
  link: { color: codeInk.link },
  inserted: { color: codeInk.inserted },
  deleted: { color: codeInk.deleted },
});

/** Draws a piece of the source, which begins at `offset`. */
type DrawPiece = (text: string, offset: number) => ReactNode;

/** The end of a source that is still being written. */
export interface ArrivingCode {
  /** Where the part begins that has just come. */
  from: number;
  draw: DrawPiece;
}

type Syntax = readonly (readonly SyntaxPart[])[];

const nothing: Syntax = [];

/** The parts of each line that are known by now. They follow a source that grows. */
function useSyntax(source: string, language: string) {
  const openSyntax = useOpenSyntax();
  const reading = useMemo(() => openSyntax?.(language), [openSyntax, language]);
  useEffect(() => reading?.read(source), [reading, source]);
  useEffect(() => () => reading?.close(), [reading]);
  return useSyncExternalStore(
    (changed) => reading?.subscribe(changed) ?? (() => {}),
    () => reading?.linesOf(source) ?? nothing,
  );
}

function CodeLine({
  index,
  text,
  parts = [],
  number,
  arriving,
}: {
  index: number;
  text: string;
  parts?: readonly SyntaxPart[];
  number?: number;
  arriving?: { offset: number; draw: DrawPiece };
}) {
  const draw = (from: number, to?: number) => {
    const piece = text.slice(from, to);
    return arriving ? arriving.draw(piece, arriving.offset + from) : piece;
  };
  const pieces: ReactNode[] = [];
  let at = 0;
  for (const { start, end, kind } of parts) {
    if (start > at) {
      pieces.push(<Fragment key={at}>{draw(at, start)}</Fragment>);
    }
    pieces.push(
      <span key={start} {...stylex.props(inks[kind])}>
        {draw(start, end)}
      </span>,
    );
    at = end;
  }
  if (at < text.length) {
    pieces.push(<Fragment key={at}>{draw(at)}</Fragment>);
  }
  return (
    <span
      {...readerLineProps(index)}
      data-number={number}
      {...stylex.props(styles.line, number !== undefined && styles.numbered)}
    >
      {pieces}
    </span>
  );
}

interface LineGroupProps {
  text: string;
  /** Where its first line stands in the source, and the number it shows. */
  first: number;
  number?: number;
  /** The parts of all lines of the source. */
  syntax: Syntax;
  arriving?: { offset: number; code: ArrivingCode };
}

function isSameGroup(before: LineGroupProps, now: LineGroupProps): boolean {
  if (
    before.arriving ||
    now.arriving ||
    before.text !== now.text ||
    before.number !== now.number
  ) {
    return false;
  }
  for (let line = now.first; line < now.first + GROUP_LINES; line++) {
    if (before.syntax[line] !== now.syntax[line]) return false;
  }
  return true;
}

/**
 * Lines that React, the styles and the layout pass over as one. In a long file they would
 * otherwise visit every line for each word that comes in at its end.
 */
const LineGroup = memo(function LineGroup({
  text,
  first,
  number,
  syntax,
  arriving,
}: LineGroupProps) {
  const lines: ReactNode[] = [];
  let offset = arriving?.offset ?? 0;
  for (const [index, line] of linesOf(text).entries()) {
    const end = offset + line.length;
    lines.push(
      <CodeLine
        key={index}
        index={first + index}
        text={line}
        parts={syntax[first + index]}
        number={number && number + index}
        arriving={
          arriving && end > arriving.code.from
            ? { offset, draw: arriving.code.draw }
            : undefined
        }
      />,
    );
    offset = end;
  }
  return <span {...stylex.props(styles.group)}>{lines}</span>;
}, isSameGroup);

/**
 * Source as lines, coloured by the syntax that the host reads. The same lines stay from the first
 * character that is written until long after the last.
 */
export function CodeLines({
  source,
  language,
  firstLine,
  wrapped,
  arriving,
  ref,
}: {
  source: string;
  language: string;
  firstLine?: number;
  wrapped: boolean;
  arriving?: ArrivingCode;
  ref: Ref<HTMLElement>;
}) {
  const syntax = useSyntax(source, language);
  const lines = linesOf(source);
  const groups: ReactNode[] = [];
  let offset = 0;
  for (let first = 0; first < lines.length; first += GROUP_LINES) {
    // A slice would hold on to the whole source, and each line at rest to another state of it.
    const text = lines.slice(first, first + GROUP_LINES).join("");
    const end = offset + text.length;
    groups.push(
      <LineGroup
        key={first}
        text={text}
        first={first}
        number={firstLine && firstLine + first}
        syntax={syntax}
        arriving={
          arriving && end > arriving.from
            ? { offset, code: arriving }
            : undefined
        }
      />,
    );
    offset = end;
  }
  const digits = firstLine && String(firstLine + lines.length - 1).length;
  return (
    <code
      ref={ref}
      {...readerSourceProps}
      {...stylex.props(styles.source, !wrapped && styles.unwrapped)}
      style={digits ? ({ [DIGITS]: digits } as CSSProperties) : undefined}
    >
      {groups}
    </code>
  );
}
