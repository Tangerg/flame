import { type Ref, useMemo } from "react";
import { useTheme } from "@/features/theme/public/theme";
import * as stylex from "@stylexjs/stylex";
import { SelectTrigger } from "@/ui/index";
import { Switch, ListBox, Dropdown } from "@flame/ui";
import { Select, vocab } from "@flame/ui";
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
import { APPEARANCE_FIELDS, useSettingsField } from "@/features/settings/public/fieldFocus";
import { SettingRow } from "@/ui/settings/SettingRow";
import { settingStyles } from "@/ui/settings/settingStyles";
import { color, space, type as typeStep } from "@flame/ui/tokens.stylex";
const fsx = stylex.create({
  pairedRows: {
    display: "contents",
    "--setting-row-control-align": "stretch",
  },
  trigger: {
    width: "var(--select-min-width)",
    minWidth: "min(100%, var(--select-min-width))",
    maxWidth: "100%",
  },
  sizeField: {
    display: "grid",
    gridTemplateColumns: "auto minmax(0, 1fr)",
    alignItems: "center",
    gap: space.s1,
    minInlineSize: 0,
  },
  sizeTrigger: { minWidth: "7rem" },
  sizeLabel: { color: color.muted },
  defaultOption: {
    display: "flex",
    minInlineSize: 0,
    flexWrap: "wrap",
    alignItems: "baseline",
    columnGap: space.s2,
  },
  defaultStatus: { color: color.muted },
});

const DEFAULT_FONT = "";

function FontPicker({
  label,
  mono,
  value,
  onChange,
  ref,
}: {
  label: string;
  mono: boolean;
  value: string;
  onChange: (v: string) => void;
  ref?: Ref<HTMLButtonElement>;
}) {
  const t = useT();
  const { fonts: availability } = useTheme();
  const fonts = useMemo(() => systemFonts(availability, mono), [availability, mono]);
  const fontKind = mono ? "mono" : "sans";
  const defaultName = mono ? DEFAULT_CODE_FONT : t("settings.font.system");
  const defaultStatus = t("settings.font.default");

  return (
    <Dropdown>
      <SelectTrigger
        ref={ref}
        label={value || defaultName}
        purpose={label}
        detail={value ? undefined : defaultStatus}
        styles={fsx.trigger}
      />
      <Dropdown.Popover placement="bottom start">
        <Dropdown.Menu>
          <Dropdown.Section
            selectionMode="single"
            selectedKeys={[value]}
            onSelectionChange={([key]) => key !== undefined && onChange(key)}
          >
            <Dropdown.Item id={DEFAULT_FONT} textValue={`${defaultName}, ${defaultStatus}`}>
              <span {...stylex.props(fsx.defaultOption)}>
                <span
                  {...stylex.props(vocab.min, vocab.wrapText)}
                  style={{ fontFamily: fontStack(DEFAULT_FONT, fontKind) }}
                >
                  {defaultName}
                </span>
                <span {...stylex.props(fsx.defaultStatus, typeStep.uiXs, vocab.wrapText)}>
                  {defaultStatus}
                </span>
              </span>
              <Dropdown.ItemIndicator />
            </Dropdown.Item>
            {fonts.map((family) => (
              <Dropdown.Item
                id={family}
                textValue={family}
                key={family}
                style={{ fontFamily: fontStack(family, fontKind) }}
              >
                <span {...stylex.props(vocab.min, vocab.wrapText)}>{family}</span>
                <Dropdown.ItemIndicator />
              </Dropdown.Item>
            ))}
          </Dropdown.Section>
        </Dropdown.Menu>
      </Dropdown.Popover>
    </Dropdown>
  );
}

const CODE_SIZE_VALUES = [11, 12, 13, 14, 15, 16];

const SIZE_VALUES = Array.from(
  { length: UI_FONT_SIZE_MAX_PX - UI_FONT_SIZE_MIN_PX + 1 },
  (_, index) => UI_FONT_SIZE_MIN_PX + index,
);

