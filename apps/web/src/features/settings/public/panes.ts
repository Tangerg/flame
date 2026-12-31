import { useMemo, type ComponentType } from "react";
import { labelText, useLocale, type Label, type MessageKey } from "@/lib/i18n/index";
import { localizedText } from "@flame/component-sdk";
import { defineExtensionPoint } from "@/extensions/contracts";
import { useExtensionPoint } from "@/extensions/selectors/extensions";
import type { IconName } from "@/ui/icons/index";

type SettingsSearchField = MessageKey | { key: MessageKey; keywords: readonly MessageKey[] };

/** The parts of the settings, in their order. */
export const SETTINGS_GROUPS = ["general", "agent", "extensions"] as const;

export interface SettingsPaneSpec {
  id: string;
  intent?: string;
  label: Label;
  localizedTitles?: Readonly<Record<string, string>>;
  icon: IconName;
  group: (typeof SETTINGS_GROUPS)[number];
  order?: number;
  keywords?: readonly Label[];
  searchFields?: readonly SettingsSearchField[];
  component: ComponentType;
}

export const SETTINGS_PANE = defineExtensionPoint<SettingsPaneSpec>({
  id: "flame.settingsPane",
  keying: "single",
});

export function useSettingsPanes(): SettingsPaneSpec[] {
  const entries = useExtensionPoint(SETTINGS_PANE);
  const locale = useLocale();
  return useMemo(
    () =>
      entries.map((entry) =>
        entry.localizedTitles
          ? {
              ...entry,
              label: {
                text: localizedText(labelText(entry.label), entry.localizedTitles, locale),
              },
            }
          : entry,
      ),
    [entries, locale],
  );
}
