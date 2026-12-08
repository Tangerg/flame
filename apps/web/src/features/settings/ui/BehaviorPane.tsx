import * as stylex from "@stylexjs/stylex";
import { Switch, ToggleButton, ToggleButtonGroup } from "@flame/ui";
import { BEHAVIOR_FIELDS, useSettingsField } from "@/features/settings/public/fieldFocus";
import {
  STREAM_REVEALS,
  useAppearance,
  useAppearanceEdit,
} from "@/features/theme/public/appearance";
import { useT } from "@/lib/i18n/index";
import { SettingsGroup } from "@/ui/settings/SettingsGroup";
import { SettingRow } from "@/ui/settings/SettingRow";
import { settingStyles } from "@/ui/settings/settingStyles";

export function BehaviorPane() {
  const t = useT();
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
      <SettingRow label={streaming.label}>
        <ToggleButtonGroup
          isDetached
          className={stylex.props(settingStyles.segmented).className}
          aria-label={streaming.label}
          disallowEmptySelection
          value={[streamReveal]}
          onValueChange={([next]) => {
            const mode = STREAM_REVEALS.find((option) => option === next);
            if (mode !== undefined) setStreamReveal(mode);
          }}
        >
          {STREAM_REVEALS.map((mode) => (
            <ToggleButton
              key={mode}
              value={mode}
              ref={mode === streamReveal ? streaming.ref : undefined}
            >
              {t(`settings.streamReveal.${mode}`)}
            </ToggleButton>
          ))}
        </ToggleButtonGroup>
      </SettingRow>
    </SettingsGroup>
  );
}
