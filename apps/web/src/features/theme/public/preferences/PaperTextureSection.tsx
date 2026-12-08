import * as stylex from "@stylexjs/stylex";
import { Slider, ToggleButtonGroup, ToggleButton } from "@flame/ui";
import { useT } from "@/lib/i18n/index";
import {
  PAPER_TEXTURES,
  useAppearance,
  useAppearanceEdit,
} from "@/features/theme/public/appearance";
import { SettingRow } from "@/ui/settings/SettingRow";
import { APPEARANCE_FIELDS, useSettingsField } from "@/features/settings/public/fieldFocus";
import { type as typeStep } from "@flame/ui/tokens.stylex";
import { settingStyles as ss } from "@/ui/settings/settingStyles";

const TEXTURE_OPTIONS = PAPER_TEXTURES.map((texture) => ({
  value: texture,
  label: `settings.paperTexture.${texture}` as const,
}));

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
      <SettingRow label={textureField.label}>
        <ToggleButtonGroup
          isDetached
          className={stylex.props(ss.segmented).className}
          aria-label={textureField.label}
          disallowEmptySelection
          value={[paperTexture]}
          onValueChange={([next]) => next !== undefined && setPaperTexture(next)}
        >
          {TEXTURE_OPTIONS.map((option) => (
            <ToggleButton
              key={option.value}
              ref={
                option.value === paperTexture
                  ? (control) => {
                      textureField.ref.current = control;
                      if (!hasTexture) strengthField.ref.current = control;
                    }
                  : undefined
              }
              value={option.value}
            >
              {t(option.label)}
            </ToggleButton>
          ))}
        </ToggleButtonGroup>
      </SettingRow>
      {hasTexture && (
        <SettingRow label={strengthField.label}>
          <div {...stylex.props(ss.range)}>
            <Slider
              value={strength}
              min={1}
              max={5}
              step={1}
              onValueChange={setPaperTextureStrength}
            >
              <Slider.Track>
                <Slider.Fill />
                <Slider.Thumb
                  aria-label={strengthField.label}
                  inputRef={(input) => {
                    strengthField.ref.current = input;
                  }}
                />
              </Slider.Track>
            </Slider>
            <span {...stylex.props(ss.readout, typeStep.uiMd)}>{strength}</span>
          </div>
        </SettingRow>
      )}
    </>
  );
}
