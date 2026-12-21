import type { NotificationFeed } from "@/features/notifications/public/notifications";
import { t } from "@/lib/i18n/index";

export function prepareWindowExit(
  proceed: () => Promise<void>,
  hasUnconfirmedDrafts: () => boolean,
  closePlugins: () => Promise<void>,
  messages: NotificationFeed,
) {
  const leave = () => {
    void proceed().catch((error: unknown) => {
      console.error("[desktop] window action failed:", error);
      messages.show({ level: "error", message: t("window.exit.failed") });
    });
  };
  const confirm = (message: string, run: () => void) =>
    messages.show({
      level: "warn",
      message,
      lifetime: "persistent",
      action: { label: t("window.exit.proceed"), run },
    });
  const retire = () => {
    void closePlugins().then(leave, (error: unknown) => {
      console.error("[desktop] plugin exit was not confirmed:", error);
      confirm(t("window.exit.unconfirmed"), leave);
    });
  };
  if (hasUnconfirmedDrafts()) confirm(t("window.exit.drafts"), retire);
  else retire();
}

export function bindClientPageLifecycle(
  view: Window,
  retire: () => void,
  resume?: () => void,
): () => void {
  const pagehide = (event: PageTransitionEvent) => {
    if (!event.persisted) retire();
  };
  const pageshow = (event: PageTransitionEvent) => {
    if (event.persisted) resume?.();
  };
  view.addEventListener("pagehide", pagehide);
  view.addEventListener("pageshow", pageshow);
  return () => {
    view.removeEventListener("pagehide", pagehide);
    view.removeEventListener("pageshow", pageshow);
  };
}

export function bindDraftExitWarning(
  view: Window,
  drafts: {
    hasUnconfirmedDrafts(): boolean;
    subscribePersistence(listener: () => void): () => void;
  },
): () => void {
  const warn = (event: BeforeUnloadEvent) => event.preventDefault();
  const synchronize = () => {
    if (drafts.hasUnconfirmedDrafts()) view.addEventListener("beforeunload", warn);
    else view.removeEventListener("beforeunload", warn);
  };
  const unsubscribe = drafts.subscribePersistence(synchronize);
  synchronize();
  return () => {
    unsubscribe();
    view.removeEventListener("beforeunload", warn);
  };
}
