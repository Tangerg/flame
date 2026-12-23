import type { Ref } from "react";
import { SegmentedControl } from "@flame/ui";
import { useT, type MessageKey } from "@/lib/i18n/index";
import { SettingRow } from "@/ui/settings/SettingRow";

export function SettingChoice<Value extends string | number>({
  label,
  options,
  value,
  onValueChange,
  ref,
}: {
  label: string;
  options: readonly { value: Value; label: MessageKey }[];
  value: Value;
  onValueChange: (value: Value) => void;
  /** Reaches the chosen segment, the only one in the tab order. */
  ref?: Ref<HTMLButtonElement>;
}) {
  const t = useT();
  return (
    <SettingRow label={label}>
      <SegmentedControl aria-label={label} value={value} onValueChange={onValueChange}>
        {options.map((option) => (
          <SegmentedControl.Item
            key={option.value}
            ref={option.value === value ? ref : undefined}
            value={option.value}
          >
            {t(option.label)}
          </SegmentedControl.Item>
        ))}
      </SegmentedControl>
    </SettingRow>
  );
}
