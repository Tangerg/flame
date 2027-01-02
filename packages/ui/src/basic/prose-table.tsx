import * as stylex from "@stylexjs/stylex";
import { clsx } from "clsx";
import type { ComponentPropsWithRef } from "react";
import { visibleText } from "../markdown-syntax";
import { room } from "../tokens.stylex";

const styles = stylex.create({
  ground: { "--table-ground": room.ground },
});

const mark = (isSet?: boolean) => (isSet ? "" : undefined);

/** A table that belongs to a text. Its rows are told apart by their fill. */
export function ProseTable({
  pinnedHeader,
  pinnedColumn,
  className,
  ...props
}: ComponentPropsWithRef<"table"> & {
  /** Keeps the headings, or the first column, in view while the rest of it scrolls. */
  pinnedHeader?: boolean;
  pinnedColumn?: boolean;
}) {
  return (
    <table
      dir="auto"
      {...props}
      data-slot="prose-table"
      data-pinned-header={mark(pinnedHeader)}
      data-pinned-column={mark(pinnedColumn)}
      className={
        clsx(
          (pinnedHeader || pinnedColumn) &&
            stylex.props(styles.ground).className,
          className,
        ) || undefined
      }
    />
  );
}

const VALUE =
  /^[-+−±~≈<>≤≥]?\s*[$¥€£]?\d[\d,\u202f\u00a0]*(?:\.\d+)?\s*(?:[%×]|[a-zA-Z]{1,3}|\p{Script=Han}{1,3})?$/u;
const TIME = /^\d{1,2}:\d{2}(?::\d{2})?$/;
const WORDLESS = /^[^\p{L}\p{N}]*$/u;
const HAN = /\p{Script=Han}/gu;
/** A few lines of a narrow column. A Han letter takes the room of two others. */
const PHRASE = 64;

type ProseCellProps<Tag extends "td" | "th"> = ComponentPropsWithRef<Tag> & {
  /** Whether it holds a value, which stays on one line. Its text decides when this is unset. */
  numeric?: boolean;
};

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
      data-phrase={mark(text.length + (text.match(HAN)?.length ?? 0) <= PHRASE)}
    />
  );
}

/** Whether a cell holds a value. */
export function isNumericCell(cell: Element): boolean {
  return cell.hasAttribute("data-numeric");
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
