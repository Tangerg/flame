import { PanelSection, SettingField, Switch } from "@flame/ui";
import { BEHAVIOR_FIELDS, useSettingsField } from "@/features/settings/public/fieldFocus";
import {
  STREAM_REVEALS,
  useAppearance,
  useAppearanceEdit,
} from "@/features/theme/public/appearance";
import { SettingChoice } from "@/ui/settings/SettingChoice";

const STREAM_REVEAL_OPTIONS = STREAM_REVEALS.map((mode) => ({
  value: mode,
  label: `settings.streamReveal.${mode}` as const,
}));

export function BehaviorPane() {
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
        ref={streaming.ref}
        label={streaming.label}
        options={STREAM_REVEAL_OPTIONS}
        value={streamReveal}
        onValueChange={setStreamReveal}
      />
    </PanelSection>
  );
}
