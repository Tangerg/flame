import { SettingField, Slider } from "@flame/ui";
import { APPEARANCE_FIELDS, useSettingsField } from "@/features/settings/public/fieldFocus";
import { useAppearance, useAppearanceEdit } from "@/features/theme/public/appearance";

export function ContrastSection() {
  const field = useSettingsField<HTMLInputElement>(APPEARANCE_FIELDS.contrast);
  const contrast = useAppearance((s) => s.contrast);
  const { setContrast } = useAppearanceEdit();

  return (
    <SettingField label={field.label}>
      <Slider ref={field.ref} value={contrast} onValueChange={setContrast} showValue />
    </SettingField>
  );
}
