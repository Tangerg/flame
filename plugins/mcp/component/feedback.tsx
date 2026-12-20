import * as token from "@flame/ui/tokens.stylex";
import { useState, useSyncExternalStore } from "react";
import {
  failureText,
  type ComponentContext,
  type Translate,
} from "@flame/component-sdk";
import { Alert, Button, Metadata, RecordBody } from "@flame/ui";
import type { Feedback, Read, MCPSettings } from "./settings";
const column = {
  display: "grid",
  minWidth: 0,
  gap: token.layout.contentGap,
} as const;
export function ReadStatus<T>({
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
  const [focused, setFocused] = useState(false);
  const failure = read?.phase === "failed" ? read : undefined;
  const pending = !read || read.phase === "loading";
  if (!failure && !focused)
    return pending && read?.data === undefined ? (
      <p role="status">{t("reading")}</p>
    ) : null;
  return (
    <div
      role={failure ? "alert" : undefined}
      data-focus-unit={failure ? true : undefined}
      style={column}
    >
      {failure && title && <strong>{title}</strong>}
      {failure && <RecordBody>{failureText(failure.error)}</RecordBody>}
      {failure?.data !== undefined && <Metadata>{t("read.retained")}</Metadata>}
      <Button
        onFocus={() => setFocused(true)}
        onBlur={() => setFocused(false)}
        onClick={retry}
        variant="ghost"
        isPending={pending}
      >
        {t(failure ? "retry" : pending ? "reading" : "refresh")}
      </Button>
    </div>
  );
}
export function CommandFeedback({
  context,
  settings,
  resource,
  t,
  onSettled,
}: {
  context: ComponentContext;
  settings: MCPSettings;
  resource: string;
  t: Translate;
  onSettled?(): void;
}) {
  const state = useSyncExternalStore(settings.subscribe, settings.getSnapshot);
  const [focused, setFocused] = useState(false);
  const command = state.commands.get(resource);
  const unknown = command?.phase === "unknown" ? command : undefined;
  const feedback = state.feedback.get(resource);
  const message = feedback && feedbackMessage(feedback, t);
  const recovering = unknown !== undefined || focused;
  if (!recovering && feedback?.kind !== "error") return message ?? null;
  return (
    <div role={unknown ? "alert" : undefined} data-focus-unit style={column}>
      {unknown && <RecordBody>{t("command.uncertain")}</RecordBody>}
      {unknown && <RecordBody>{failureText(unknown.error)}</RecordBody>}
      {message}
      {recovering && (
        <Button
          disabled={!command}
          focusableWhenDisabled
          onFocus={() => setFocused(true)}
          onBlur={() => setFocused(false)}
          onClick={async () => {
            if (
              (await settings.recover(context, resource)) &&
              !context.signal.aborted
            )
              onSettled?.();
          }}
          variant="ghost"
          isPending={command?.phase === "running"}
        >
          {t(command ? "command.reconcile" : "command.confirmed")}
        </Button>
      )}
    </div>
  );
}

function feedbackMessage(feedback: Feedback, t: Translate) {
  if (feedback.kind === "error")
    return <DangerAlert>{failureText(feedback.error)}</DangerAlert>;
  return (
    <p role={feedback.outcome === "reachable" ? "status" : "alert"}>
      {t(
        {
          reachable: "mcp.connectionOk",
          invalidCredentials: "mcpStatus.mcp_authorization_required",
          notConfigured: "mcpStatus.mcp_configuration_failed",
          unknown: "mcp.testOutcome.failed",
          timedOut: "mcp.testOutcome.timedOut",
          failed: "mcp.testOutcome.failed",
        }[feedback.outcome],
      )}
    </p>
  );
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
