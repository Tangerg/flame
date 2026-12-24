import { useSyncExternalStore } from "react";
import {
  failureText,
  isErrorType,
  type WorkbenchContext,
  type Translate,
} from "@flame/component-sdk";
import type { Probe } from "@flame/runtime-client/wire";
import { Notice } from "@flame/ui";
import type { MCPSettings, Read } from "./settings";

const TEST_FAILURES: Readonly<
  Record<Exclude<Probe["state"], "reachable">, string>
> = {
  invalidCredentials: "mcpStatus.mcp_authorization_required",
  notConfigured: "mcpStatus.mcp_configuration_failed",
  unknown: "mcp.testOutcome.failed",
  timedOut: "mcp.testOutcome.timedOut",
  failed: "mcp.testOutcome.failed",
};

export function ReadFailure({
  read,
  title,
  t,
  retry,
}: {
  read: Read<unknown> | undefined;
  title?: string;
  t: Translate;
  retry(): void;
}) {
  if (read?.phase !== "failed") return null;
  return (
    <Notice
      status="danger"
      title={title ?? (read.data !== undefined && t("common.outOfDate"))}
      action={{ label: t("common.retry"), onClick: retry }}
    >
      {failureText(read.error, t)}
    </Notice>
  );
}

/** What became of the last command on the resource. */
export function CommandFeedback({
  context,
  settings,
  resource,
  refusalTitle,
  t,
  onSettled,
}: {
  context: WorkbenchContext;
  settings: MCPSettings;
  resource: string;
  /** What the refused command did achieve. */
  refusalTitle?: string;
  t: Translate;
  onSettled?(): void;
}) {
  const state = useSyncExternalStore(settings.subscribe, settings.getSnapshot);
  const command = state.commands.get(resource);
  const feedback = state.feedback.get(resource);
  if (command?.phase === "unknown")
    return (
      <Notice
        status="warning"
        title={t("common.commandUnknown")}
        action={{
          label: t("common.checkResult"),
          onClick: async () => {
            if (
              (await settings.recover(context, resource)) &&
              !context.signal.aborted
            )
              onSettled?.();
          },
          isPending: command.checking,
        }}
      >
        {failureText(command.error, t)}
      </Notice>
    );
  if (feedback?.kind === "error") {
    const { error } = feedback;
    const changed =
      isErrorType(error, "version_conflict") ||
      isErrorType(error, "source_changed");
    return (
      <Notice status="danger" title={refusalTitle}>
        {changed ? t("mcp.refused.changed") : failureText(error, t)}
      </Notice>
    );
  }
  if (feedback?.kind === "untested")
    return <Notice status="warning">{t("mcp.test.needsSaved")}</Notice>;
  if (!feedback) return null;
  return feedback.outcome === "reachable" ? (
    <Notice status="success">{t("mcp.connectionOk")}</Notice>
  ) : (
    <Notice status="danger">{t(TEST_FAILURES[feedback.outcome])}</Notice>
  );
}
