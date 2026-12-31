import type { WorkspaceNavigationPort } from "@/features/workspace/application/navigationState";
import { type AppLocation, type Navigator, WORKSPACE_SETTINGS_VIEW } from "@/lib/navigation";

type FocusCapture = Parameters<WorkspaceNavigationPort["registerSettingsFocusCapture"]>[0];

interface SettingsVisit extends Pick<AppLocation, "session" | "view" | "target" | "source"> {
  /** The page that the reader came for. */
  pane?: string | null;
  prepareReturn?: () => void;
  unsubscribe: () => void;
}

/** Remembers what a Session showed when Settings opened, until the reader leaves Settings. */
export function createSettingsVisits(navigation: Navigator) {
  let focus: { capture: FocusCapture } | undefined;
  let visit: SettingsVisit | undefined;

  function retire(): void {
    const retired = visit;
    visit = undefined;
    retired?.unsubscribe();
  }

  return {
    retire,
    begin(location: AppLocation, pane?: string | null, origin?: HTMLElement): void {
      retire();
      const registration = focus;
      const prepareReturn = registration?.capture(origin);
      const { session, view, target, source } = location;
      visit = {
        pane,
        session,
        view,
        target,
        source,
        prepareReturn: prepareReturn
          ? () => {
              if (focus === registration) prepareReturn();
            }
          : undefined,
        unsubscribe: navigation.subscribe((next) => {
          if (next.view !== WORKSPACE_SETTINGS_VIEW || next.session !== session) retire();
        }),
      };
    },
    at: (location: AppLocation): SettingsVisit | undefined =>
      location.view === WORKSPACE_SETTINGS_VIEW && location.session === visit?.session
        ? visit
        : undefined,
    registerFocusCapture(capture: FocusCapture) {
      const registration = { capture };
      focus = registration;
      return () => {
        if (focus === registration) focus = undefined;
      };
    },
    dispose(): void {
      retire();
      focus = undefined;
    },
  };
}

export type SettingsVisits = ReturnType<typeof createSettingsVisits>;
