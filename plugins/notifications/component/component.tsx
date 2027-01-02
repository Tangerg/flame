import {
  useEffect,
  useEffectEvent,
  useState,
  useSyncExternalStore,
} from "react";
import {
  failureText,
  KeptStateNotice,
  type PluginComponentProps,
  type RootRunSettlement,
  useTranslator,
} from "@flame/component-sdk";
import { Button, Icon, PanelSection, SettingSwitch } from "@flame/ui";
import { Play } from "@flame/icons/react";
import { catalogs } from "./catalogs";
import { playCompletionChime } from "./chime";
import { announceSettlement } from "./policy";
import { usePreferences } from "./preferences";

export function CompletionNotifications({
  context,
  locale,
}: PluginComponentProps) {
  const { preferences } = usePreferences(context);
  const announce = useEffectEvent(
    (settlement: RootRunSettlement, signal: AbortSignal) =>
      announceSettlement(context, preferences, settlement, locale, signal),
  );
  const subscribe = context.subscribeRootRunSettlements;
  useEffect(() => subscribe(announce), [subscribe]);
  return null;
}

interface Failure {
  cause: unknown;
}

export function NotificationSettings({
  context,
  locale,
}: PluginComponentProps) {
  const t = useTranslator(catalogs, locale);
  const { notifications: channel, signal } = context;
  const authorization = useSyncExternalStore(
    channel.subscribe,
    channel.authorization,
  );
  const { preferences, issues, choose } = usePreferences(context);
  const [unconfirmed, setUnconfirmed] = useState<Failure>();
  const [unplayed, setUnplayed] = useState<Failure>();
  const [playing, setPlaying] = useState(false);

  useEffect(() => {
    const refresh = async () => {
      try {
        await channel.refreshAuthorization();
        setUnconfirmed(undefined);
      } catch (cause) {
        if (!signal.aborted) setUnconfirmed({ cause });
      }
    };
    void refresh();
    window.addEventListener("focus", refresh);
    return () => window.removeEventListener("focus", refresh);
  }, [channel, signal]);

  async function chooseSystemNotifications(value: boolean) {
    if (value && authorization !== "granted") {
      setUnconfirmed(undefined);
      try {
        if ((await channel.requestAuthorization()) !== "granted") return;
      } catch (cause) {
        if (!signal.aborted) setUnconfirmed({ cause });
        return;
      }
    }
    choose("systemNotifications", value);
  }

  async function preview() {
    if (playing || signal.aborted) return;
    setPlaying(true);
    setUnplayed(undefined);
    try {
      await context.track(playCompletionChime);
    } catch (cause) {
      if (!signal.aborted) setUnplayed({ cause });
    }
    setPlaying(false);
  }

  const failed = (title: string, failure?: Failure) =>
    failure && `${t(title)} ${failureText(failure.cause, t, "")}`.trim();
  const blocked = authorization === "denied" || authorization === "unsupported";
  return (
    <PanelSection title={t("settings.background")}>
      <KeptStateNotice issues={issues} t={t} />
      <SettingSwitch
        label={t("settings.notifications")}
        error={failed("settings.permissionFailed", unconfirmed)}
        description={
          authorization === "granted"
            ? undefined
            : t(`settings.notifications.authorization.${authorization}`)
        }
        checked={authorization === "granted" && preferences.systemNotifications}
        disabled={blocked}
        onCheckedChange={chooseSystemNotifications}
      />
      <SettingSwitch
        label={t("settings.completionSound")}
        error={failed("settings.previewFailed", unplayed)}
        checked={preferences.completionSound}
        onCheckedChange={(value) => choose("completionSound", value)}
        action={
          <Button
            size="sm"
            variant="ghost"
            isPending={playing}
            onClick={preview}
          >
            <Icon glyph={Play} />
            {t("settings.preview")}
          </Button>
        }
      />
    </PanelSection>
  );
}
