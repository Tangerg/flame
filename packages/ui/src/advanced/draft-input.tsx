import * as stylex from "@stylexjs/stylex";
import type { Ref } from "react";
import { isImeKey } from "../keyboard";
import { draftEditor, draftPlace } from "./draft.stylex";
import { color, layout, leading, space, type } from "../tokens.stylex";

// Its first line stands level with the buttons beside it.
const INLINE_BLOCK = `calc((${layout.controlHeight} - 1lh) / 2)`;

const styles = stylex.create({
  field: {
    minWidth: 0,
    boxSizing: "border-box",
    fieldSizing: "content",
    outline: "none",
    resize: "none",
    overflowY: "auto",
    overscrollBehavior: "contain",
    color: color.foreground,
    lineHeight: leading.body,
    "::placeholder": {
      color: "var(--field-placeholder)",
      opacity: draftPlace.placeholder,
    },
  },
  block: { flex: "0 0 auto", minHeight: "1.5lh", maxHeight: "8lh" },
  inline: {
    flex: 1,
    minHeight: `calc(1lh + 2 * ${INLINE_BLOCK})`,
    maxHeight: `calc(8lh + 2 * ${INLINE_BLOCK})`,
    paddingBlock: INLINE_BLOCK,
    paddingInline: `${space.s2_5} ${space.s2}`,
  },
});

export interface DraftInputProps {
  label: string;
  placeholder?: string;
  value: string;
  onValueChange(value: string): void;
  onSend?(): void;
  readOnly?: boolean;
  /** Set where it shares a row with its buttons. */
  inline?: boolean;
  "aria-describedby"?: string;
  ref?: Ref<HTMLTextAreaElement>;
}

/** The field that a draft within an element is written in. */
export function draftInputIn(element: Element): HTMLTextAreaElement | null {
  return element.querySelector<HTMLTextAreaElement>(
    '[data-slot="draft-input"]',
  );
}

export function DraftInput({
  label,
  onValueChange,
  onSend,
  inline = false,
  ...props
}: DraftInputProps) {
  return (
    <textarea
      {...props}
      data-slot="draft-input"
      rows={1}
      dir="auto"
      aria-label={label}
      onChange={(event) => onValueChange(event.target.value)}
      onKeyDown={(event) => {
        if (
          !onSend ||
          event.key !== "Enter" ||
          event.shiftKey ||
          isImeKey(event.nativeEvent)
        ) {
          return;
        }
        event.preventDefault();
        if (!props.readOnly && !event.repeat) onSend();
      }}
      {...stylex.props(
        styles.field,
        inline ? styles.inline : styles.block,
        type.uiMd,
        draftEditor,
      )}
    />
  );
}
