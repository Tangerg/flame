import { SettingChoice } from "@flame/ui";
import { type MessageKey, useT } from "@/lib/i18n/index";
import { useAppearance, useAppearanceEdit } from "@/features/theme/public/appearance";
import { APPEARANCE_FIELDS, useSettingsField } from "@/features/settings/public/fieldFocus";
import {
  DENSITY_OPTIONS,
  LAYOUT_OPTIONS,
  MOTION_OPTIONS,
  RADIUS_OPTIONS,
} from "./shapeMotionOptions";

export function ShapeMotionSection() {
  const t = useT();
  function localize<Value extends string | number>({
    value,
    label,
  }: {
    value: Value;
    label: MessageKey;
  }) {
    return { value, label: t(label) };
  }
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
      <SettingChoice
        segmented
        {...layoutField}
        options={LAYOUT_OPTIONS.map(localize)}
        value={layout}
        onValueChange={setLayout}
      />
      <SettingChoice
        segmented
        {...densityField}
        options={DENSITY_OPTIONS.map(localize)}
        value={density}
        onValueChange={setDensity}
      />
      <SettingChoice
        segmented
        {...cornersField}
        options={RADIUS_OPTIONS.map(localize)}
        value={radiusScale}
        onValueChange={setRadiusScale}
      />
      <SettingChoice
        segmented
        {...motionField}
        options={MOTION_OPTIONS.map(localize)}
        value={motionScale}
        onValueChange={setMotionScale}
      />
    </>
  );
}
