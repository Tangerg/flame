import { METHODS } from "../contracts/methods";
import { type RefObject } from "react";
import { failureText, type Translate } from "@flame/component-sdk";
import { Refresh } from "@flame/icons/react";
import {
  Button,
  Callout,
  Disclosure,
  Icon,
  Metadata,
  PanelSection,
  RecordBody,
  RecordGroup,
  Toolbar,
  Tooltip,
} from "@flame/ui";
import type { Snapshot } from "./types";
import { useComputer } from "./useComputer";

export function commandLabel(method: string, t: Translate) {
  switch (method) {
    case METHODS.open:
      return t("open.action");
    case METHODS.close:
      return t("close.action");
    case METHODS.stop:
      return t("stop.action");
    case METHODS.reply:
      return t("approval.actions");
    case METHODS.execute:
      return t("execute.action");
    case "js":
      return t("operation.js");
    case "reset":
      return t("operation.js_reset");
    default:
      return method;
  }
}

export type ComputerView = ReturnType<typeof useComputer>;

export function ConsoleControls({
  state,
  session,
  activeSession,
  refresh,
  t,
}: {
  state: Pick<
    ComputerView,
    "read" | "watchError" | "refresh" | "reconnect" | "busy" | "submit"
  >;
  session: Snapshot["session"];
  activeSession: Snapshot["session"];
  refresh: RefObject<HTMLButtonElement | null>;
  t: Translate;
}) {
  return (
    <Toolbar
      label={t("controls.label")}
      actions={
        <>
          {state.watchError && (
            <Button onClick={state.reconnect} variant="ghost">
              {t("watch.reconnect")}
            </Button>
          )}
          <Tooltip.Button
            ref={refresh}
            aria-label={t("refresh")}
            disabled={state.read?.loading}
            onClick={() => void state.refresh()}
            variant="ghost"
            isIconOnly
          >
            <Icon glyph={Refresh} />
          </Tooltip.Button>
        </>
      }
    >
      {activeSession && (
        <Button
          disabled={
            state.busy(METHODS.close) || activeSession.state === "stopping"
          }
          onClick={() =>
            void state.submit(METHODS.close, { sessionId: activeSession.id })
          }
          variant="ghost"
        >
          {t("close.action")}
        </Button>
      )}
      {session?.operation && (
        <Button
          variant="primary"
          disabled={state.busy(METHODS.stop) || session.state === "stopping"}
          onClick={() =>
            void state.submit(METHODS.stop, {
              sessionId: session.id,
              operationId: session.operation!.id,
            })
          }
        >
          {t("stop.action")}
        </Button>
      )}
    </Toolbar>
  );
}

export function ConsoleFeedback({
  state,
  t,
}: {
  state: Pick<
    ComputerView,
    "read" | "watchError" | "notice" | "commands" | "recover"
  >;
  t: Translate;
}) {
  return (
    <>
      {state.read?.loading && <p role="status">{t("reading")}</p>}
      {state.read?.error !== undefined && (
        <div role="alert">
          <Metadata>{t("read.failed")}</Metadata>
          <RecordBody>{failureText(state.read.error, t)}</RecordBody>
        </div>
      )}
      {state.watchError && (
        <Callout kind="warning">
          <RecordBody>{t("watch.failed")}</RecordBody>
          {state.watchError.kind === "failed" && (
            <RecordBody>{failureText(state.watchError.error, t)}</RecordBody>
          )}
        </Callout>
      )}
      {state.notice && (
        <p role={state.notice.kind === "error" ? "alert" : "status"}>
          {state.notice.kind === "error"
            ? failureText(state.notice.error, t)
            : t("command.accepted", {
                action: commandLabel(state.notice.method, t),
              })}
        </p>
      )}
      {state.commands.length > 0 && (
        <PanelSection title={t("command.title")}>
          {state.commands.map((command) => (
            <RecordGroup key={command.id} aria-label={t("command.original")}>
              <Metadata>{commandLabel(command.method, t)}</Metadata>
              <p role={command.state === "recoverable" ? "alert" : "status"}>
                {t(
                  command.state === "recoverable"
                    ? "command.unknown"
                    : "command.running",
                )}
              </p>
              {command.error !== undefined && (
                <RecordBody>{failureText(command.error, t)}</RecordBody>
              )}
              {command.state === "recoverable" && (
                <Button
                  onClick={() => void state.recover(command.id)}
                  variant="ghost"
                >
                  {t("command.recover")}
                </Button>
              )}
              <Disclosure>
                <Disclosure.Heading>
                  <Disclosure.Trigger>
                    {t("history.identity")}
                    <Disclosure.Indicator />
                  </Disclosure.Trigger>
                </Disclosure.Heading>
                <Disclosure.Content>
                  <Disclosure.Body>
                    <RecordBody>{command.id}</RecordBody>
                  </Disclosure.Body>
                </Disclosure.Content>
              </Disclosure>
            </RecordGroup>
          ))}
        </PanelSection>
      )}
    </>
  );
}
