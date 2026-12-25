import { type Ref, useMemo } from "react";
import * as stylex from "@stylexjs/stylex";
import { Select, type SelectOption, SettingField, SettingGroup, Switch } from "@flame/ui";
import {
  UI_FONT_SIZE_DEFAULT_PX,
  UI_FONT_SIZE_MAX_PX,
  UI_FONT_SIZE_MIN_PX,
} from "@flame/ui/typography";
import { useT } from "@/lib/i18n/index";
import { systemFonts } from "@/features/theme/application/preferences/systemFonts";
import { DEFAULT_CODE_FONT } from "@/features/theme/kit/appearance";
import { fontStack } from "@/features/theme/kit/fontStack";
import { uiTypeLadder } from "@/features/theme/kit/typeLadder";
import { useAppearance, useAppearanceEdit } from "@/features/theme/public/appearance";
import { useTheme } from "@/features/theme/public/theme";
import { APPEARANCE_FIELDS, useSettingsField } from "@/features/settings/public/fieldFocus";
import { space } from "@flame/ui/tokens.stylex";

const styles = stylex.create({
  font: { flex: "1 1 10rem", minWidth: 0 },
  size: { flex: "0 0 auto", width: `calc(${space.s6} * 4)` },
});

// The preference keeps an empty name for the default, which a choice cannot be.
const DEFAULT_FONT = "default";

function FontPicker({
  label,
  kind,
  value,
  onChange,
  ref,
}: {
  label: string;
  kind: "sans" | "mono";
  value: string;
  onChange(font: string): void;
  ref: Ref<HTMLButtonElement>;
}) {
  const t = useT();
  const { fonts: availability } = useTheme();
  const fonts = useMemo(() => systemFonts(availability, kind === "mono"), [availability, kind]);
  return (
    <Select
      ref={ref}
      aria-label={label}
      value={value || DEFAULT_FONT}
      onValueChange={(font) => onChange(font === DEFAULT_FONT ? "" : font)}
      options={[
        {
          value: DEFAULT_FONT,
          label: kind === "mono" ? DEFAULT_CODE_FONT : t("settings.font.system"),
          detail: t("settings.font.default"),
          fontFamily: fontStack("", kind),
        },
        ...fonts.map((family) => ({
          value: family,
          label: family,
          fontFamily: fontStack(family, kind),
        })),
      ]}
      search={{ label: t("settings.font.search"), empty: t("settings.font.search.none") }}
      {...stylex.props(styles.font)}
    />
  );
}

const SIZES = Array.from(
  { length: UI_FONT_SIZE_MAX_PX - UI_FONT_SIZE_MIN_PX + 1 },
  (_, index) => UI_FONT_SIZE_MIN_PX + index,
);

const CODE_SIZES = [11, 12, 13, 14, 15, 16];

const FOLLOW = "follow";

function SizePicker({
  value,
  options,
  onChange,
  label,
  ref,
}: {
  value: number | null;
  options: readonly SelectOption<number | typeof FOLLOW>[];
  onChange(size: number | null): void;
  label: string;
  ref: Ref<HTMLButtonElement>;
}) {
  return (
    <Select
      ref={ref}
      aria-label={label}
      value={value ?? FOLLOW}
      onValueChange={(next) => onChange(next === FOLLOW ? null : next)}
      options={options}
      {...stylex.props(styles.size)}
    />
  );
}

export function FontSection() {
  const t = useT();
  const uiFontField = useSettingsField<HTMLButtonElement>(APPEARANCE_FIELDS.interfaceFont);
  const codeFontField = useSettingsField<HTMLButtonElement>(APPEARANCE_FIELDS.codeFont);
  const fontSizeField = useSettingsField<HTMLButtonElement>(APPEARANCE_FIELDS.interfaceSize);
  const codeSizeField = useSettingsField<HTMLButtonElement>(APPEARANCE_FIELDS.codeSize);
  const smoothingField = useSettingsField(APPEARANCE_FIELDS.fontSmoothing);
  const uiFont = useAppearance((s) => s.uiFont);
  const codeFont = useAppearance((s) => s.codeFont);
  const fontSize = useAppearance((s) => s.fontSize);
  const codeFontSize = useAppearance((s) => s.codeFontSize);
  const fontSmoothing = useAppearance((s) => s.fontSmoothing);
  const { setUiFont, setCodeFont, setFontSize, setCodeFontSize, setFontSmoothing } =
    useAppearanceEdit();

  const pixels = (size: number) => t("settings.font.sizeValue", { size });

  return (
    <>
      <SettingGroup label={uiFontField.label}>
        <FontPicker {...uiFontField} kind="sans" value={uiFont} onChange={setUiFont} />
        <SizePicker
          {...fontSizeField}
          value={fontSize === UI_FONT_SIZE_DEFAULT_PX ? null : fontSize}
          options={SIZES.map((size) =>
            size === UI_FONT_SIZE_DEFAULT_PX
              ? { value: FOLLOW, label: pixels(size), detail: t("settings.font.default") }
              : { value: size, label: pixels(size) },
          )}
          onChange={setFontSize}
        />
      </SettingGroup>
      <SettingGroup label={codeFontField.label}>
        <FontPicker {...codeFontField} kind="mono" value={codeFont} onChange={setCodeFont} />
        <SizePicker
          {...codeSizeField}
          value={codeFontSize}
          options={[
            {
              value: FOLLOW,
              label: pixels(uiTypeLadder(fontSize).code),
              detail: t("settings.font.followsInterface"),
            },
            ...CODE_SIZES.map((size) => ({ value: size, label: pixels(size) })),
          ]}
          onChange={setCodeFontSize}
        />
      </SettingGroup>
      <SettingField label={smoothingField.label}>
        <Switch
          ref={smoothingField.ref}
          checked={fontSmoothing}
          onCheckedChange={setFontSmoothing}
        />
      </SettingField>
    </>
  );
}
