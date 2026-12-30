import * as stylex from "@stylexjs/stylex";
import { clsx } from "clsx";
import type { ComponentPropsWithRef } from "react";
import { useHeadingLevel } from "../heading-level";
import { visibleText } from "../markdown-syntax";
import { room, type } from "../tokens.stylex";

const styles = stylex.create({
  // A line of a text that is read on its own stays short enough to come back from.
  column: { minWidth: 0, width: "100%", maxWidth: "45em" },
  roomy: { [room.source]: "min(30rem, 60dvh)" },
});

export interface ProseProps extends ComponentPropsWithRef<"div"> {
  /**
   * `page` is a text to read on its own, `message` one turn of a conversation, `record` a
   * text within a record.
   */
  scale: "page" | "message" | "record";
  /** Set for a text that is mostly Han. */
  han?: boolean;
}

/** Holds paragraphs, headings, lists and quotations, and sets their type and rhythm. */
export function Prose({ scale, han, className, ...props }: ProseProps) {
  const Tag = scale === "page" ? "article" : "div";
  return (
    <Tag
      {...props}
      data-prose={scale}
      data-han={han ? "" : undefined}
      className={clsx(
        stylex.props(
          type.prose,
          scale !== "message" && styles.column,
          scale !== "record" && styles.roomy,
        ).className,
        className,
      )}
    />
  );
}

export type ProseLevel = 1 | 2 | 3 | 4 | 5 | 6;

/**
 * A title within a text. It looks as high as its author placed it, and stands in the outline
 * below the title of the place that shows the text.
 */
export function ProseHeading({
  level,
  rank = level,
  ...props
}: ComponentPropsWithRef<"h2"> & {
  level: ProseLevel;
  /** Its place in the outline of the text, where that differs from its look. */
  rank?: number;
}) {
  const Tag = `h${Math.min(useHeadingLevel() + rank - 1, 6)}` as "h2";
  return <Tag dir="auto" {...props} data-prose-level={level} />;
}

/** Code within a line of a text. */
export function InlineCode(props: ComponentPropsWithRef<"code">) {
  return <code dir="ltr" {...props} data-slot="inline-code" />;
}

/** A table that belongs to a text. Its rows are told apart by their fill. */
export function ProseTable(props: ComponentPropsWithRef<"table">) {
  return <table dir="auto" {...props} data-slot="prose-table" />;
}

const VALUE =
  /^[-+−±~≈<>≤≥]?\s*[$¥€£]?\d[\d,\u202f\u00a0]*(?:\.\d+)?\s*(?:[%×]|[a-zA-Z]{1,3}|\p{Script=Han}{1,3})?$/u;
const TIME = /^\d{1,2}:\d{2}(?::\d{2})?$/;
const WORDLESS = /^[^\p{L}\p{N}]*$/u;

type ProseCellProps<Tag extends "td" | "th"> = ComponentPropsWithRef<Tag> & {
  /** Whether it holds a value, which stays on one line. Its text decides when this is unset. */
  numeric?: boolean;
};

const mark = (isSet: boolean) => (isSet ? "" : undefined);

/** A cell of a `ProseTable`. */
export function ProseCell({ numeric, ...props }: ProseCellProps<"td">) {
  const text = visibleText(props.children).trim();
  // A dash or a sign in a column of values stands for one.
  const isMissing =
    (props.style?.textAlign ?? props.align) === "right" && WORDLESS.test(text);
  return (
    <td
      dir="auto"
      {...props}
      data-numeric={mark(numeric ?? (isMissing || VALUE.test(text)))}
      data-words={mark(/\s/.test(text))}
    />
  );
}

/** Names a column of a `ProseTable`, or a row with `scope="row"`. */
export function ProseHeaderCell({ numeric, ...props }: ProseCellProps<"th">) {
  const text = visibleText(props.children).trim();
  return (
    <th
      {...props}
      data-numeric={mark(numeric ?? (VALUE.test(text) || TIME.test(text)))}
      data-align={props.style?.textAlign ?? props.align}
    />
  );
}
