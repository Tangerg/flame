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
  const [error, setError] = useState<string>();
  const [requesting, setRequesting] = useState(false);
  const permissionHintId = useId();
  const failed = useCallback(
    (failure: unknown) => {
      if (!context.signal.aborted)
        setError(failureText(failure, t("settings.failed")));
    },
    [context.signal, t],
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
    if (requesting) return;
    if (!value || authorization === "granted") {
      change("systemNotifications", value);
      return;
    }
    setRequesting(true);
    setError(undefined);
    try {
      if ((await channel.requestAuthorization()) === "granted") {
        change("systemNotifications", true);
      }
    } catch (failure) {
      failed(failure);
    } finally {
      if (!context.signal.aborted) setRequesting(false);
    }
  };
  const blocked = authorization === "denied" || authorization === "unsupported";
  const permissionHint =
    authorization === "granted"
      ? undefined
      : t(`settings.notifications.authorization.${authorization}`);
  return (
    <>
      {error && (
        <div role="alert">
          <RecordBody>{error}</RecordBody>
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
                  checked={
                    authorization === "granted" &&
                    preferences.systemNotifications
                  }
                  disabled={blocked || requesting}
                  onCheckedChange={(value) => {
                    void updateSystemNotifications(value);
                  }}
                >
                  <Switch.Content
                    aria-label={t("settings.notifications")}
                    aria-describedby={
                      permissionHint ? permissionHintId : undefined
                    }
                  >
                    <Switch.Control>
                      <Switch.Thumb />
                    </Switch.Control>
                  </Switch.Content>
                </Switch>
              }
            />
          </ListRow>
          <ListRow data-focus-unit="">
            <RecordHeading
              title={t("settings.completionSound")}
              actions={
                <Switch
                  checked={preferences.completionSound}
                  onCheckedChange={(value) => change("completionSound", value)}
                >
                  <Switch.Content aria-label={t("settings.completionSound")}>
                    <Switch.Control>
                      <Switch.Thumb />
                    </Switch.Control>
                  </Switch.Content>
                </Switch>
              }
            />
          </ListRow>
        </RecordGroup>
      </PanelSection>
    </>
  );
}
