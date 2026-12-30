import { Message, MessageAlert, MessagePlus } from "@flame/icons/react";
import * as stylex from "@stylexjs/stylex";
import type { Ref } from "react";
import { caretToEnd } from "../focus";
import { Icon, type IconGlyph } from "../basic/font-scale";
import { FormField } from "./form";
import { RecordSummary } from "../basic/records";
import { TextArea } from "../basic/text-field";
import { ToggleButton, ToggleButtonGroup } from "../basic/toggle-button";
import { color, layout, space, surface } from "../tokens.stylex";
import { Tooltip } from "../basic/tooltip";

const styles = stylex.create({
  bar: {
    display: "inline-flex",
    alignItems: "center",
    minWidth: 0,
    flexWrap: "wrap",
    gap: space.s0_5,
  },
  selected: {
    backgroundColor: surface.accentSoft,
    color: color.accentSoftForeground,
  },
  warning: {
    color: color.warningSoftForeground,
  },
  editor: {
    display: "grid",
    gridTemplateColumns: "minmax(0,1fr)",
    minWidth: 0,
    gap: layout.fieldGap,
  },
  text: { maxHeight: "46dvh" },
});

export interface RatingOption<Value extends string> {
  value: Value;
  label: string;
  icon: IconGlyph;
}

interface RatingProps<Value extends string> {
  label: string;
  options: readonly RatingOption<Value>[];
  value?: NoInfer<Value>;
  readOnly?: boolean;
}

export interface RatingBarProps<
  Value extends string,
> extends RatingProps<Value> {
  loading?: boolean;
  description?: string;
  pendingValue?: NoInfer<Value>;
  onRate(value: Value, origin: HTMLButtonElement): void;
  comment: {
    label: string;
    state?: "empty" | "warning";
    ref?: Ref<HTMLButtonElement>;
    isPending?: boolean;
    onOpen(origin: HTMLButtonElement): void;
  };
}

export function RatingBar<Value extends string>({
  label,
  options,
  value,
  onRate,
  loading,
  description,
  pendingValue,
  readOnly,
  comment,
}: RatingBarProps<Value>) {
  const busy = pendingValue !== undefined || comment.isPending;
  const warning = comment.state === "warning";
  return (
    <div
      role="group"
      aria-label={label}
      data-slot="rating-bar"
      {...stylex.props(styles.bar)}
    >
      {options.map((option) => (
        <Tooltip.Button
          key={option.value}
          aria-label={option.label}
          aria-pressed={value === option.value}
          aria-busy={loading}
          aria-description={description}
          variant="ghost"
          size="sm"
          isIconOnly
          disabled={readOnly || busy}
          isPending={pendingValue === option.value}
          onClick={(event) => onRate(option.value, event.currentTarget)}
          {...stylex.props(value === option.value && styles.selected)}
        >
          <Icon glyph={option.icon} />
        </Tooltip.Button>
      ))}
      <Tooltip.Button
        ref={comment.ref}
        aria-label={comment.label}
        aria-haspopup="dialog"
        size="sm"
        isIconOnly
        variant="ghost"
        disabled={busy}
        isPending={comment.isPending}
        onClick={(event) => comment.onOpen(event.currentTarget)}
      >
        <Icon
          glyph={
            warning
              ? MessageAlert
              : comment.state === "empty"
                ? MessagePlus
                : Message
          }
          {...stylex.props(warning && styles.warning)}
        />
      </Tooltip.Button>
    </div>
  );
}

export interface RatingEditorProps<
  Value extends string,
> extends RatingProps<Value> {
  onValueChange(value: Value | undefined): void;
  commentLabel: string;
  comment: string;
  onCommentChange(text: string): void;
  autoFocus?: boolean;
  isPending?: boolean;
}

export function RatingEditor<Value extends string>({
  label,
  options,
  value,
  onValueChange,
  commentLabel,
  comment,
  onCommentChange,
  readOnly,
  autoFocus,
  isPending,
}: RatingEditorProps<Value>) {
  const selected = options.find((option) => option.value === value);
  return (
    <div data-slot="rating-editor" {...stylex.props(styles.editor)}>
      {readOnly ? (
        selected && (
          <RecordSummary title={selected.label} icon={selected.icon} />
        )
      ) : (
        <ToggleButtonGroup<Value>
          aria-label={label}
          value={value === undefined ? [] : [value]}
          disabled={isPending}
          onValueChange={([next]) => onValueChange(next)}
        >
          {options.map((option) => (
            <ToggleButton key={option.value} value={option.value}>
              <Icon glyph={option.icon} />
              {option.label}
            </ToggleButton>
          ))}
        </ToggleButtonGroup>
      )}
      {(!readOnly || comment !== "") && (
        <FormField label={commentLabel}>
          <TextArea
            ref={autoFocus ? caretToEnd : undefined}
            autoFocus={autoFocus}
            value={comment}
            onChange={(event) => onCommentChange(event.currentTarget.value)}
            rows={4}
            readOnly={isPending || readOnly}
            {...stylex.props(styles.text)}
          />
        </FormField>
      )}
    </div>
  );
}
