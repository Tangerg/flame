import { Field as BaseField } from "@base-ui/react/field";
import * as stylex from "@stylexjs/stylex";
import {
  createContext,
  use,
  useId,
  useLayoutEffect,
  useRef,
  useState,
  type ComponentPropsWithRef,
  type Ref,
  type ReactElement,
  type ReactNode,
} from "react";
import { clsx } from "clsx";
import { CARD_SURFACE } from "./control-surface";
import { descriptionVariants } from "./description.styles";
import { fieldErrorVariants } from "./field-error.styles";
import { refusedControl, submitFromAnywhere } from "./form-attempt";
import { Metadata } from "./panel";
import { useSharedRef } from "./shared-ref";
import { Slider } from "./slider";
import { Switch, type SwitchProps } from "./switch";
import { Input } from "./text-field";
import type { useRangeField } from "./use-range-field";
import { color, layout, space, type, weight } from "./tokens.stylex";

const singleLineHeading =
  ':is([data-slot="form-field"]:not(:has(textarea)) > *)';
const textAreaHeading = ':is([data-slot="form-field"]:has(textarea) > *)';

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
    flexBasis: { default: "auto", [singleLineHeading]: "100%" },
    justifySelf: "start",
    overflowWrap: "anywhere",
    color: color.foregroundSoft,
    fontWeight: weight.medium,
  },
  fieldHeading: {
    display: "flex",
    flexBasis: { default: "auto", [singleLineHeading]: "100%" },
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
  // Beside a text area's name, it leaves the line as tall as the name.
  fieldAction: {
    "--ghost-hang-end": 1,
    minWidth: 0,
    maxWidth: "100%",
    marginBlock: {
      default: 0,
      [textAreaHeading]: "calc((1lh - var(--control-height-md)) / 2)",
    },
  },
  rangeLine: {
    display: "flex",
    alignItems: "center",
    justifyContent: "space-between",
    gap: space.s2,
    overflowWrap: "anywhere",
    fontVariantNumeric: "tabular-nums",
  },
  rangeInput: {
    width: "min(45%, 8em)",
    flexShrink: 0,
    textAlign: "end",
    fontVariantNumeric: "tabular-nums",
  },
  rangeEnd: { color: color.muted, maxWidth: "25%", flexShrink: 0 },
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
  compactRow: {
    gridTemplateColumns: "repeat(auto-fit,minmax(min(100%,8rem),1fr))",
  },
  setting: {
    display: "flex",
    flexWrap: "wrap",
    alignItems: "start",
    columnGap: layout.fieldGap,
    rowGap: layout.labelGap,
    minWidth: 0,
  },
  switchSetting: {
    display: "grid",
    gridTemplateColumns: "minmax(0,14rem) minmax(min-content,1fr)",
  },
  switchMessage: { gridColumn: "1 / -1" },
  // All but the last of what is left goes to the control, so the controls of a
  // list share an edge. Where both do not fit, the name takes a line of its own.
  settingCopy: { flex: "1 1 14rem", minWidth: 0, overflowWrap: "anywhere" },
  settingControl: { flex: "999 1 16rem", minWidth: 0 },
  // Name and control share a line however tall the control is.
  settingName: {
    display: "flex",
    alignItems: "center",
    minHeight: "var(--control-height-md)",
  },
  settingLabel: { color: color.foreground, fontWeight: weight.medium },
  // A control that fills its line stays near its name. One that needs more for
  // what it shows, such as a row of segments, takes it.
  settingLine: {
    display: "grid",
    gridTemplateColumns: "minmax(min(100%,20rem),max-content)",
    alignContent: "center",
    minHeight: "var(--control-height-md)",
  },
  settingWithAction: {
    gridTemplateColumns: "minmax(0,20rem) max-content",
    alignItems: "center",
    columnGap: layout.controlGap,
    justifyContent: "start",
  },
  settingControls: {
    display: "flex",
    flexWrap: "wrap",
    alignItems: "center",
    gap: layout.controlGap,
    minHeight: "var(--control-height-md)",
    minWidth: 0,
    maxWidth: "20rem",
  },
  // Each control stands closer to its own name than to the next one.
  settingControlGroup: { columnGap: space.s6 },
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
  className,
  ref,
  onKeyDown,
  onSubmit,
  ...props
}: ComponentPropsWithRef<"form">) {
  const form = useRef<HTMLFormElement>(null);
  const [attempts, setAttempts] = useState(0);
  useLayoutEffect(() => {
    if (attempts > 0) refusedControl(form.current)?.focus();
  }, [attempts]);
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
  errorRef?: Ref<HTMLDivElement>;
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
    // A native label would also press the control: a select would open.
    <BaseField.Label
      nativeLabel={false}
      render={<span />}
      {...stylex.props(styles.fieldLabel, type.uiSm)}
    >
      {label}
    </BaseField.Label>
  );
  return (
    <BaseField.Root
      data-slot="form-field"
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
    </BaseField.Root>
  );
}

