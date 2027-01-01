import * as stylex from "@stylexjs/stylex";
import {
  useLayoutEffect,
  useRef,
  useState,
  type ComponentPropsWithRef,
  type Ref,
  type ReactNode,
} from "react";
import { clsx } from "clsx";
import { CARD_SURFACE } from "../control-surface";
import { Field } from "../basic/field";
import {
  FieldFeedback,
  useGroupMessages,
  type FieldMessages,
} from "./field-messages";
import { refusedControl, submitFromAnywhere } from "../basic/form-attempt";
import { isReaderAt } from "../basic/record-focus";
import { Metadata } from "../basic/metadata";
import { useSharedRef } from "../shared-ref";
import { SurfaceContext } from "../surface-context";
import { Slider } from "../basic/slider";
import { Input } from "../basic/text-field";
import type { useRangeField } from "./use-range-field";
import { color, layout, space, type, weight } from "../tokens.stylex";

// Labels in a row share their lines, so one that wraps moves the controls beside it too.
const inRow = ':is([data-slot="form-row"] > *)';

const styles = stylex.create({
  actions: {
    display: "flex",
    flexWrap: "wrap",
    alignItems: "center",
    gap: layout.controlGap,
    minWidth: 0,
  },
  field: {
    display: "grid",
    gridRow: { default: null, [inRow]: "span 2" },
    gridTemplateColumns: "minmax(0,1fr)",
    gridTemplateRows: { default: null, [inRow]: "subgrid" },
    alignContent: "start",
    alignSelf: { default: null, [inRow]: "stretch" },
    gap: layout.labelGap,
    minWidth: 0,
  },
  fieldWithAction: {
    // A text area has its name and the action above it, on a line as tall as the name.
    "--form-heading": { default: "100%", ":has(textarea)": "auto" },
    "--form-action-margin": {
      default: "0px",
      ":has(textarea)": "calc((1lh - var(--control-height-md)) / 2)",
    },
    display: "flex",
    flexWrap: "wrap",
    justifyContent: "space-between",
    alignItems: { default: "start", ":has(textarea)": "center" },
    columnGap: layout.controlGap,
  },
  fieldBody: {
    display: "grid",
    gridTemplateColumns: "minmax(0,1fr)",
    alignContent: "start",
    gap: layout.labelGap,
    minWidth: 0,
  },
  fieldLabel: {
    gridColumn: "1 / -1",
    flexBasis: "var(--form-heading, auto)",
    justifySelf: "start",
    overflowWrap: "anywhere",
    color: color.foregroundSoft,
    fontWeight: weight.medium,
  },
  fieldHeading: {
    display: "flex",
    flexBasis: "var(--form-heading, auto)",
    justifyContent: "space-between",
    gridColumn: "1 / -1",
    alignItems: "baseline",
    columnGap: layout.controlGap,
  },
  withAction: {
    flexGrow: 1,
    flexBasis: { default: "10em", ":has(textarea)": "100%" },
    order: { default: 0, ":has(textarea)": 1 },
  },
  fieldAction: {
    "--ghost-hang-end": 1,
    minWidth: 0,
    maxWidth: "100%",
    marginBlock: "var(--form-action-margin)",
  },
  rangeLine: {
    display: "flex",
    alignItems: "center",
    justifyContent: "space-between",
    gap: space.s2,
    overflowWrap: "anywhere",
    fontVariantNumeric: "tabular-nums",
  },
  rangeInput: { width: "min(45%, 8em)", flexShrink: 0 },
  rangeEnd: { color: color.muted, maxWidth: "25%", flexShrink: 0 },
  form: {
    display: "grid",
    gridTemplateColumns: "minmax(0,1fr)",
    gap: layout.sectionGap,
    minWidth: 0,
  },
  formActionGroup: { maxWidth: "100%" },
  // Auxiliary actions start the row, so a borderless one keeps the column edge.
  auxiliary: { "--ghost-hang": 1 },
  formActions: {
    display: "flex",
    alignItems: "center",
    flexWrap: "wrap",
    gap: layout.contentGap,
    minWidth: 0,
  },
  formActionsUnit: {
    display: "grid",
    gridTemplateColumns: "minmax(0,1fr)",
    gap: layout.sectionGap,
    minWidth: 0,
  },
  formFields: {
    display: "grid",
    gridTemplateColumns: "minmax(0,1fr)",
    gap: layout.fieldGap,
    minWidth: 0,
  },
  formMainActions: { marginInlineStart: "auto", justifyContent: "flex-end" },
  // Tracks shared through a subgrid stretch when its gap differs from the
  // row's, so the row takes the field's gap and each field adds the rest.
  formRow: {
    display: "grid",
    gridTemplateColumns: "repeat(auto-fit,minmax(min(100%,12rem),1fr))",
    alignItems: "start",
    columnGap: layout.fieldGap,
    rowGap: layout.labelGap,
    marginBlockStart: `calc(${layout.labelGap} - ${layout.fieldGap})`,
    minWidth: 0,
    ":where(*) > *": {
      marginBlockStart: `calc(${layout.fieldGap} - ${layout.labelGap})`,
    },
  },
  compactRow: {
    gridTemplateColumns: "repeat(auto-fit,minmax(min(100%,8rem),1fr))",
  },
  formSection: { margin: 0, padding: 0, borderWidth: 0, minWidth: 0 },
  legend: {
    padding: 0,
    marginBlockEnd: layout.contentGap,
    color: color.muted,
    fontWeight: weight.semibold,
  },
  recordForm: {
    paddingInline: layout.cardPadding,
    paddingBlock: layout.cardPadding,
  },
});

