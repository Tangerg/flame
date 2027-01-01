import * as stylex from "@stylexjs/stylex";
import { useId, type ReactNode, type Ref } from "react";
import { controlStyles } from "../control.styles";
import { Field } from "../basic/field";
import { formFieldGroup } from "../basic/form-attempt";
import { color } from "../tokens.stylex";

const styles = stylex.create({
  // Starts under the label, not under the control's own padding.
  message: { margin: 0 },
  error: { color: color.dangerSoftForeground },
});

export interface FieldMessages {
  /** What the control expects. */
  hint?: ReactNode;
  /** What to correct. It takes the hint's line. */
  error?: ReactNode;
  errorRef?: Ref<HTMLDivElement>;
}

const hintProps = () => ({
  "data-slot": "description",
  ...stylex.props(controlStyles.description, styles.message),
});

const errorProps = () => ({
  "data-slot": "field-error",
  role: "alert",
  ...stylex.props(controlStyles.description, styles.message, styles.error),
});

/** The one line that stands under the name or the control of a `Field`. */
export function FieldFeedback({ hint, error, errorRef }: FieldMessages) {
  return error ? (
    <Field.Error>
      <div ref={errorRef} {...errorProps()}>
        {error}
      </div>
    </Field.Error>
  ) : hint ? (
    <Field.Description>
      <div {...hintProps()}>{hint}</div>
    </Field.Description>
  ) : null;
}

/** The same line for a group of controls, which has no `Field` to join them. */
export function useGroupMessages(
  { error, hint, errorRef }: FieldMessages,
  description?: ReactNode,
) {
  const message = error || hint;
  const invalid = Boolean(error);
  const labelId = useId();
  const messageId = useId();
  const descriptionId = description ? `${labelId}-description` : undefined;
  return {
    descriptionId,
    root: {
      role: "group",
      "aria-labelledby": labelId,
      "aria-describedby":
        [descriptionId, message && messageId].filter(Boolean).join(" ") ||
        undefined,
      ...formFieldGroup(invalid),
    },
    label: { id: labelId },
    message: message && (
      <div
        ref={invalid ? errorRef : undefined}
        id={messageId}
        {...(invalid ? errorProps() : hintProps())}
      >
        {message}
      </div>
    ),
  } as const;
}
