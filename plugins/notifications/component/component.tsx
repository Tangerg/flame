import {
  useEffect,
  useEffectEvent,
  useState,
  useSyncExternalStore,
} from "react";
import {
  failureText,
  type PluginComponentProps,
  useTranslator,
} from "@flame/component-sdk";
import {
  Button,
  Icon,
  Notice,
  PanelSection,
  SettingField,
  SettingGroup,
  Switch,
} from "@flame/ui";
import { Play } from "@flame/icons/react";
import { catalogs } from "./catalogs";
import { playCompletionChime } from "./chime";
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

function loadPreferences() {
  try {
    return { value: readPreferences() };
  } catch (error) {
    return { error };
  }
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
  const [preferences, setPreferences] = useState(loadPreferences);
  const [error, setError] = useState<{
    source: "permission" | "save" | "preview";
    cause: unknown;
  }>();
  const [playing, setPlaying] = useState(false);
  const signal = context.signal;
  useEffect(() => {
    const refresh = async () => {
      try {
        await channel.refreshAuthorization();
        if (!signal.aborted)
          setError((current) =>
            current?.source === "permission" ? undefined : current,
          );
      } catch (cause) {
        if (!signal.aborted) setError({ source: "permission", cause });
      }
    };
    void refresh();
    window.addEventListener("focus", refresh);
    return () => window.removeEventListener("focus", refresh);
  }, [channel, signal]);

  function change(name: keyof Preferences, value: boolean) {
    if (signal.aborted) return;
    try {
      writePreference(name, value);
      setPreferences((current) =>
        current.value
          ? { value: { ...current.value, [name]: value } }
          : current,
      );
      setError((current) => (current?.source === "save" ? undefined : current));
    } catch (cause) {
      setError({ source: "save", cause });
    }
  }

  async function updateSystemNotifications(value: boolean) {
    if (value && authorization !== "granted") {
      setError(undefined);
      try {
        if ((await channel.requestAuthorization()) !== "granted") return;
      } catch (cause) {
        if (!signal.aborted) setError({ source: "permission", cause });
        return;
      }
    }
    change("systemNotifications", value);
  }

  async function preview() {
    if (playing || signal.aborted) return;
    setPlaying(true);
    setError((current) =>
      current?.source === "preview" ? undefined : current,
    );
    try {
      await context.track(playCompletionChime);
    } catch (cause) {
      if (!signal.aborted) setError({ source: "preview", cause });
    } finally {
      if (!signal.aborted) setPlaying(false);
    }
  }

  if (!preferences.value)
    return (
      <Notice
        status="danger"
        title={t("settings.readFailed")}
        action={{
          label: t("common.retry"),
          onClick: () => setPreferences(loadPreferences()),
        }}
      >
        {failureText(preferences.error, t)}
      </Notice>
    );

  const blocked = authorization === "denied" || authorization === "unsupported";
  return (
    <PanelSection title={t("settings.background")}>
      {error && (
        <Notice
          status="danger"
          title={t(
            error.source === "preview"
              ? "settings.previewFailed"
              : error.source === "permission"
                ? "settings.permissionFailed"
                : "settings.failed",
          )}
        >
          {failureText(error.cause, t)}
        </Notice>
      )}
      <SettingField
        label={t("settings.notifications")}
        description={
          authorization === "granted"
            ? undefined
            : t(`settings.notifications.authorization.${authorization}`)
        }
      >
        <Switch
          checked={
            authorization === "granted" && preferences.value.systemNotifications
          }
          disabled={blocked}
          onCheckedChange={updateSystemNotifications}
        />
      </SettingField>
      <SettingGroup label={t("settings.completionSound")}>
        <Switch
          aria-label={t("settings.completionSound")}
          checked={preferences.value.completionSound}
          onCheckedChange={(value) => change("completionSound", value)}
        />
        {typeof AudioContext !== "undefined" && (
          <Button
            size="sm"
            variant="ghost"
            isPending={playing}
            onClick={preview}
          >
            <Icon glyph={Play} />
            {t("settings.preview")}
          </Button>
        )}
      </SettingGroup>
    </PanelSection>
  );
}