export function FormRow({
  children,
  compact,
}: {
  children: ReactNode;
  compact?: boolean;
}) {
  return (
    <div
      data-slot="form-row"
      {...stylex.props(styles.formRow, compact && styles.compactRow)}
    >
      {children}
    </div>
  );
}

export function FormSection({
  title,
  description,
  children,
}: {
  title: string;
  description?: ReactNode;
  children: ReactNode;
}) {
  return (
    <fieldset {...stylex.props(styles.formSection)}>
      <legend {...stylex.props(styles.legend, type.uiSm)}>{title}</legend>
      <div {...stylex.props(styles.formFields)}>
        {description && <Metadata>{description}</Metadata>}
        {children}
      </div>
    </fieldset>
  );
}

export function FormActions({
  label,
  auxiliaryAction,
  feedback,
  children,
}: {
  label: string;
  auxiliaryAction?: ReactNode;
  feedback?: ReactNode;
  children: ReactNode;
}) {
  return (
    <div
      role="group"
      aria-label={label}
      {...stylex.props(styles.formActionsUnit)}
    >
      <div {...stylex.props(styles.formActions)}>
        {auxiliaryAction && (
          <div
            {...stylex.props(
              styles.actions,
              styles.formActionGroup,
              styles.auxiliary,
            )}
          >
            {auxiliaryAction}
          </div>
        )}
        <div
          {...stylex.props(
            styles.actions,
            styles.formActionGroup,
            styles.formMainActions,
          )}
        >
          {children}
        </div>
      </div>
      {feedback}
    </div>
  );
}

/**
 * Fields among the content of a page, and the one command that uses them. A field
 * that refuses what was entered takes the focus.
 */
export function Form({
  children,
  isPending = false,
  className,
  ref,
  onKeyDown,
  onSubmit,
  ...props
}: ComponentPropsWithRef<"form"> & {
  /** The submitted command is running; its refusals come before this ends. */
  isPending?: boolean;
}) {
  const form = useRef<HTMLFormElement>(null);
  const [attempts, setAttempts] = useState(0);
  const answered = useRef(0);
  useLayoutEffect(() => {
    const place = form.current;
    if (!place || isPending || attempts === answered.current) return;
    answered.current = attempts;
    const { activeElement } = place.ownerDocument;
    // Somebody who went on meanwhile stays where they are.
    if (place.contains(activeElement) || isReaderAt(place)) {
      refusedControl(place)?.focus();
    }
  }, [attempts, isPending]);
  const styled = stylex.props(styles.form);
  return (
    <form
      {...props}
      ref={useSharedRef(form, ref)}
      onKeyDown={(event) => {
        onKeyDown?.(event);
        submitFromAnywhere(event);
      }}
      onSubmit={(event) => {
        setAttempts((count) => count + 1);
        onSubmit?.(event);
      }}
      {...styled}
      className={clsx(styled.className, className)}
    >
      {children}
    </form>
  );
}

export function RecordForm({
  children,
  ref,
  className,
  ...props
}: ComponentPropsWithRef<"section">) {
  const styled = stylex.props(
    CARD_SURFACE.face,
    styles.form,
    styles.recordForm,
  );
  return (
    <SurfaceContext value>
      <section
        {...props}
        ref={ref}
        {...styled}
        className={clsx(styled.className, className)}
      >
        {children}
      </section>
    </SurfaceContext>
  );
}

