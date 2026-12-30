import * as stylex from "@stylexjs/stylex";
import { Fragment, use, useRef, type ComponentProps } from "react";
import { WholeCodeContext } from "../code-actions";
import { CopyButton } from "./copy-button";
import { ReadingBlock } from "./reading-block";
import { color, face, leading, space, surface, type } from "../tokens.stylex";
import { WELL_SURFACE } from "./well-surface";

const IN_DESCRIPTION =
  ":is([data-slot='alert-description'] > [data-slot='literal-block'] *)";

const styles = stylex.create({
  inline: {
    minWidth: 0,
    overflowWrap: "anywhere",
    whiteSpace: "pre-wrap",
    fontSize: "inherit",
  },
  pair: {
    display: "inline-flex",
    alignItems: "flex-start",
    minWidth: 0,
    maxWidth: "100%",
    gap: space.s2,
  },
  whole: {
    userSelect: "all",
    paddingBlock:
      "max(0px, (max(var(--control-height-sm), var(--control-target-min)) - 1lh) / 2)",
  },
  block: {
    "--literal-inset": {
      default: space.s2_5,
      ":is([data-slot='alert-description'] > *)": space.s1,
    },
    display: "flex",
    alignItems: "flex-start",
    minWidth: 0,
    paddingInline: 0,
    paddingBlock: 0,
    backgroundColor: {
      default: surface.surfaceTertiary,
      ":is([data-slot='alert-description'] > *)": "transparent",
    },
    color: color.foreground,
  },
  // Centered on the first line.
  copy: {
    flexShrink: 0,
    marginBlockStart:
      "calc(var(--literal-inset) + (1lh - var(--control-height-sm)) / 2)",
    paddingInlineEnd: space.s1,
  },
  content: {
    display: "block",
    minWidth: 0,
    margin: 0,
    paddingInline: { default: space.s3, [IN_DESCRIPTION]: 0 },
    paddingBlock: `var(--literal-inset, ${space.s2_5})`,
    whiteSpace: "pre-wrap",
    overflowWrap: "anywhere",
    userSelect: "text",
  },
  raw: { whiteSpace: "pre", overflowWrap: "normal" },
  patch: { "--literal-inset": space.s2 },
  source: {
    paddingInline: 0,
    minWidth: "100%",
    width: "100%",
    lineHeight: leading.body,
    fontFamily: "inherit",
    letterSpacing: 0,
  },
  unwrapped: { width: "max-content" },
  lines: {
    display: "inline-block",
    width: "100%",
    verticalAlign: "top",
    paddingInline: space.s3,
  },
  header: { color: color.muted },
  insertions: { backgroundColor: surface.successSoft },
  deletions: { backgroundColor: surface.dangerSoft },
  bare: {
    "--literal-inset": "0px",
    borderRadius: 0,
    backgroundColor: "transparent",
  },
  flush: { paddingInline: 0 },
  viewport: {
    maxHeight: "min(15rem, var(--literal-max-height, 50dvh))",
  },
  unbounded: { maxHeight: "none" },
  changes: {
    // Share a bounded review without forcing a short value to scroll or
    // reserving space when both sides fit.
    display: "grid",
    gridTemplateColumns: "minmax(0, 1fr)",
    gridAutoRows: "minmax(0, auto)",
    alignContent: "start",
    lineHeight: leading.body,
    height: "var(--literal-max-height, auto)",
    maxHeight: "fit-content",
    minWidth: 0,
    paddingInline: 0,
    paddingBlock: 0,
    margin: 0,
    overflow: "clip",
    color: color.foreground,
  },
  extended: { height: "auto", maxHeight: "none" },
  change: {
    display: "flex",
    minWidth: 0,
    minHeight: 0,
  },
  sign: {
    flexShrink: 0,
    width: "2.25em",
    textAlign: "center",
    paddingBlockStart: space.s1_5,
    userSelect: "none",
  },
  removed: {
    backgroundColor: surface.dangerSoft,
    color: color.dangerSoftForeground,
  },
  added: {
    backgroundColor: surface.successSoft,
    color: color.successSoftForeground,
  },
  pane: { display: "flex", flex: 1, minWidth: 0, margin: 0 },
  half: {
    maxHeight: `min(calc(8lh + 2 * ${space.s1_5}), 32dvh)`,
  },
  compact: { paddingBlock: space.s1_5 },
  empty: { color: color.muted },
});

function lineTone(line: string, inHunk: boolean) {
  if (line.startsWith("@@") || line.startsWith("diff --git ")) return "header";
  if (inHunk && line.startsWith("+")) return "added";
  if (inHunk && line.startsWith("-")) return "removed";
  return "plain";
}

