import {
  useEffect,
  useEffectEvent,
  useLayoutEffect,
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
  subscribePreferences,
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

type Operation = keyof Preferences | "permission" | "preview";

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
  const [preferences, setPreferences] =
    useState<ReturnType<typeof loadPreferences>>();
  const [failures, setFailures] = useState<
    Partial<Record<Operation, { cause: unknown }>>
  >({});
  const [playing, setPlaying] = useState(false);
  const signal = context.signal;

  function report(operation: Operation, failure?: { cause: unknown }) {
    if (signal.aborted) return;
    setFailures((current) =>
      current[operation] === failure
        ? current
        : { ...current, [operation]: failure },
    );
  }

  function errors(...operations: Operation[]) {
    return operations
      .flatMap((operation) => {
        const failure = failures[operation];
        if (!failure) return [];
        const title = t(
          operation === "preview"
            ? "settings.previewFailed"
            : operation === "permission"
              ? "settings.permissionFailed"
              : "settings.failed",
        );
        return [title, failureText(failure.cause, t, "")];
      })
      .filter(Boolean)
      .join(" ");
  }

  useLayoutEffect(() => {
    const refresh = () => setPreferences(loadPreferences());
    refresh();
    return subscribePreferences(refresh);
  }, []);

  useEffect(() => {
    const refresh = async () => {
      try {
        await channel.refreshAuthorization();
        report("permission");
      } catch (cause) {
        report("permission", { cause });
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
      setPreferences(loadPreferences());
      report(name);
    } catch (cause) {
      report(name, { cause });
    }
  }

  async function updateSystemNotifications(value: boolean) {
    if (value && authorization !== "granted") {
      report("permission");
      try {
        if ((await channel.requestAuthorization()) !== "granted") return;
      } catch (cause) {
        report("permission", { cause });
        return;
      }
    }
    change("systemNotifications", value);
  }

  async function preview() {
    if (playing || signal.aborted) return;
    setPlaying(true);
    report("preview");
    try {
      await context.track(playCompletionChime);
    } catch (cause) {
      report("preview", { cause });
    } finally {
      if (!signal.aborted) setPlaying(false);
    }
  }

  if (!preferences) return null;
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
      <SettingField
        label={t("settings.notifications")}
        error={errors("systemNotifications", "permission")}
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
      <SettingGroup
        label={t("settings.completionSound")}
        error={errors("completionSound", "preview")}
      >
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
