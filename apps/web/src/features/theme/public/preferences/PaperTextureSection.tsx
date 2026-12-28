import { useT } from "@/lib/i18n/index";
import { SettingChoice, SettingField, Slider } from "@flame/ui";
import {
  PAPER_TEXTURES,
  useAppearance,
  useAppearanceEdit,
} from "@/features/theme/public/appearance";
import { APPEARANCE_FIELDS, useSettingsField } from "@/features/settings/public/fieldFocus";

export function PaperTextureSection() {
  const t = useT();
  const textureField = useSettingsField(APPEARANCE_FIELDS.paperTexture);
  const strengthField = useSettingsField(APPEARANCE_FIELDS.textureStrength);
  const paperTexture = useAppearance((s) => s.paperTexture);
  const strength = useAppearance((s) => s.paperTextureStrength);
  const { setPaperTexture, setPaperTextureStrength } = useAppearanceEdit();
  const hasTexture = paperTexture !== "off";

  return (
    <>
      <SettingChoice
        segmented
        ref={(control) => {
          textureField.ref.current = control;
          if (!hasTexture) strengthField.ref.current = control;
        }}
        label={textureField.label}
        options={PAPER_TEXTURES.map((value) => ({
          value,
          label: t(`settings.paperTexture.${value}`),
        }))}
        value={paperTexture}
        onValueChange={setPaperTexture}
      />
      {hasTexture && (
        <SettingField label={strengthField.label}>
          <Slider
            ref={(input) => {
              strengthField.ref.current = input;
            }}
            value={strength}
            min={1}
            max={5}
            onValueChange={setPaperTextureStrength}
            showValue
          />
        </SettingField>
      )}
    </>
  );
}
