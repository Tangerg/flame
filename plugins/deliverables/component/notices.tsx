import { useState, type RefObject } from "react";
import { codeLabels, failureText, type Translate } from "@flame/component-sdk";
import {
  Button,
  Notice,
  CodeBlock,
  Disclosure,
  formatBytes,
  handoffFocus,
  Metadata,
  RecordBody,
  PanelSection,
  RecordGroup,
  Toolbar,
} from "@flame/ui";
import { METHODS } from "../contracts/methods";
import type { CommandMethod } from "./types";
import type { DeliverablesState } from "./useDeliverables";

// The label of the control that starts each command.
const COMMAND_LABELS: Record<CommandMethod, string> = {
  [METHODS.create]: "author.create",
  [METHODS.updateCells]: "cells.update",
  [METHODS.edit]: "edit.apply",
  [METHODS.upload]: "import.submit",
  [METHODS.append]: "import.submit",
  [METHODS.import]: "import.submit",
  [METHODS.discard]: "import.discard",
  [METHODS.render]: "preview.render",
  [METHODS.recalculate]: "preview.recalculate",
  [METHODS.restore]: "history.restore",
  [METHODS.copy]: "copy.action",
  [METHODS.comment]: "comments.add",
  [METHODS.reply]: "comments.reply",
  [METHODS.resolve]: "comments.resolve",
  [METHODS.reopen]: "comments.reopen",
  [METHODS.suggest]: "suggestions.adopt",
  [METHODS.settle]: "suggestions.adopt",
  [METHODS.review]: "review.submit",
  [METHODS.export]: "export.prepare",
  [METHODS.remove]: "remove.action",
};

const commandLabel = (method: CommandMethod, t: Translate) =>
  t(COMMAND_LABELS[method]);

export function DialogNotice({
  state,
  t,
}: {
  state: Pick<DeliverablesState, "commands" | "notice">;
  t: Translate;
}) {
  const [previous] = useState(state.notice);
  if (state.commands.some((command) => command.state === "recoverable"))
    return <Notice status="warning">{t("command.recoverAfterClose")}</Notice>;
  if (state.notice?.kind === "error" && state.notice !== previous)
    return (
      <Notice status="danger">{failureText(state.notice.error, t)}</Notice>
    );
  return null;
}

export function PendingCommands({
  state,
  feedback,
  t,
}: {
  state: Pick<DeliverablesState, "commands" | "recover" | "retire">;
  feedback: RefObject<HTMLElement | null>;
  t: Translate;
}) {
  if (!state.commands.length) return null;
  const hasUnconfirmed = state.commands.some(
    ({ state }) => state === "recoverable",
  );
  return (
    <PanelSection
      title={t(hasUnconfirmed ? "command.title" : "command.actions")}
      description={hasUnconfirmed ? t("command.help") : undefined}
    >
      {state.commands.map((command) => {
        const action = commandLabel(command.method, t);
        return (
          <RecordGroup key={command.id} aria-label={action}>
            <RecordBody>
              {action}
              {command.title && (
                <>
                  {" "}
                  · <bdi>{command.title}</bdi>
                </>
              )}
            </RecordBody>
            <Metadata role="status">
              {t(
                command.state === "active"
                  ? "command.running"
                  : command.error?.action === "retire"
                    ? "command.notCanceled"
                    : command.error?.action === "recover"
                      ? "command.recoveryFailed"
                      : "command.unknown",
              )}
            </Metadata>
            {command.state === "recoverable" && (
              <>
                <Toolbar label={t("command.actions")}>
                  <Button
                    onClick={(event) => {
                      handoffFocus(event.currentTarget, feedback.current);
                      void state.recover(command.id, command.method);
                    }}
                    variant="tertiary"
                    size="sm"
                  >
                    {t("command.recover")}
                  </Button>
                  <Button
                    onClick={(event) => {
                      handoffFocus(event.currentTarget, feedback.current);
                      void state.retire(command.id, command.method);
                    }}
                    variant="ghost"
                    size="sm"
                  >
                    {t("command.retire")}
                  </Button>
                </Toolbar>
                <Disclosure>
                  <Disclosure.Heading>
                    <Disclosure.Trigger>
                      {t("command.details")}
                      <Disclosure.Indicator />
                    </Disclosure.Trigger>
                  </Disclosure.Heading>
                  <Disclosure.Content>
                    <Disclosure.Body>
                      <CodeBlock
                        label={t("command.details")}
                        labels={codeLabels(t, t("common.copyDetails"))}
                      >
                        {JSON.stringify(
                          {
                            idempotencyKey: command.id,
                            method: command.method,
                            error:
                              command.error &&
                              failureText(command.error.cause, t),
                          },
                          null,
                          2,
                        )}
                      </CodeBlock>
                    </Disclosure.Body>
                  </Disclosure.Content>
                </Disclosure>
              </>
            )}
          </RecordGroup>
        );
      })}
    </PanelSection>
  );
}

export function Notices({
  state,
  feedback,
  locale,
  t,
}: {
  state: DeliverablesState;
  feedback: RefObject<HTMLElement | null>;
  locale: string;
  t: Translate;
}) {
  const notice = state.notice;
  if (!notice && !state.transfer && !state.commands.length) return null;
  if (notice?.kind === "error" && !state.transfer && !state.commands.length)
    return <Notice status="danger">{failureText(notice.error, t)}</Notice>;
  return (
    <RecordGroup ref={feedback} tabIndex={-1} aria-live="polite">
      {notice?.kind === "error" && (
        <Notice status="danger">{failureText(notice.error, t)}</Notice>
      )}
      {notice?.kind === "canceled" && (
        <Metadata>
          {t("command.canceled", { action: commandLabel(notice.method, t) })}
        </Metadata>
      )}
      {notice?.kind === "save" && (
        <Metadata>
          {t(`save.${notice.result}`, { filename: notice.filename })}
        </Metadata>
      )}
      {notice?.kind === "command" && (
        <>
          <Metadata>
            {t("command.complete", { action: commandLabel(notice.method, t) })}
          </Metadata>
          {notice.asset && (
            <Button
              disabled={!!state.transfer}
              onClick={() => {
                if (notice.asset) void state.save(notice.asset);
              }}
              variant="ghost"
            >
              {t("export.savePrepared")}
            </Button>
          )}
          {notice.revision &&
            state.selection?.revision !== notice.revision.id && (
              <Button
                onClick={() => {
                  if (notice.revision)
                    state.open({
                      id: notice.revision.documentId,
                      revision: notice.revision.id,
                    });
                }}
                variant="ghost"
              >
                {t("command.openRevision")}
              </Button>
            )}
        </>
      )}
      {state.transfer && (
        <Toolbar label={t("transfer.title")}>
          <Metadata>
            {state.transfer.filename} ·{" "}
            {t("transfer.progress", {
              received: formatBytes(locale, state.transfer.received),
              total: formatBytes(locale, state.transfer.total),
            })}
          </Metadata>
          <Button
            disabled={state.transfer.received >= state.transfer.total}
            onClick={state.cancelTransfer}
            variant="ghost"
          >
            {t("transfer.cancel")}
          </Button>
        </Toolbar>
      )}
    </RecordGroup>
  );
}
