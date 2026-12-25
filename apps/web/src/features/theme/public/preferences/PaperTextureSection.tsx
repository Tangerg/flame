import { SettingField, Slider } from "@flame/ui";
import {
  PAPER_TEXTURES,
  useAppearance,
  useAppearanceEdit,
} from "@/features/theme/public/appearance";
import { SettingChoice } from "@/ui/settings/SettingChoice";
import { APPEARANCE_FIELDS, useSettingsField } from "@/features/settings/public/fieldFocus";

const TEXTURE_OPTIONS = PAPER_TEXTURES.map((texture) => ({
  value: texture,
  label: `settings.paperTexture.${texture}` as const,
}));

export function PaperTextureSection() {
  const textureField = useSettingsField(APPEARANCE_FIELDS.paperTexture);
  const strengthField = useSettingsField(APPEARANCE_FIELDS.textureStrength);
  const paperTexture = useAppearance((s) => s.paperTexture);
  const strength = useAppearance((s) => s.paperTextureStrength);
  const { setPaperTexture, setPaperTextureStrength } = useAppearanceEdit();
  const hasTexture = paperTexture !== "off";

  return (
    <>
      <SettingChoice
        ref={(control) => {
          textureField.ref.current = control;
          if (!hasTexture) strengthField.ref.current = control;
        }}
        label={textureField.label}
        options={TEXTURE_OPTIONS}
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
