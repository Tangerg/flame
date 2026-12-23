import { useAppearance, useAppearanceEdit } from "@/features/theme/public/appearance";
import { APPEARANCE_FIELDS, useSettingsField } from "@/features/settings/public/fieldFocus";
import { SettingChoice } from "@/ui/settings/SettingChoice";
import {
  DENSITY_OPTIONS,
  LAYOUT_OPTIONS,
  MOTION_OPTIONS,
  RADIUS_OPTIONS,
} from "./shapeMotionOptions";

export function ShapeMotionSection() {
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
        ref={layoutField.ref}
        label={layoutField.label}
        options={LAYOUT_OPTIONS}
        value={layout}
        onValueChange={setLayout}
      />
      <SettingChoice
        ref={densityField.ref}
        label={densityField.label}
        options={DENSITY_OPTIONS}
        value={density}
        onValueChange={setDensity}
      />
      <SettingChoice
        ref={cornersField.ref}
        label={cornersField.label}
        options={RADIUS_OPTIONS}
        value={radiusScale}
        onValueChange={setRadiusScale}
      />
      <SettingChoice
        ref={motionField.ref}
        label={motionField.label}
        options={MOTION_OPTIONS}
        value={motionScale}
        onValueChange={setMotionScale}
      />
    </>
  );
}
