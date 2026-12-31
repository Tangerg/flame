import { SettingField, Slider } from "@flame/ui";
import { APPEARANCE_FIELDS, useSettingsField } from "@/features/settings/public/fieldFocus";
import { useAppearance, useAppearanceEdit } from "@/features/theme/public/appearance";

export function ContrastSection() {
  const { ref, label } = useSettingsField<HTMLInputElement>(APPEARANCE_FIELDS.contrast);
  const contrast = useAppearance((s) => s.contrast);
  const { setContrast } = useAppearanceEdit();

  return (
    <SettingField label={label}>
      <Slider ref={ref} value={contrast} onValueChange={setContrast} showValue />
    </SettingField>
  );
}
