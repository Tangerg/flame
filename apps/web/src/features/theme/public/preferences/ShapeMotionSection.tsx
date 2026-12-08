import { APP_LAYOUTS, UI_DENSITY_MODES } from "@/features/theme/public/appearance";
import * as stylex from "@stylexjs/stylex";
import { ToggleButtonGroup, ToggleButton } from "@flame/ui";
import { useT, type MessageKey } from "@/lib/i18n/index";
import { useAppearance, useAppearanceEdit } from "@/features/theme/public/appearance";
import { APPEARANCE_FIELDS, useSettingsField } from "@/features/settings/public/fieldFocus";
import { SettingRow } from "@/ui/settings/SettingRow";
import { settingStyles as ss } from "@/ui/settings/settingStyles";
const LAYOUT_OPTIONS = APP_LAYOUTS.map((layout) => ({
  value: layout,
  label: `settings.layout.${layout}` as const,
}));

const DENSITY_OPTIONS = UI_DENSITY_MODES.map((mode) => ({
  value: mode,
  label: `settings.density.${mode}` as const,
}));

const RADIUS_OPTIONS: { value: number; label: MessageKey }[] = [
  { value: 0.6, label: "shape.opt.sharp" },
  { value: 1, label: "shape.radius.default" },
  { value: 1.4, label: "shape.opt.soft" },
];

const MOTION_OPTIONS: { value: number; label: MessageKey }[] = [
  { value: 0, label: "shape.opt.off" },
  { value: 0.6, label: "shape.opt.fast" },
  { value: 1, label: "shape.motion.default" },
  { value: 1.5, label: "shape.opt.slow" },
];

export function ShapeMotionSection() {
  const t = useT();
  const layoutField = useSettingsField<HTMLButtonElement>(APPEARANCE_FIELDS.layout);
  const densityField = useSettingsField<HTMLButtonElement>(APPEARANCE_FIELDS.density);
  const cornersField = useSettingsField<HTMLButtonElement>(APPEARANCE_FIELDS.corners);
  const motionField = useSettingsField<HTMLButtonElement>(APPEARANCE_FIELDS.motion);
  const layout = useAppearance((s) => s.layout);
  const density = useAppearance((s) => s.density);
  const radiusScale = useAppearance((s) => s.radiusScale);
  const motionScale = useAppearance((s) => s.motionScale);
  const { setLayout, setDensity, setRadiusScale, setMotionScale } = useAppearanceEdit();

  return (
    <>
      <SettingRow label={layoutField.label}>
        <ToggleButtonGroup
          isDetached
          className={stylex.props(ss.segmented).className}
          aria-label={layoutField.label}
          disallowEmptySelection
          value={[layout]}
          onValueChange={([next]) => next !== undefined && setLayout(next)}
        >
          {LAYOUT_OPTIONS.map((option) => (
            <ToggleButton
              key={option.value}
              ref={option.value === layout ? layoutField.ref : undefined}
              value={option.value}
            >
              {t(option.label)}
            </ToggleButton>
          ))}
        </ToggleButtonGroup>
      </SettingRow>
      <SettingRow label={densityField.label}>
        <ToggleButtonGroup
          isDetached
          className={stylex.props(ss.segmented).className}
          aria-label={densityField.label}
          disallowEmptySelection
          value={[density]}
          onValueChange={([next]) => next !== undefined && setDensity(next)}
        >
          {DENSITY_OPTIONS.map((option) => (
            <ToggleButton
              key={option.value}
              ref={option.value === density ? densityField.ref : undefined}
              value={option.value}
            >
              {t(option.label)}
            </ToggleButton>
          ))}
        </ToggleButtonGroup>
      </SettingRow>
      <SettingRow label={cornersField.label}>
        <ToggleButtonGroup
          isDetached
          className={stylex.props(ss.segmented).className}
          aria-label={t("shape.radius.aria")}
          disallowEmptySelection
          value={[String(radiusScale)]}
          onValueChange={([next]) => next !== undefined && setRadiusScale(Number(next))}
        >
          {RADIUS_OPTIONS.map((option) => (
            <ToggleButton
              key={option.value}
              ref={option.value === radiusScale ? cornersField.ref : undefined}
              value={String(option.value)}
            >
              {t(option.label)}
            </ToggleButton>
          ))}
        </ToggleButtonGroup>
      </SettingRow>
      <SettingRow label={motionField.label}>
        <ToggleButtonGroup
          isDetached
          className={stylex.props(ss.segmented).className}
          aria-label={t("shape.motion.aria")}
          disallowEmptySelection
          value={[String(motionScale)]}
          onValueChange={([next]) => next !== undefined && setMotionScale(Number(next))}
        >
          {MOTION_OPTIONS.map((option) => (
            <ToggleButton
              key={option.value}
              ref={option.value === motionScale ? motionField.ref : undefined}
              value={String(option.value)}
            >
              {t(option.label)}
            </ToggleButton>
          ))}
        </ToggleButtonGroup>
      </SettingRow>
    </>
  );
}
