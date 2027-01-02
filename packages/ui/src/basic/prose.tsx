import * as stylex from "@stylexjs/stylex";
import { clsx } from "clsx";
import type { ComponentPropsWithRef } from "react";
import { useHeadingLevel } from "../heading-level";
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

/** Whether an element stands in a text. */
export function isInProse(element: Element): boolean {
  return element.closest("[data-prose]") !== null;
}

/**
 * Whether an element is a title of a text, and not of a list or a quotation in
 * it.
 */
export function isProseTitle(element: Element): boolean {
  return element.matches("[data-prose] > [data-prose-level]");
}

/** Code within a line of a text. */
export function InlineCode(props: ComponentPropsWithRef<"code">) {
  return <code dir="ltr" {...props} data-slot="inline-code" />;
}
