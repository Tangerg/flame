import * as stylex from "@stylexjs/stylex";
import { Button, Spinner, vocab } from "@flame/ui";
import { useRuntime } from "@/features/connection/public/runtime";
import {
  runtimeRefusal,
  useRuntimeCommandsAvailable,
  useRuntimeServiceStatus,
} from "@/features/connection/public/serviceStatus";
import { CONNECTION_PANE } from "@/features/settings/public/paneIDs";
import { openWorkspaceSettingsPane } from "@/features/workspace/public/navigation";
import { useWorkspace } from "@/features/workspace/public/workspace";
import { useT } from "@/lib/i18n/index";
import { useHeld } from "@/lib/useHeld";
import { AgentTrayNotice } from "@/ui/agent/index";
import { Icon } from "@/ui/index";

// Most gaps close by themselves before anyone has to hear of them.
const WORTH_SAYING_MS = 800;
const WORTH_CHECKING_MS = 10_000;

/** Says that the conversation waits for its Runtime. What it shows stays where it is. */
export function ConnectionRow() {
  const t = useT();
  const workspace = useWorkspace();
  const { endpoint } = useRuntime();
  const refusal = runtimeRefusal(useRuntimeServiceStatus(), endpoint.hasRuntimeAccessToken());
  const away = !useRuntimeCommandsAvailable();
  const shown = useHeld(away, WORTH_SAYING_MS);
  const lasting = useHeld(away, WORTH_CHECKING_MS);
  const outdated =
    refusal === "runtime.connection.incompatible" &&
    new URL(endpoint.currentRuntimeEndpoint()).origin === window.location.origin;
  return (
    <AgentTrayNotice
      shown={shown}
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
        refusal ?? (lasting ? "runtime.connection.unavailable" : "runtime.connection.reconnecting"),
      )}
    </AgentTrayNotice>
  );
}
