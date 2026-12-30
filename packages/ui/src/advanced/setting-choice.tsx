import { SettingField, type SettingFieldProps } from "./form";
import {
  SegmentedControl,
  type SegmentOption,
} from "../basic/segmented-control";
import { Select, type SelectProps } from "../basic/select";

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
  action,
  ref,
  ...choice
}: SettingChoiceProps<Value>) {
  const { segmented, ...control } = choice;
  return (
    <SettingField
      label={label}
      description={description}
      hint={hint}
      error={error}
      action={action}
    >
      {segmented ? (
        <SegmentedControl selectedRef={ref} {...control} />
      ) : (
        <Select ref={ref} {...control} />
      )}
    </SettingField>
  );
}
