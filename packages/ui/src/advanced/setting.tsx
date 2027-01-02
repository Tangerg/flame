import * as stylex from "@stylexjs/stylex";
import type { ReactNode } from "react";
import { Field } from "../basic/field";
import { Metadata } from "../basic/metadata";
import {
  SegmentedControl,
  type SegmentOption,
} from "../basic/segmented-control";
import { Select, type SelectProps } from "../basic/select";
import { Switch, type SwitchProps } from "../basic/switch";
import { color, layout, space, type, weight } from "../tokens.stylex";
import {
  FieldFeedback,
  useGroupMessages,
  type FieldMessages,
} from "./field-messages";

const WIDTH = "16rem";

const styles = stylex.create({
  row: {
    display: "flex",
    flexWrap: "wrap",
    alignItems: "center",
    justifyContent: "space-between",
    columnGap: space.s6,
    rowGap: layout.labelGap,
    minWidth: 0,
    minHeight: "var(--control-height-md)",
  },
  oneLine: { flexWrap: "nowrap" },
  words: {
    display: "grid",
    flex: "1 1 12rem",
    gap: space.s0_5,
    minWidth: 0,
    overflowWrap: "anywhere",
  },
  name: {
    justifySelf: "start",
    color: color.foreground,
    fontWeight: weight.medium,
  },
  controls: {
    display: "flex",
    flex: "0 1 auto",
    flexWrap: "wrap",
    alignItems: "center",
    justifyContent: "flex-end",
    gap: layout.controlGap,
    minWidth: 0,
    maxWidth: "100%",
  },
  aside: { flexShrink: 0, flexWrap: "nowrap" },
  // What fills its place has one width, so that both its edges line up down a list.
  filled: { display: "grid", width: WIDTH, maxWidth: "100%" },
  several: { minWidth: `min(100%, ${WIDTH})` },
});

export interface SettingFieldProps extends FieldMessages {
  label: string;
  /** What the setting is for. */
  description?: ReactNode;
  /** A command on the value. It stands before the control. */
  action?: ReactNode;
  children: ReactNode;
}

function SettingRow({
  label,
  description,
  hint,
  error,
  errorRef,
  action,
  oneLine = false,
  children,
}: SettingFieldProps & { oneLine?: boolean }) {
  return (
    <Field
      invalid={Boolean(error)}
      {...stylex.props(styles.row, oneLine && styles.oneLine)}
    >
      <div {...stylex.props(styles.words)}>
        <Field.Label>
          <span {...stylex.props(styles.name, type.uiMd)}>{label}</span>
        </Field.Label>
        {description && (
          <Field.Description>
            <Metadata>{description}</Metadata>
          </Field.Description>
        )}
        <FieldFeedback hint={hint} error={error} errorRef={errorRef} />
      </div>
      <div {...stylex.props(styles.controls, oneLine && styles.aside)}>
        {action}
        {children}
      </div>
    </Field>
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
    <SettingRow
      oneLine
      label={label}
      description={description}
      hint={hint}
      error={error}
      errorRef={errorRef}
      action={action}
    >
      <Switch {...control} />
    </SettingRow>
  );
}

/**
 * A `FormField` in a list of settings: each applies at once, across from its name. The control
 * fills the width that the fields of the list share.
 */
export function SettingField({ children, ...setting }: SettingFieldProps) {
  return (
    <SettingRow {...setting}>
      <div {...stylex.props(styles.filled)}>{children}</div>
    </SettingRow>
  );
}

export type SettingChoiceProps<Value extends string | number> = Omit<
  SettingFieldProps,
  "children"
> &
  Pick<SelectProps<Value>, "ref" | "disabled" | "onValueChange"> &
  (
    | {
        segmented: true;
        options: readonly SegmentOption<Value>[];
        value: Value;
      }
    | ({ segmented?: false } & Pick<
        SelectProps<Value>,
        "value" | "options" | "search" | "placeholder"
      >)
  );

export function SettingChoice<Value extends string | number>({
  label,
  description,
  hint,
  error,
  errorRef,
  action,
  ref,
  ...choice
}: SettingChoiceProps<Value>) {
  const { segmented, ...control } = choice;
  const setting = { label, description, hint, error, errorRef, action };
  return segmented ? (
    <SettingRow {...setting}>
      <SegmentedControl selectedRef={ref} {...control} />
    </SettingRow>
  ) : (
    <SettingField {...setting}>
      <Select ref={ref} {...control} />
    </SettingField>
  );
}

/** A `FormGroup` in a list of settings: several controls across from one name. */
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
    <div {...group.root} {...stylex.props(styles.row)}>
      <div {...stylex.props(styles.words)}>
        <span {...group.label} {...stylex.props(styles.name, type.uiMd)}>
          {label}
        </span>
        {description && (
          <Metadata id={group.descriptionId}>{description}</Metadata>
        )}
        {group.message}
      </div>
      <div {...stylex.props(styles.controls, styles.several)}>{children}</div>
    </div>
  );
}
