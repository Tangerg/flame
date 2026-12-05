import * as stylex from "@stylexjs/stylex";
import { Slider } from "@flame/ui";
import { CONTRAST_FIELD, useSettingsField } from "@/features/settings/public/fieldFocus";
import { useAppearance, useAppearanceEdit } from "@/features/theme/public/appearance";
import { SettingRow } from "@/ui/settings/SettingRow";
import { type as typeStep } from "@flame/ui/tokens.stylex";
import { settingStyles as ss } from "@/ui/settings/settingStyles";

export function ContrastSection() {
  const field = useSettingsField<HTMLInputElement>(CONTRAST_FIELD);
  const contrast = useAppearance((s) => s.contrast);
  const { setContrast } = useAppearanceEdit();

  return (
    <SettingRow label={field.label}>
      <div {...stylex.props(ss.lineWide)}>
        <Slider
          value={contrast}
          min={0}
          max={100}
          onValueChange={setContrast}
          ariaLabel={field.label}
          ref={field.ref}
        />
        <span {...stylex.props(ss.readout, typeStep.uiMd)}>{contrast}</span>
      </div>
    </SettingRow>
  );
}