const InField = createContext(false);

export function FieldOption({ children }: { children: ReactElement }) {
  return use(InField) ? <BaseField.Item render={children} /> : children;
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
      <InField value>{children}</InField>
      <FieldFeedback hint={hint} error={error} errorRef={errorRef} />
    </div>
  );
}

function FieldFeedback({ hint, error, errorRef }: FieldMessages) {
  return error ? (
    <BaseField.Error match ref={errorRef} {...errorProps()}>
      {error}
    </BaseField.Error>
  ) : hint ? (
    <BaseField.Description {...hintProps()}>{hint}</BaseField.Description>
  ) : null;
}

export interface SettingFieldProps extends FieldMessages {
  label: string;
  /** What the setting is for. */
  description?: ReactNode;
  action?: ReactNode;
  children: ReactNode;
}

function SettingLabel({
  label,
  description,
}: Pick<SettingFieldProps, "label" | "description">) {
  return (
    <div {...stylex.props(styles.settingCopy)}>
      <div {...stylex.props(styles.settingName)}>
        <BaseField.Label
          nativeLabel={false}
          render={<span />}
          {...stylex.props(styles.settingLabel, type.uiMd)}
        >
          {label}
        </BaseField.Label>
      </div>
      {description && (
        <BaseField.Description render={<Metadata />}>
          {description}
        </BaseField.Description>
      )}
    </div>
  );
}

export type SettingSwitchProps = Omit<SettingFieldProps, "children"> &
  Pick<SwitchProps, "ref" | "disabled"> & {
    checked: boolean;
    onCheckedChange: NonNullable<SwitchProps["onCheckedChange"]>;
  };

export function SettingSwitch({
  label,
  description,
  error,
  hint,
  errorRef,
  action,
  ...control
}: SettingSwitchProps) {
  return (
    <BaseField.Root
      data-slot="form-field"
      invalid={Boolean(error)}
      {...stylex.props(styles.setting, styles.switchSetting)}
    >
      <SettingLabel label={label} description={description} />
      <div {...stylex.props(styles.settingControls)}>
        <Switch {...control} />
        {action}
      </div>
      {(error || hint) && (
        <div {...stylex.props(styles.switchMessage)}>
          <FieldFeedback hint={hint} error={error} errorRef={errorRef} />
        </div>
      )}
    </BaseField.Root>
  );
}

/** A `FormField` in a list of settings: each applies at once, beside its name. */
export function SettingField({
  label,
  description,
  hint,
  error,
  errorRef,
  action,
  children,
}: SettingFieldProps) {
  return (
    <BaseField.Root
      data-slot="form-field"
      invalid={Boolean(error)}
      {...stylex.props(styles.setting)}
    >
      <SettingLabel label={label} description={description} />
      <div {...stylex.props(styles.settingControl)}>
        <FieldBody hint={hint} error={error} errorRef={errorRef}>
          <div
            {...stylex.props(
              styles.settingLine,
              !!action && styles.settingWithAction,
            )}
          >
            {children}
            {action}
          </div>
        </FieldBody>
      </div>
    </BaseField.Root>
  );
}

/** A `FormGroup` in a list of settings: several controls beside one name. */
export function SettingGroup({
  label,
  description,
  hint,
  error,
  errorRef,
  children,
}: Omit<SettingFieldProps, "action">) {
  const group = useGroupMessages({ error, hint, errorRef }, description);
  return (
    <div {...group.root} {...stylex.props(styles.setting)}>
      <div {...stylex.props(styles.settingCopy)}>
        <div {...stylex.props(styles.settingName)}>
          <span
            {...group.label}
            {...stylex.props(styles.settingLabel, type.uiMd)}
          >
            {label}
          </span>
        </div>
        {description && (
          <Metadata id={group.descriptionId}>{description}</Metadata>
        )}
      </div>
      <div {...stylex.props(styles.settingControl, styles.fieldBody)}>
        <div
          {...stylex.props(styles.settingControls, styles.settingControlGroup)}
        >
          {children}
        </div>
        {group.message}
      </div>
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

function useGroupMessages(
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
      "data-slot": "form-field",
      "data-invalid": invalid ? "" : undefined,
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
