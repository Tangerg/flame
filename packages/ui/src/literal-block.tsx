import * as stylex from "@stylexjs/stylex";
import type { ComponentProps } from "react";
import { CopyButton } from "./copy-button";
import { scrollReaderWithForeignSelection } from "./reader-selection";
import { ScrollFrame } from "./scroll-frame";
import { scrollWithHorizontalArrow } from "./scroll-region";
import { color, face, space, surface, type } from "./tokens.stylex";
import { WELL_SURFACE } from "./well-surface";

const IN_DESCRIPTION =
  ":is([data-slot='alert-description'] > [data-slot='literal-block'] *)";

const styles = stylex.create({
  block: {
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
  copy: { flexShrink: 0, paddingBlock: space.s1, paddingInlineEnd: space.s1 },
  content: {
    display: "block",
    minWidth: 0,
    margin: 0,
    paddingInline: { default: space.s3, [IN_DESCRIPTION]: 0 },
    paddingBlock: { default: space.s2_5, [IN_DESCRIPTION]: space.s1 },
    whiteSpace: "pre-wrap",
    overflowWrap: "anywhere",
    userSelect: "text",
  },
  raw: { whiteSpace: "pre", overflowWrap: "normal" },
  viewport: { maxHeight: "min(15rem, 50dvh)", overscrollBehaviorX: "contain" },
  changes: {
    minWidth: 0,
    paddingInline: 0,
    paddingBlock: 0,
    margin: 0,
    overflow: "clip",
    color: color.foreground,
  },
  change: { display: "flex", minWidth: 0 },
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
  half: { maxHeight: `min(calc(8lh + 2 * ${space.s1_5}), 32dvh)` },
  compact: { paddingBlock: space.s1_5 },
  empty: { color: color.muted },
});

function LiteralPane({
  label,
  text,
  wrap = true,
  empty,
}: {
  label: string;
  text: string;
  wrap?: boolean;
  empty?: string;
}) {
  const change = empty !== undefined;
  return (
    <ScrollFrame
      {...stylex.props(styles.viewport, change && styles.half)}
      render={(props, state) => {
        const scroll = state.hasOverflowX || state.hasOverflowY;
        return (
          <div
            {...props}
            role={scroll ? "region" : undefined}
            aria-label={scroll ? label : undefined}
          />
        );
      }}
      onKeyDown={(event) => {
        scrollWithHorizontalArrow(event);
        scrollReaderWithForeignSelection(event, "both");
      }}
    >
      <code
        dir="ltr"
        data-copyable=""
        {...stylex.props(
          styles.content,
          !wrap && styles.raw,
          change && styles.compact,
        )}
      >
        {text ||
          (empty && (
            <span {...stylex.props(styles.empty, face.text, type.uiSm)}>
              {empty}
            </span>
          ))}
      </code>
    </ScrollFrame>
  );
}

export interface LiteralBlockProps {
  label: string;
  text: string;
  wrap?: boolean;
  copy?: Pick<ComponentProps<typeof CopyButton>, "label" | "copiedLabel">;
}

export function LiteralBlock({ copy, ...props }: LiteralBlockProps) {
  return (
    <div
      data-slot="literal-block"
      {...stylex.props(WELL_SURFACE.face, type.code, styles.block)}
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
  revised?: string;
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
      {...stylex.props(WELL_SURFACE.face, type.code, styles.changes)}
    >
      {line(original, false)}
      {revised !== undefined && line(revised, true)}
    </dl>
  );
}
