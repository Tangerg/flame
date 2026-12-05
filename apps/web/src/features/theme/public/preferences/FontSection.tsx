import { useMemo } from "react";
import { useTheme } from "@/features/theme/public/theme";
import * as stylex from "@stylexjs/stylex";
import { DropdownMenu } from "@/ui/index";
import { SelectTrigger } from "@/ui/index";
import { Switch } from "@flame/ui";
import { Select, vocab } from "@flame/ui";
import { UI_FONT_SIZE_MAX_PX, UI_FONT_SIZE_MIN_PX } from "@flame/ui/typography";
import { useT } from "@/lib/i18n/index";
import { systemFonts } from "@/features/theme/application/preferences/systemFonts";
import { fontStack } from "@/features/theme/kit/fontStack";
import { useAppearance, useAppearanceEdit } from "@/features/theme/public/appearance";
import { FONT_SMOOTHING_FIELD, useSettingsField } from "@/features/settings/public/fieldFocus";
import { SettingRow } from "@/ui/settings/SettingRow";
import { face, type as typeStep } from "@flame/ui/tokens.stylex";
const fsx = stylex.create({
  trigger: { maxWidth: "280px" },
});

const SYSTEM = "";

function FontPicker({
  label,
  mono,
  value,
  onChange,
  defaultLabel,
}: {
  label: string;
  mono: boolean;
  value: string;
  onChange: (v: string) => void;
  defaultLabel: string;
}) {
  const { fonts: availability } = useTheme();
  const fonts = useMemo(() => systemFonts(availability, mono), [availability, mono]);
  const custom = value !== SYSTEM;

  return (
    <DropdownMenu.Root>
      <DropdownMenu.Trigger
        render={
          <SelectTrigger
            label={custom ? value : defaultLabel}
            purpose={label}
            styles={[fsx.trigger, mono ? face.mono : face.text]}
          />
        }
      />
      <DropdownMenu.Content align="start" sideOffset={4}>
        <DropdownMenu.RadioGroup value={value} onValueChange={onChange}>
          {[SYSTEM, ...fonts].map((family) => (
            <DropdownMenu.RadioItem
              key={family || "system"}
              value={family}
              label={family || defaultLabel}
              style={{ fontFamily: fontStack(family, mono ? "mono" : "sans") }}
              layout="pickPlain"
            >
              <span {...stylex.props(vocab.truncate)}>{family || defaultLabel}</span>
              <DropdownMenu.RadioCheck />
            </DropdownMenu.RadioItem>
          ))}
        </DropdownMenu.RadioGroup>
      </DropdownMenu.Content>
    </DropdownMenu.Root>
  );
}

const CODE_SIZE_VALUES = [11, 12, 13, 14, 15, 16];

const SIZE_VALUES = Array.from(
  { length: UI_FONT_SIZE_MAX_PX - UI_FONT_SIZE_MIN_PX + 1 },
  (_, index) => UI_FONT_SIZE_MIN_PX + index,
);

const SIZE_RESET = "default";

export function FontSection() {
  const t = useT();
  const uiFont = useAppearance((s) => s.uiFont);
  const codeFont = useAppearance((s) => s.codeFont);
  const fontSize = useAppearance((s) => s.fontSize);
  const codeFontSize = useAppearance((s) => s.codeFontSize);
  const fontSmoothing = useAppearance((s) => s.fontSmoothing);
  const smoothingField = useSettingsField(FONT_SMOOTHING_FIELD);
  const { setUiFont, setCodeFont, setFontSize, setCodeFontSize, setFontSmoothing } =
    useAppearanceEdit();

  const codeSizeOptions = [
    { value: SIZE_RESET, label: t("settings.font.followUi") },
    ...CODE_SIZE_VALUES.map((px) => ({ value: String(px), label: String(px) })),
  ];
  const sizeOptions = [
    { value: SIZE_RESET, label: t("settings.font.default") },
    ...SIZE_VALUES.map((px) => ({ value: String(px), label: String(px) })),
  ];

  return (
    <>
      <SettingRow label={t("settings.font.ui")}>
        <FontPicker
          label={t("settings.font.ui")}
          mono={false}
          value={uiFont}
          onChange={setUiFont}
          defaultLabel={t("settings.font.defaultUi")}
        />
      </SettingRow>
      <SettingRow
        label={t("settings.font.code")}
        sub={
          <code {...stylex.props(face.mono, typeStep.code)}>
            {'total("'}<span lang="zh-Hans">合计</span>{'", 120.50);'}
          </code>
        }
      >
        <FontPicker
          label={t("settings.font.code")}
          mono={true}
          value={codeFont}
          onChange={setCodeFont}
          defaultLabel={t("settings.font.defaultMono")}
        />
      </SettingRow>
      <SettingRow label={t("settings.font.size")}>
        <Select
          value={fontSize === null ? SIZE_RESET : String(fontSize)}
          options={sizeOptions}
          onValueChange={(v) => setFontSize(v === SIZE_RESET ? null : Number(v))}
          label={t("settings.font.size")}
        />
      </SettingRow>
      <SettingRow label={t("settings.font.codeSize")}>
        <Select
          value={codeFontSize === null ? SIZE_RESET : String(codeFontSize)}
          options={codeSizeOptions}
          onValueChange={(v) => setCodeFontSize(v === SIZE_RESET ? null : Number(v))}
          label={t("settings.font.codeSize")}
        />
      </SettingRow>
      <SettingRow label={smoothingField.label}>
        <Switch
          checked={fontSmoothing}
          onCheckedChange={setFontSmoothing}
          ariaLabel={smoothingField.label}
          ref={smoothingField.ref}
        />
      </SettingRow>
    </>
  );
}
