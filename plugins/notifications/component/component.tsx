import {
  useCallback,
  useEffect,
  useEffectEvent,
  useId,
  useState,
  useSyncExternalStore,
} from "react";
import {
  failureText,
  type PluginComponentProps,
  useTranslator,
} from "@flame/component-sdk";
import {
  ListRow,
  PanelSection,
  RecordBody,
  RecordGroup,
  RecordHeading,
  Switch,
} from "@flame/ui";
import { catalogs } from "./catalogs";
import { announceSettlement } from "./policy";
import {
  readPreferences,
  writePreference,
  type Preferences,
} from "./preferences";

export function CompletionNotifications({
  context,
  locale,
}: PluginComponentProps) {
  const announce = useEffectEvent(
    (
      settlement: Parameters<typeof announceSettlement>[1],
      signal: AbortSignal,
    ) => announceSettlement(context, settlement, locale, signal),
  );
  const subscribe = context.subscribeRootRunSettlements;
  useEffect(() => subscribe(announce), [subscribe]);
  return null;
}

export function NotificationSettings({
  context,
  locale,
}: PluginComponentProps) {
  const t = useTranslator(catalogs, locale);
  const channel = context.notifications;
  const authorization = useSyncExternalStore(
    channel.subscribe,
    channel.authorization,
  );
  const [preferences, setPreferences] = useState(readPreferences);
  const [error, setError] = useState<unknown>();
  const permissionHintId = useId();
  const failed = useCallback(
    (failure: unknown) => {
      if (!context.signal.aborted) setError(failure);
    },
    [context.signal],
  );
  useEffect(() => {
    const refreshAuthorization = () => {
      void channel.refreshAuthorization().catch(failed);
    };
    refreshAuthorization();
    window.addEventListener("focus", refreshAuthorization);
    return () => window.removeEventListener("focus", refreshAuthorization);
  }, [channel, failed]);
  const change = (name: keyof Preferences, value: boolean) => {
    try {
      context.signal.throwIfAborted();
      writePreference(name, value);
      setPreferences((current) => ({ ...current, [name]: value }));
      setError(undefined);
    } catch (failure) {
      failed(failure);
    }
  };
  const updateSystemNotifications = async (value: boolean) => {
    if (!value || authorization === "granted") {
      change("systemNotifications", value);
      return;
    }
    setError(undefined);
    try {
      if ((await channel.requestAuthorization()) === "granted") {
        change("systemNotifications", true);
      }
    } catch (failure) {
      failed(failure);
    }
  };
  const blocked = authorization === "denied" || authorization === "unsupported";
  const permissionHint =
    authorization === "granted"
      ? undefined
      : t(`settings.notifications.authorization.${authorization}`);
  return (
    <>
      {error !== undefined && (
        <div role="alert">
          <RecordBody>{failureText(error, t, t("settings.failed"))}</RecordBody>
        </div>
      )}
      <PanelSection title={t("settings.background")}>
        <RecordGroup variant="list">
          <ListRow data-focus-unit="">
            <RecordHeading
              title={t("settings.notifications")}
              description={
                permissionHint && (
                  <span id={permissionHintId}>{permissionHint}</span>
                )
              }
              actions={
                <Switch
                  aria-label={t("settings.notifications")}
                  aria-describedby={
                    permissionHint ? permissionHintId : undefined
                  }
                  disabled={blocked}
                  checked={
                    authorization === "granted" &&
                    preferences.systemNotifications
                  }
                  onCheckedChange={updateSystemNotifications}
                />
              }
            />
          </ListRow>
          <ListRow data-focus-unit="">
            <RecordHeading
              title={t("settings.completionSound")}
              actions={
                <Switch
                  aria-label={t("settings.completionSound")}
                  checked={preferences.completionSound}
                  onCheckedChange={(value) => change("completionSound", value)}
                />
              }
            />
          </ListRow>
        </RecordGroup>
      </PanelSection>
    </>
  );
}
