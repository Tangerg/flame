import { APP_LAYOUTS, UI_DENSITY_MODES } from "@/features/theme/public/appearance";
import { Segmented } from "@flame/ui";
import { useT, type MessageKey } from "@/lib/i18n/index";
import { useAppearance, useAppearanceEdit } from "@/features/theme/public/appearance";
import { APPEARANCE_FIELDS, useSettingsField } from "@/features/settings/public/fieldFocus";
import { SettingRow } from "@/ui/settings/SettingRow";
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
  const layoutField = useSettingsField(APPEARANCE_FIELDS.layout);
  const densityField = useSettingsField(APPEARANCE_FIELDS.density);
  const cornersField = useSettingsField(APPEARANCE_FIELDS.corners);
  const motionField = useSettingsField(APPEARANCE_FIELDS.motion);
  const layout = useAppearance((s) => s.layout);
  const density = useAppearance((s) => s.density);
  const radiusScale = useAppearance((s) => s.radiusScale);
  const motionScale = useAppearance((s) => s.motionScale);
  const { setLayout, setDensity, setRadiusScale, setMotionScale } = useAppearanceEdit();

  return (
    <>
      <SettingRow label={layoutField.label}>
        <Segmented
          selectedRef={layoutField.ref}
          value={layout}
          options={LAYOUT_OPTIONS.map((o) => ({ ...o, label: t(o.label) }))}
          onChange={setLayout}
          ariaLabel={layoutField.label}
        />
      </SettingRow>
      <SettingRow label={densityField.label}>
        <Segmented
          selectedRef={densityField.ref}
          value={density}
          options={DENSITY_OPTIONS.map((o) => ({ ...o, label: t(o.label) }))}
          onChange={setDensity}
          ariaLabel={densityField.label}
        />
      </SettingRow>
      <SettingRow label={cornersField.label}>
        <Segmented
          selectedRef={cornersField.ref}
          value={radiusScale}
          options={RADIUS_OPTIONS.map((o) => ({ ...o, label: t(o.label) }))}
          onChange={setRadiusScale}
          ariaLabel={t("shape.radius.aria")}
        />
      </SettingRow>
      <SettingRow label={motionField.label}>
        <Segmented
          selectedRef={motionField.ref}
          value={motionScale}
          options={MOTION_OPTIONS.map((o) => ({ ...o, label: t(o.label) }))}
          onChange={setMotionScale}
          ariaLabel={t("shape.motion.aria")}
        />
      </SettingRow>
    </>
  );
}
