import { NoticeTray } from "@flame/ui";
import { useMessageUnderWay } from "@/features/agent/public/input";
import { useStopHeld } from "@/features/agent/public/run";
import { useComposer } from "@/features/composer/public/composer";
import { useRuntimeEndpoint } from "@/features/connection/public/runtime";
import {
  runtimeRefusal,
  useRuntimeAway,
  useRuntimeServiceStatus,
} from "@/features/connection/public/serviceStatus";
import { CONNECTION_PANE } from "@/features/settings/public/paneIDs";
import { openWorkspaceSettingsPane } from "@/features/workspace/public/navigation";
import { useWorkspace } from "@/features/workspace/public/workspace";
import { useT } from "@/lib/i18n/index";
import { useHeld } from "@/lib/useHeld";

const WORTH_CHECKING_MS = 10_000;

/** Says that the conversation waits for its Runtime. What it shows stays where it is. */
export function ConnectionRow() {
  const t = useT();
  const workspace = useWorkspace();
  const address = useRuntimeEndpoint((endpoint) => endpoint.currentRuntimeEndpoint());
  const hasToken = useRuntimeEndpoint((endpoint) => endpoint.hasRuntimeAccessToken());
  const sendHeld = useComposer().useSendHeld();
  const underWay = useMessageUnderWay();
  const stopHeld = useStopHeld();
  const held = stopHeld
    ? "runtime.connection.stopsLater"
    : sendHeld || underWay
      ? "runtime.connection.sendsLater"
      : null;
  const refusal = runtimeRefusal(useRuntimeServiceStatus(), hasToken);
  const away = useRuntimeAway();
  const lasting = useHeld(away, WORTH_CHECKING_MS);
  const outdated =
    refusal === "runtime.connection.incompatible" &&
    new URL(address).origin === window.location.origin;
  return (
    <NoticeTray.Item
      shown={away}
      status={refusal ? undefined : "pending"}
      action={
        outdated
          ? {
              label: t("window.reload"),
              onClick: () => window.location.reload(),
            }
          : refusal || lasting
            ? {
                label: t("runtime.connection.settings"),
                onClick: ({ currentTarget }) =>
                  openWorkspaceSettingsPane(workspace, CONNECTION_PANE, currentTarget),
              }
            : undefined
      }
    >
      {t(
        refusal ??
          held ??
          (lasting ? "runtime.connection.unavailable" : "runtime.connection.reconnecting"),
      )}
    </NoticeTray.Item>
  );
}
