import * as stylex from "@stylexjs/stylex";
import { Alert, Refresh } from "@flame/icons/react";
import { AnimatePresence, motion } from "motion/react";
import { useWorkspace } from "@/features/workspace/public/workspace";
import { useT } from "@/lib/i18n/index";
import { useMotion } from "@/lib/motion";
import { useRuntime } from "@/features/connection/public/runtime";
import {
  runtimeTokenProblem,
  useRuntimeServiceStatus,
} from "@/features/connection/public/serviceStatus";
import { CONNECTION_PANE } from "@/features/settings/public/paneIDs";
import { openWorkspaceSettingsPane } from "@/features/workspace/public/navigation";
import { SystemMessage, vocab } from "@flame/ui";
import { space } from "@flame/ui/tokens.stylex";

const styles = stylex.create({
  notice: { flexShrink: 0, marginBottom: space.s2 },
});

export function RuntimeConnectionNotice() {
  const { disclosureExitTransition, disclosureTransition } = useMotion();
  const workspaceAccess = useWorkspace();
  const t = useT();
  const service = useRuntimeServiceStatus();
  const { endpoint } = useRuntime();
  const tokenProblem = runtimeTokenProblem(service, endpoint.hasRuntimeAccessToken());
  const visible = service.phase === "reconnecting" || service.phase === "unavailable";
  const unavailable = service.phase === "unavailable";

  return (
    <AnimatePresence initial={false}>
      {visible && (
        <motion.div
          key="runtime-connection-notice"
          initial={{ opacity: 0, y: 4 }}
          animate={{ opacity: 1, y: 0 }}
          exit={{ opacity: 0, y: 4, transition: disclosureExitTransition }}
          transition={disclosureTransition}
          className={stylex.props(styles.notice).className}
        >
          <SystemMessage
            variant={unavailable && !tokenProblem ? "error" : "warning"}
            icon={unavailable ? Alert : Refresh}
            role={unavailable && !tokenProblem ? "alert" : "status"}
            className={stylex.props(vocab.pretty).className}
            action={
              unavailable
                ? {
                    label: t("runtime.connection.settings"),
                    onClick: () => openWorkspaceSettingsPane(workspaceAccess, CONNECTION_PANE),
                  }
                : undefined
            }
          >
            {t(
              tokenProblem ??
                (unavailable
                  ? "runtime.connection.unavailable"
                  : "runtime.connection.reconnecting"),
            )}{" "}
            <code>{endpoint.currentRuntimeEndpoint()}</code>
            {unavailable && !tokenProblem && (
              <> {t("runtime.connection.start", { command: "./flame-runtime" })}</>
            )}
          </SystemMessage>
        </motion.div>
      )}
    </AnimatePresence>
  );
}
