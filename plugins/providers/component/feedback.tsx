import {
  failureText,
  type WorkbenchContext,
  type Translate,
} from "@flame/component-sdk";
import { Notice } from "@flame/ui";
import type { Command, Feedback, ProviderSettings } from "./settings";

const OUTCOMES = {
  saved: { status: "success", message: "providers.saved" },
  connectionRemoved: {
    status: "success",
    message: "providers.connection.removed",
  },
  reachable: { status: "success", message: "providers.connectionOk" },
  notConfigured: {
    status: "danger",
    message: "providers.testOutcome.notConfigured",
  },
  invalidCredentials: {
    status: "danger",
    message: "rpcError.invalid_credentials",
  },
  timedOut: { status: "danger", message: "rpcError.timeout" },
  failed: { status: "danger", message: "providers.testOutcome.failed" },
  unknown: { status: "warning", message: "providers.testOutcome.unknown" },
} as const;

export function ReadFailure({
  error,
  retained,
  retry,
  t,
}: {
  error: unknown;
  retained?: boolean;
  retry(): void;
  t: Translate;
}) {
  return (
    <Notice
      status="danger"
      title={retained && t("common.outOfDate")}
      action={{ label: t("common.retry"), onClick: retry }}
    >
      {failureText(error, t)}
    </Notice>
  );
}

export function CommandFeedback({
  context,
  settings,
  resource,
  command,
  feedback,
  onSettled,
  t,
}: {
  context: WorkbenchContext;
  settings: ProviderSettings;
  resource: string;
  command?: Command;
  feedback?: Feedback;
  /** A checked command turned out to have worked. */
  onSettled?(): void;
  t: Translate;
}) {
  if (command?.phase === "unknown")
    return (
      <Notice
        status="warning"
        title={t("common.commandUnknown")}
        action={{
          label: t("common.checkResult"),
          onClick: async () => {
            if (await settings.recover(context, resource)) onSettled?.();
          },
          isPending: command.checking,
        }}
      >
        {failureText(command.error, t)}
      </Notice>
    );
  if (!feedback) return null;
  if (feedback.kind === "error")
    return <Notice status="danger">{failureText(feedback.error, t)}</Notice>;
  const { status, message } =
    OUTCOMES[feedback.kind === "tested" ? feedback.outcome : feedback.kind];
  return <Notice status={status}>{t(message)}</Notice>;
}
