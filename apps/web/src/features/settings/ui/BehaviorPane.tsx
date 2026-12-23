import * as stylex from "@stylexjs/stylex";
import { Switch } from "@flame/ui";
import { BEHAVIOR_FIELDS, useSettingsField } from "@/features/settings/public/fieldFocus";
import {
  STREAM_REVEALS,
  useAppearance,
  useAppearanceEdit,
} from "@/features/theme/public/appearance";
import { SettingsGroup } from "@/ui/settings/SettingsGroup";
import { SettingChoice } from "@/ui/settings/SettingChoice";
import { SettingRow } from "@/ui/settings/SettingRow";
import { settingStyles } from "@/ui/settings/settingStyles";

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
    <SettingsGroup className={stylex.props(settingStyles.alignedRows).className}>
      <SettingRow label={activitySteps.label}>
        <Switch
          checked={showActivitySteps}
          onCheckedChange={setShowActivitySteps}
          ref={activitySteps.ref}
        >
          <Switch.Content aria-label={activitySteps.label}>
            <Switch.Control>
              <Switch.Thumb />
            </Switch.Control>
          </Switch.Content>
        </Switch>
      </SettingRow>
      <SettingChoice
        ref={streaming.ref}
        label={streaming.label}
        options={STREAM_REVEAL_OPTIONS}
        value={streamReveal}
        onValueChange={setStreamReveal}
      />
    </SettingsGroup>
  );
}
