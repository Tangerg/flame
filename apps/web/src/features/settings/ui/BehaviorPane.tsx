import { useT } from "@/lib/i18n/index";
import { PanelSection, SettingChoice, SettingField, Switch } from "@flame/ui";
import { BEHAVIOR_FIELDS, useSettingsField } from "@/features/settings/public/fieldFocus";
import {
  STREAM_REVEALS,
  useAppearance,
  useAppearanceEdit,
} from "@/features/theme/public/appearance";

export function BehaviorPane() {
  const t = useT();
  const activitySteps = useSettingsField<HTMLButtonElement>(BEHAVIOR_FIELDS.activitySteps);
  const streaming = useSettingsField<HTMLButtonElement>(BEHAVIOR_FIELDS.streamReveal);
  const showActivitySteps = useAppearance((settings) => settings.showActivitySteps);
  const streamReveal = useAppearance((settings) => settings.streamReveal);
  const { setShowActivitySteps, setStreamReveal } = useAppearanceEdit();

  return (
    <PanelSection>
      <SettingField label={activitySteps.label}>
        <Switch
          ref={activitySteps.ref}
          checked={showActivitySteps}
          onCheckedChange={setShowActivitySteps}
        />
      </SettingField>
      <SettingChoice
        segmented
        {...streaming}
        options={STREAM_REVEALS.map((value) => ({
          value,
          label: t(`settings.streamReveal.${value}`),
        }))}
        value={streamReveal}
        onValueChange={setStreamReveal}
      />
    </PanelSection>
  );
}
