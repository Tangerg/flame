import { shownOverlays } from "@flame/ui";
import type { NotificationFeed } from "@/features/notifications/public/notifications";
import type { InstalledPluginsOwner } from "@/features/plugins/adapters/installedPlugins";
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
  if (hasUnconfirmedDrafts()) {
    confirm(t("window.exit.drafts"), retire);
  } else {
    retire();
  }
}

const WRITTEN_IN =
  "textarea, input:not([type=checkbox], [type=radio], [type=range], [type=hidden], [aria-hidden=true])";

// What stands over the page and what is written in a field would not come back.
function holdsInput(page: Document): boolean {
  if (shownOverlays(page).length > 0) return true;
  const fields = page.querySelectorAll<HTMLInputElement | HTMLTextAreaElement>(WRITTEN_IN);
  return [...fields].some((field) => field.value !== "");
}

/**
 * Once the Runtime behind the open panels is gone, only a new document can show
 * them again. A window nobody is looking at starts over by itself; in front of
 * its reader it waits to be asked.
 */
export function bindUnseenReload(
  view: Window,
  panels: Pick<InstalledPluginsOwner, "orphaned" | "reload" | "report" | "subscribeReloadRequired">,
  returnsAlone: () => boolean,
): () => void {
  const attempt = () => {
    const { document } = view;
    if (!panels.orphaned() || document.hasFocus() || holdsInput(document) || !returnsAlone()) {
      return;
    }
    void panels.reload().catch(panels.report);
  };
  const unsubscribe = panels.subscribeReloadRequired(attempt);
  view.addEventListener("blur", attempt);
  return () => {
    unsubscribe();
    view.removeEventListener("blur", attempt);
  };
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
    if (drafts.hasUnconfirmedDrafts()) {
      view.addEventListener("beforeunload", warn);
    } else {
      view.removeEventListener("beforeunload", warn);
    }
  };
  const unsubscribe = drafts.subscribePersistence(synchronize);
  synchronize();
  return () => {
    unsubscribe();
    view.removeEventListener("beforeunload", warn);
  };
}
