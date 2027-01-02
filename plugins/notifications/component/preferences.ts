import { useKeptRecords, type ComponentContext } from "@flame/component-sdk";

const initial = { completionSound: false, systemNotifications: true };

export type Preferences = typeof initial;

/** What the settings write and the announcements follow. */
export function usePreferences({
  component: { installationId },
}: Pick<ComponentContext, "component">) {
  const kept = useKeptRecords(
    `flame.notifications.${installationId}.`,
    (value) => (typeof value === "boolean" ? value : undefined),
  );
  const completionSound = kept.get("completionSound");
  const systemNotifications = kept.get("systemNotifications");
  return {
    preferences: {
      completionSound: completionSound.value ?? initial.completionSound,
      systemNotifications:
        systemNotifications.value ?? initial.systemNotifications,
    },
    issues: [systemNotifications.issue, completionSound.issue],
    choose(name: keyof Preferences, value: boolean) {
      kept.update(name, () => value);
    },
  };
}