const SIZE_RESET = "default";

interface FontSizeOption {
  value: string;
  label: string;
  detail?: string;
}

function FontSizePicker({
  value,
  options,
  onChange,
  label,
  ref,
}: {
  value: number | null;
  options: readonly FontSizeOption[];
  onChange(value: number | null): void;
  label: string;
  ref: Ref<HTMLButtonElement>;
}) {
  const t = useT();
  return (
    <div {...stylex.props(fsx.sizeField)}>
      <span aria-hidden="true" {...stylex.props(fsx.sizeLabel, typeStep.uiSm)}>
        {t("settings.font.sizeShort")}
      </span>
      <Select
        variant="secondary"
        value={value === null ? SIZE_RESET : String(value)}
        onValueChange={(next) =>
          next !== null && onChange(next === SIZE_RESET ? null : Number(next))
        }
        items={options}
      >
        <Select.Trigger aria-label={label} ref={ref} {...stylex.props(fsx.sizeTrigger)}>
          <Select.Value />
          <Select.Indicator />
        </Select.Trigger>
        <Select.Popover>
          <ListBox>
            {options.map((option) => (
              <ListBox.Item key={option.value} id={option.value} textValue={option.label}>
                <span {...stylex.props(fsx.defaultOption)}>
                  <span>{option.label}</span>
                  {option.detail && (
                    <span {...stylex.props(fsx.defaultStatus, typeStep.uiXs)}>{option.detail}</span>
                  )}
                </span>
                <ListBox.ItemIndicator />
              </ListBox.Item>
            ))}
          </ListBox>
        </Select.Popover>
      </Select>
    </div>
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

  const codeSizeOptions = [
    {
      value: SIZE_RESET,
      label: t("settings.font.followsInterface"),
      detail: t("settings.font.sizeValue", { size: uiTypeLadder(fontSize).code }),
    },
    ...CODE_SIZE_VALUES.map((size) => ({
      value: String(size),
      label: t("settings.font.sizeValue", { size }),
    })),
  ];
  const sizeOptions = [
    {
      value: SIZE_RESET,
      label: t("settings.font.default"),
      detail: t("settings.font.sizeValue", { size: UI_FONT_SIZE_DEFAULT_PX }),
    },
    ...SIZE_VALUES.map((size) => ({
      value: String(size),
      label: t("settings.font.sizeValue", { size }),
    })),
  ];

  return (
    <>
      <div {...stylex.props(fsx.pairedRows)}>
        <SettingRow label={uiFontField.label}>
          <div {...stylex.props(settingStyles.lineWrap)}>
            <FontPicker
              ref={uiFontField.ref}
              label={uiFontField.label}
              mono={false}
              value={uiFont}
              onChange={setUiFont}
            />
            <FontSizePicker
              {...fontSizeField}
              value={fontSize}
              options={sizeOptions}
              onChange={setFontSize}
            />
          </div>
        </SettingRow>
        <SettingRow label={codeFontField.label}>
          <div {...stylex.props(settingStyles.lineWrap)}>
            <FontPicker
              ref={codeFontField.ref}
              label={codeFontField.label}
              mono={true}
              value={codeFont}
              onChange={setCodeFont}
            />
            <FontSizePicker
              {...codeSizeField}
              value={codeFontSize}
              options={codeSizeOptions}
              onChange={setCodeFontSize}
            />
          </div>
        </SettingRow>
      </div>
      <SettingRow label={smoothingField.label}>
        <Switch checked={fontSmoothing} onCheckedChange={setFontSmoothing} ref={smoothingField.ref}>
          <Switch.Content aria-label={smoothingField.label}>
            <Switch.Control>
              <Switch.Thumb />
            </Switch.Control>
          </Switch.Content>
        </Switch>
      </SettingRow>
    </>
  );
}
