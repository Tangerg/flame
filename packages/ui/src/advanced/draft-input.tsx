import * as stylex from "@stylexjs/stylex";
import type { Ref } from "react";
import { isImeKey } from "../keyboard";
import { color, leading, space, type } from "../tokens.stylex";

const inline = ':is([data-slot="message-field"] > *)';
const styles = stylex.create({
  field: {
    "--message-block":
      "calc((max(var(--control-height-md, 2.25rem), var(--control-target-min, 0px)) - 1lh) / 2)",
    flex: { default: "0 0 auto", [inline]: "1" },
    minWidth: 0,
    boxSizing: "border-box",
    fieldSizing: "content",
    minHeight: {
      default: "var(--composer-editor-min-height, 1.5lh)",
      [inline]: "calc(1lh + 2 * var(--message-block))",
    },
    maxHeight: {
      default: "8lh",
      [inline]: "calc(8lh + 2 * var(--message-block))",
    },
    margin: 0,
    paddingBlock: { default: 0, [inline]: "var(--message-block)" },
    paddingInline: { default: 0, [inline]: `${space.s2_5} ${space.s2}` },
    borderWidth: 0,
    outline: "none",
    resize: "none",
    overflowY: "auto",
    overscrollBehavior: "contain",
    color: color.foreground,
    backgroundColor: "transparent",
    fontFamily: "inherit",
    lineHeight: leading.body,
    "::placeholder": {
      color: "var(--field-placeholder, var(--muted))",
      opacity: "var(--composer-placeholder-opacity, 1)",
    },
  },
});

export interface DraftInputProps {
  label: string;
  placeholder?: string;
  value: string;
  onValueChange(value: string): void;
  onSend?(): void;
  readOnly?: boolean;
  "aria-describedby"?: string;
  ref?: Ref<HTMLTextAreaElement>;
}

export function DraftInput({
  label,
  onValueChange,
  onSend,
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
      {...stylex.props(styles.field, type.uiMd)}
    />
  );
}
