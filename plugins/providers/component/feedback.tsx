import * as token from "@flame/ui/tokens.stylex";
import { useState } from "react";
import {
  failureText,
  type WorkbenchContext,
  type Translate,
} from "@flame/component-sdk";
import { Alert, Button, Metadata, RecordBody } from "@flame/ui";
import type { Command, Feedback, ProviderSettings } from "./settings";
const column = {
  display: "grid",
  minWidth: 0,
  gap: token.layout.fieldGap,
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
    <div role="alert" style={column}>
      <RecordBody>{failureText(error)}</RecordBody>
      {retained && <Metadata>{t("read.retained")}</Metadata>}
      <Button onClick={retry} variant="ghost">
        {t("retry")}
      </Button>
    </div>
  );
}

export function CommandFeedback({
  context,
  settings,
  resource,
  command,
  feedback,
  t,
}: {
  context: WorkbenchContext;
  settings: ProviderSettings;
  resource: string;
  command?: Command;
  feedback?: Feedback;
  t: Translate;
}) {
  const [focused, setFocused] = useState(false);
  const unknown = command?.phase === "unknown" ? command : undefined;
  const message = feedback && feedbackMessage(feedback, t);
  if (!unknown && !focused) return message ?? null;
  return (
    <div role={unknown ? "alert" : undefined} data-focus-unit style={column}>
      {unknown && <RecordBody>{t("command.uncertain")}</RecordBody>}
      {unknown && <RecordBody>{failureText(unknown.error)}</RecordBody>}
      {message}
      <Button
        disabled={!command}
        focusableWhenDisabled
        onFocus={() => setFocused(true)}
        onBlur={() => setFocused(false)}
        onClick={() => void settings.recover(context, resource)}
        variant="ghost"
        isPending={command?.phase === "running"}
      >
        {t(command ? "command.reconcile" : "command.confirmed")}
      </Button>
    </div>
  );
}

function feedbackMessage(feedback: Feedback, t: Translate) {
  if (feedback.kind === "error")
    return <DangerAlert>{failureText(feedback.error)}</DangerAlert>;
  if (feedback.kind === "saved")
    return <p role="status">{t("providers.saved")}</p>;
  if (feedback.kind === "connectionRemoved")
    return <p role="status">{t("providers.connection.removed")}</p>;
  if (feedback.outcome === "reachable")
    return <p role="status">{t("providers.connectionOk")}</p>;
  const key = {
    notConfigured: "providers.testOutcome.notConfigured",
    invalidCredentials: "rpcError.invalid_credentials",
    timedOut: "rpcError.timeout",
    failed: "providers.testOutcome.failed",
    unknown: "providers.testOutcome.unknown",
  }[feedback.outcome];
  return <DangerAlert>{t(key)}</DangerAlert>;
}

function DangerAlert({ children }: { children: string }) {
  return (
    <Alert status="danger">
      <Alert.Indicator />
      <Alert.Content>
        <Alert.Description>{children}</Alert.Description>
      </Alert.Content>
    </Alert>
  );
}