type FormFieldProps = FieldMessages & { children: ReactNode } & (
    | {
        label: string;
        detail?: ReactNode;
        /** A command on the value, beside the control or above a text area. */
        action?: ReactNode;
      }
    // A sole field its surface's title already names.
    | { label?: undefined; action?: undefined; detail?: undefined }
  );

/**
 * Its label names the control, its messages describe it and an error marks it
 * invalid, so the control repeats none of them.
 */
export function FormField({
  label,
  detail,
  hint,
  error,
  errorRef,
  action,
  children,
}: FormFieldProps) {
  const withAction = Boolean(action);
  const name = label !== undefined && (
    <Field.Label>
      <span {...stylex.props(styles.fieldLabel, type.uiSm)}>{label}</span>
    </Field.Label>
  );
  return (
    <Field
      invalid={Boolean(error)}
      {...stylex.props(styles.field, withAction && styles.fieldWithAction)}
    >
      {detail ? (
        <div {...stylex.props(styles.fieldHeading)}>
          {name}
          {detail}
        </div>
      ) : (
        name
      )}
      <FieldBody
        hint={hint}
        error={error}
        errorRef={errorRef}
        withAction={withAction}
      >
        {children}
      </FieldBody>
      {action && (
        <div {...stylex.props(styles.fieldAction, type.uiSm)}>{action}</div>
      )}
    </Field>
  );
}

function FieldBody({
  hint,
  error,
  errorRef,
  withAction,
  children,
}: FieldMessages & { children: ReactNode; withAction?: boolean }) {
  return (
    <div {...stylex.props(styles.fieldBody, withAction && styles.withAction)}>
      {children}
      <FieldFeedback hint={hint} error={error} errorRef={errorRef} />
    </div>
  );
}

/** Its messages describe the group. Each control inside keeps its own validity. */
export function FormGroup({
  label,
  hint,
  error,
  errorRef,
  children,
}: FieldMessages & {
  label: string;
  children: ReactNode;
}) {
  const group = useGroupMessages({ error, hint, errorRef });
  return (
    <div {...group.root} {...stylex.props(styles.field)}>
      <span {...group.label} {...stylex.props(styles.fieldLabel, type.uiSm)}>
        {label}
      </span>
      <div {...stylex.props(styles.fieldBody)}>
        {children}
        {group.message}
      </div>
    </div>
  );
}

export interface RangeFieldProps {
  ref?: Ref<HTMLInputElement>;
  errorRef?: Ref<HTMLDivElement>;
  "aria-label"?: string;
  label: string;
  exactLabel: string;
  field: ReturnType<typeof useRangeField>;
  error?: ReactNode;
}

export function RangeField({
  ref,
  errorRef,
  "aria-label": name,
  label,
  exactLabel,
  field,
  error: externalError,
}: RangeFieldProps) {
  const { input, min, max, step, value, disabled, format } = field;
  const error = field.issue ?? externalError;
  const group = useGroupMessages({ error, errorRef });
  const bounds = { min, max, disabled };
  return (
    <div {...group.root} {...stylex.props(styles.field)}>
      <div {...stylex.props(styles.rangeLine)}>
        <span {...group.label} {...stylex.props(styles.fieldLabel, type.uiSm)}>
          {label}
        </span>
        <Input
          {...bounds}
          {...input}
          type="number"
          numeric
          required
          aria-label={exactLabel}
          aria-invalid={Boolean(error) || undefined}
          aria-describedby={group.root["aria-describedby"]}
          {...stylex.props(styles.rangeInput)}
        />
      </div>
      <div {...stylex.props(styles.rangeLine)}>
        <span aria-hidden {...stylex.props(styles.rangeEnd, type.uiSm)}>
          {format(min)}
        </span>
        <Slider
          {...bounds}
          ref={ref}
          aria-label={name}
          aria-labelledby={name ? undefined : group.label.id}
          aria-describedby={group.root["aria-describedby"]}
          step={step}
          value={value ?? min}
          onValueChange={field.move}
        />
        <span aria-hidden {...stylex.props(styles.rangeEnd, type.uiSm)}>
          {format(max)}
        </span>
      </div>
      {group.message}
    </div>
  );
}