// Keep the exact source, including metadata and malformed hunks. Group
// adjacent lines so long patches don't need a DOM node for every line.
function DiffText({ text: patch }: { text: string }) {
  const runs: { tone: ReturnType<typeof lineTone>; text: string }[] = [];
  // A literal change can itself start with --- or +++. Context counts on both sides.
  let remaining = 0;
  for (const line of patch.split(/(?<=\n)/)) {
    const header = /^@@ -\d+(?:,(\d+))? \+\d+(?:,(\d+))? @@/.exec(line);
    const kind = lineTone(line, remaining > 0);
    if (header) remaining = Number(header[1] ?? 1) + Number(header[2] ?? 1);
    else if (remaining > 0) {
      if (kind === "added" || kind === "removed") remaining--;
      else if (line.startsWith(" ")) remaining -= 2;
      else if (!line.startsWith("\\")) remaining = 0;
    }
    const last = runs.at(-1);
    if (last?.tone === kind) last.text += line;
    else runs.push({ tone: kind, text: line });
  }
  return runs.map(({ tone, text }, index) => {
    const newline = text.endsWith("\n");
    return (
      <Fragment key={index}>
        <span
          {...stylex.props(
            styles.lines,
            tone === "header" && styles.header,
            tone === "added" && styles.insertions,
            tone === "removed" && styles.deletions,
          )}
        >
          {newline ? text.slice(0, -1) : text}
        </span>
        {newline && "\n"}
      </Fragment>
    );
  });
}

function LiteralPane({
  label,
  text,
  diff,
  wrap = !diff,
  empty,
}: {
  label: string;
  text: string;
  wrap?: boolean;
  diff?: boolean;
  empty?: string;
}) {
  const content = useRef<HTMLElement>(null);
  const isWhole = use(WholeCodeContext);
  const wrapped = wrap || isWhole;
  const change = empty !== undefined;
  return (
    <ReadingBlock
      label={label}
      source={text ? { content, text } : undefined}
      styles={[
        styles.viewport,
        change && styles.half,
        isWhole && styles.unbounded,
      ]}
    >
      <code
        ref={content}
        dir="ltr"
        data-copyable=""
        {...stylex.props(
          styles.content,
          isWhole && !change && !diff && styles.flush,
          !wrapped && styles.raw,
          diff && styles.source,
          diff && !wrapped && styles.unwrapped,
          change && styles.compact,
        )}
      >
        {diff ? (
          <DiffText text={text} />
        ) : (
          text ||
          (empty && (
            <span {...stylex.props(styles.empty, face.text, type.uiSm)}>
              {empty}
            </span>
          ))
        )}
      </code>
    </ReadingBlock>
  );
}

type LiteralCopy = Pick<
  ComponentProps<typeof CopyButton>,
  "label" | "copiedLabel"
>;

export interface InlineLiteralProps {
  children: string;
  copy?: LiteralCopy;
}

export function InlineLiteral({ children, copy }: InlineLiteralProps) {
  const text = (
    <code
      dir="ltr"
      {...stylex.props(face.mono, styles.inline, copy && styles.whole)}
    >
      {children}
    </code>
  );
  if (!copy) return text;
  return (
    <span {...stylex.props(styles.pair)}>
      {text}
      <CopyButton {...copy} material={children} />
    </span>
  );
}

export interface LiteralBlockProps {
  label: string;
  text: string;
  wrap?: boolean;
  /** Color unified diff hunks in place, retaining headers, context and invalid lines. */
  diff?: boolean;
  copy?: LiteralCopy;
}

export function LiteralBlock({ copy, ...props }: LiteralBlockProps) {
  // The surface that holds the whole text also scrolls it.
  const isWhole = use(WholeCodeContext) && !props.diff;
  return (
    <div
      data-slot="literal-block"
      {...stylex.props(
        WELL_SURFACE.face,
        type.code,
        styles.block,
        props.diff && styles.patch,
        isWhole && styles.bare,
      )}
    >
      <LiteralPane {...props} />
      {copy && (
        <div {...stylex.props(styles.copy)}>
          <CopyButton {...copy} material={props.text} />
        </div>
      )}
    </div>
  );
}

export interface LiteralChangeProps {
  original: string;
  revised: string;
  labels: { original: string; revised: string; empty: string };
}

export function LiteralChange({
  original,
  revised,
  labels,
}: LiteralChangeProps) {
  function line(text: string, added: boolean) {
    const label = added ? labels.revised : labels.original;
    return (
      <div {...stylex.props(styles.change)}>
        <dt
          {...stylex.props(styles.sign, added ? styles.added : styles.removed)}
        >
          <span className="sr-only">{label}</span>
          <span aria-hidden="true">{added ? "+" : "−"}</span>
        </dt>
        <dd {...stylex.props(styles.pane)}>
          <LiteralPane text={text} label={label} empty={labels.empty} />
        </dd>
      </div>
    );
  }
  return (
    <dl
      data-slot="literal-change"
      dir="ltr"
      {...stylex.props(
        WELL_SURFACE.face,
        type.code,
        styles.changes,
        use(WholeCodeContext) && styles.extended,
      )}
    >
      {line(original, false)}
      {line(revised, true)}
    </dl>
  );
}
