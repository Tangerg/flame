import { useSyncExternalStore } from "react";
import {
  failureText,
  type WorkbenchContext,
  type Translate,
} from "@flame/component-sdk";
import { Notice } from "@flame/ui";
import type { Read, MCPSettings } from "./settings";

export function ReadFailure<T>({
  read,
  title,
  t,
  retry,
}: {
  read: Read<T> | undefined;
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
      {failureText(read.error)}
    </Notice>
  );
}

export function ReadStatus<T>(props: Parameters<typeof ReadFailure<T>>[0]) {
  const { read, t } = props;
  if (!read || (read.phase === "loading" && read.data === undefined))
    return <p role="status">{t("common.loading")}</p>;
  return <ReadFailure {...props} />;
}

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
        {failureText(command.error)}
      </Notice>
    );
  if (!feedback) return null;
  if (feedback.kind === "error")
    return (
      <Notice status="danger" title={refusalTitle}>
        {failureText(feedback.error)}
      </Notice>
    );
  if (feedback.outcome === "reachable")
    return <Notice status="success">{t("mcp.connectionOk")}</Notice>;
  return (
    <Notice status="danger">
      {t(
        {
          invalidCredentials: "mcpStatus.mcp_authorization_required",
          notConfigured: "mcpStatus.mcp_configuration_failed",
          unknown: "mcp.testOutcome.failed",
          timedOut: "mcp.testOutcome.timedOut",
          failed: "mcp.testOutcome.failed",
        }[feedback.outcome],
      )}
    </Notice>
  );
}
