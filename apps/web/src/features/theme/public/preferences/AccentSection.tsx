import { ColorPalette, SettingGroup } from "@flame/ui";
import { useT } from "@/lib/i18n/index";
import { ACCENT } from "@/features/theme/public/extensionPoints";
import { useExtensionPoint } from "@/extensions/selectors/extensions";
import { solidFill } from "@/features/theme/domain/scale";
import { useAppearance, useAppearanceEdit } from "@/features/theme/public/appearance";
import { APPEARANCE_FIELDS, useSettingsField } from "@/features/settings/public/fieldFocus";

export function AccentSection() {
  const t = useT();
  const field = useSettingsField(APPEARANCE_FIELDS.accent);
  const accents = useExtensionPoint(ACCENT);
  const accent = useAppearance((s) => s.accent);
  const { setAccent } = useAppearanceEdit();

  return (
    <SettingGroup label={field.label}>
      <ColorPalette
        label={field.label}
        selectedRef={field.ref}
        hexLabel={t("settings.accent.hex")}
        pickLabel={t("settings.accent.custom")}
        value={accent}
        onValueChange={setAccent}
        options={accents.map((swatch) => ({
          value: swatch.color,
          label: t(swatch.label),
          preview: solidFill(swatch.color),
        }))}
      />
    </SettingGroup>
  );
}
