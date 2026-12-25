import * as stylex from "@stylexjs/stylex";
import { Button, Spinner, vocab } from "@flame/ui";
import { useMessageUnderWay } from "@/features/agent/public/input";
import { useStopHeld } from "@/features/agent/public/run";
import { useComposer } from "@/features/composer/public/composer";
import { useRuntime } from "@/features/connection/public/runtime";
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
import { AgentTrayNotice } from "@/ui/agent/index";
import { Icon } from "@/ui/index";

const WORTH_CHECKING_MS = 10_000;

/** Says that the conversation waits for its Runtime. What it shows stays where it is. */
export function ConnectionRow() {
  const t = useT();
  const workspace = useWorkspace();
  const { endpoint } = useRuntime();
  const sendHeld = useComposer().useSendHeld();
  const underWay = useMessageUnderWay();
  const stopHeld = useStopHeld();
  const held = stopHeld
    ? "runtime.connection.stopsLater"
    : sendHeld || underWay
      ? "runtime.connection.sendsLater"
      : null;
  const refusal = runtimeRefusal(useRuntimeServiceStatus(), endpoint.hasRuntimeAccessToken());
  const away = useRuntimeAway();
  const lasting = useHeld(away, WORTH_CHECKING_MS);
  const outdated =
    refusal === "runtime.connection.incompatible" &&
    new URL(endpoint.currentRuntimeEndpoint()).origin === window.location.origin;
  return (
    <AgentTrayNotice
      shown={away}
      mark={
        refusal ? (
          <Icon name="alert" size="sm" className={stylex.props(vocab.hold).className} />
        ) : (
          <Spinner color="current" size="sm" />
        )
      }
      action={
        // The Runtime that serves this page also serves the client that matches it.
        outdated ? (
          <Button size="sm" variant="ghost" onClick={() => window.location.reload()}>
            {t("window.reload")}
          </Button>
        ) : (
          (refusal || lasting) && (
            <Button
              size="sm"
              variant="ghost"
              onClick={(event) =>
                openWorkspaceSettingsPane(workspace, CONNECTION_PANE, event.currentTarget)
              }
            >
              {t("runtime.connection.settings")}
            </Button>
          )
        )
      }
    >
      {t(
        refusal ??
          held ??
          (lasting ? "runtime.connection.unavailable" : "runtime.connection.reconnecting"),
      )}
    </AgentTrayNotice>
  );
}
