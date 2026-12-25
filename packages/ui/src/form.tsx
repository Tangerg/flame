import { Field as BaseField } from "@base-ui/react/field";
import * as stylex from "@stylexjs/stylex";
import { useId, type ComponentPropsWithRef, type ReactNode } from "react";
import { clsx } from "clsx";
import { CARD_SURFACE } from "./control-surface";
import { descriptionVariants } from "./description.styles";
import { fieldErrorVariants } from "./field-error.styles";
import { Metadata } from "./panel";
import { color, layout, space, type, weight } from "./tokens.stylex";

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
    gridTemplateColumns: "minmax(0,1fr)",
    alignContent: "start",
    gap: layout.labelGap,
    minWidth: 0,
  },
  fieldWithAction: {
    gridTemplateColumns: "minmax(0,1fr) auto",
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
    justifySelf: "start",
    color: color.foregroundSoft,
    fontWeight: weight.medium,
  },
  fieldAction: { gridColumn: "2", gridRow: "2" },
  // Starts under the label, not under the control's own padding.
  fieldMessage: { margin: 0, padding: 0 },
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
  // Beside each other as long as both have room. The name stands on the line of
  // the control's own text.
  settingField: {
    display: "grid",
    gridTemplateColumns: "repeat(auto-fit,minmax(min(100%,12rem),1fr))",
    alignItems: "first baseline",
    columnGap: layout.fieldGap,
    rowGap: layout.labelGap,
    minWidth: 0,
  },
  settingCopy: { display: "grid", gap: space.s1, minWidth: 0 },
  settingLabel: {
    justifySelf: "start",
    color: color.foreground,
    fontWeight: weight.medium,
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

export function FormRow({ children }: { children: ReactNode }) {
  return (
    <div data-slot="form-row" {...stylex.props(styles.formRow)}>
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

export function Form({
  children,
  className,
  ...props
}: ComponentPropsWithRef<"form">) {
  const styled = stylex.props(styles.form);
  return (
    <form {...props} {...styled} className={clsx(styled.className, className)}>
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
    <section
      {...props}
      ref={ref}
      {...styled}
      className={clsx(styled.className, className)}
    >
      {children}
    </section>
  );
}

interface FieldMessages {
  /** What the control expects. */
  hint?: ReactNode;
  /** What to correct. It takes the hint's line. */
  error?: ReactNode;
}

const hintProps = () => {
  const styled = stylex.props(styles.fieldMessage);
  return {
    ...styled,
    "data-slot": "description",
    className: clsx(descriptionVariants(), styled.className),
  };
};

const errorProps = () => {
  const styled = stylex.props(styles.fieldMessage);
  return {
    ...styled,
    "data-slot": "field-error",
    role: "alert",
    className: clsx(fieldErrorVariants(), styled.className),
  };
};

type FormFieldProps = FieldMessages & { children: ReactNode } & (
    | {
        label: string;
        /** A command on the value, beside the control. */
        action?: ReactNode;
      }
    // A sole field its surface's title already names.
    | { label?: undefined; action?: undefined }
  );

/**
 * Its label names the control, its messages describe it and an error marks it
 * invalid, so the control repeats none of them.
 */
export function FormField({
  label,
  hint,
  error,
  action,
  children,
}: FormFieldProps) {
  return (
    <BaseField.Root
      data-slot="form-field"
      invalid={Boolean(error)}
      {...stylex.props(styles.field, Boolean(action) && styles.fieldWithAction)}
    >
      {label !== undefined && (
        // A native label would also press the control: a select would open.
        <BaseField.Label
          nativeLabel={false}
          render={<span />}
          {...stylex.props(styles.fieldLabel, type.uiSm)}
        >
          {label}
        </BaseField.Label>
      )}
      <FieldBody hint={hint} error={error}>
        {children}
      </FieldBody>
      {action && <div {...stylex.props(styles.fieldAction)}>{action}</div>}
    </BaseField.Root>
  );
}

function FieldBody({
  hint,
  error,
  children,
}: FieldMessages & { children: ReactNode }) {
  return (
    <div {...stylex.props(styles.fieldBody)}>
      {children}
      {error ? (
        <BaseField.Error match {...errorProps()}>
          {error}
        </BaseField.Error>
      ) : (
        hint && (
          <BaseField.Description {...hintProps()}>{hint}</BaseField.Description>
        )
      )}
    </div>
  );
}

/** A `FormField` in a list of settings: each applies at once, beside its name. */
export function SettingField({
  label,
  description,
  hint,
  error,
  children,
}: FieldMessages & {
  label: string;
  /** What the setting is for. */
  description?: ReactNode;
  children: ReactNode;
}) {
  return (
    <BaseField.Root
      data-slot="form-field"
      invalid={Boolean(error)}
      {...stylex.props(styles.settingField)}
    >
      <div {...stylex.props(styles.settingCopy)}>
        <BaseField.Label
          nativeLabel={false}
          render={<span />}
          {...stylex.props(styles.settingLabel, type.uiMd)}
        >
          {label}
        </BaseField.Label>
        {description && (
          <BaseField.Description render={<Metadata />}>
            {description}
          </BaseField.Description>
        )}
      </div>
      <FieldBody hint={hint} error={error}>
        {children}
      </FieldBody>
    </BaseField.Root>
  );
}

/** Its messages describe the group. Each control inside keeps its own validity. */
export function FormGroup({
  label,
  hint,
  error,
  children,
}: FieldMessages & {
  label: string;
  children: ReactNode;
}) {
  const labelId = useId();
  const messageId = useId();
  const message = error || hint;
  return (
    <div
      role="group"
      aria-labelledby={labelId}
      aria-describedby={message ? messageId : undefined}
      data-slot="form-field"
      data-invalid={error ? "" : undefined}
      {...stylex.props(styles.field)}
    >
      <span id={labelId} {...stylex.props(styles.fieldLabel, type.uiSm)}>
        {label}
      </span>
      <div {...stylex.props(styles.fieldBody)}>
        {children}
        {message && (
          <div id={messageId} {...(error ? errorProps() : hintProps())}>
            {message}
          </div>
        )}
      </div>
    </div>
  );
}
