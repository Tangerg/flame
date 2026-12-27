import { useRef, useState, type RefObject } from "react";
import {
  codeLabels,
  failureText,
  OperationFailure,
  type Translate,
} from "@flame/component-sdk";
import {
  Button,
  Notice,
  CodeBlock,
  Disclosure,
  formatBytes,
  handoffFocus,
  Metadata,
  RecordBody,
  DialogPresence,
  Modal,
  RecordGroup,
  Toolbar,
} from "@flame/ui";
import { METHODS } from "../contracts/methods";
import type { CommandMethod } from "./types";
import type { DeliverablesState } from "./useDeliverables";

function commandError(error: unknown, t: Translate) {
  if (error instanceof OperationFailure) {
    switch (error.code) {
      case "suggestion_state":
      case "suggestion_not_found":
        return t("suggestions.changed");
      case "thread_capacity":
        return t("comments.full");
      case "thread_conflict":
      case "thread_state":
        return t("comments.changed");
      case "thread_not_found":
        return t("comments.missing");
    }
  }
  return failureText(error, t);
}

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
  [METHODS.suggest]: "suggestions.history",
  [METHODS.settle]: "suggestions.decide",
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

type RecoveryState = Pick<DeliverablesState, "commands" | "recover" | "retire">;

function CommandRecovery({
  state,
  command,
  content,
  t,
}: {
  state: RecoveryState;
  command: RecoveryState["commands"][number];
  content: RefObject<HTMLElement | null>;
  t: Translate;
}) {
  const action = commandLabel(command.method, t);
  return (
    <RecordGroup aria-label={action}>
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
                handoffFocus(event.currentTarget, content.current);
                void state.recover(command.id, command.method);
              }}
              variant="tertiary"
              size="sm"
            >
              {t("command.recover")}
            </Button>
            <Button
              onClick={(event) => {
                handoffFocus(event.currentTarget, content.current);
                void state.retire(command.id, command.method);
              }}
              variant="ghost"
              size="sm"
            >
              {t("command.retire")}
            </Button>
          </Toolbar>
          <Disclosure summary={t("common.technicalDetails")}>
            <CodeBlock
              label={t("common.technicalDetails")}
              labels={codeLabels(t, t("common.copyDetails"))}
            >
              {JSON.stringify(
                {
                  idempotencyKey: command.id,
                  method: command.method,
                  error: command.error && failureText(command.error.cause, t),
                },
                null,
                2,
              )}
            </CodeBlock>
          </Disclosure>
        </>
      )}
    </RecordGroup>
  );
}

export function PendingCommands({
  state,
  body,
  t,
}: {
  state: RecoveryState;
  body: RefObject<HTMLElement | null>;
  t: Translate;
}) {
  const [opener, setOpener] = useState<HTMLElement>();
  const content = useRef<HTMLDivElement>(null);
  if (opener && !state.commands.length) setOpener(undefined);
  const unconfirmed = state.commands.filter(
    ({ state }) => state === "recoverable",
  );
  return (
    <>
      {unconfirmed.length ? (
        <Notice
          status="warning"
          action={{
            label: t("command.details"),
            onClick: (event) => setOpener(event.currentTarget),
          }}
        >
          {unconfirmed.length === 1 &&
            commandLabel(unconfirmed[0]!.method, t) + " · "}
          {t("command.unknown")}
        </Notice>
      ) : state.commands.length ? (
        <Metadata role="status">{t("command.running")}</Metadata>
      ) : null}
      <DialogPresence>
        {opener && state.commands.length > 0 && (
          <Modal
            open
            onOpenChange={(open) => {
              if (!open) setOpener(undefined);
            }}
          >
            <Modal.Backdrop>
              <Modal.Container
                size="md"
                initialFocus={content}
                finalFocus={() =>
                  opener.isConnected ? opener : (body.current ?? false)
                }
              >
                <Modal.Dialog>
                  <Modal.CloseTrigger aria-label={t("common.close")} />
                  <Modal.Header>
                    <Modal.Heading>{t("command.title")}</Modal.Heading>
                  </Modal.Header>
                  <Modal.Body ref={content} tabIndex={0}>
                    <RecordGroup>
                      <RecordBody>{t("command.help")}</RecordBody>
                      {state.commands.map((command) => (
                        <CommandRecovery
                          key={command.id}
                          state={state}
                          command={command}
                          content={content}
                          t={t}
                        />
                      ))}
                    </RecordGroup>
                  </Modal.Body>
                </Modal.Dialog>
              </Modal.Container>
            </Modal.Backdrop>
          </Modal>
        )}
      </DialogPresence>
    </>
  );
}

export function Notices({
  state,
  locale,
  t,
}: {
  state: DeliverablesState;
  locale: string;
  t: Translate;
}) {
  const notice = state.notice;
  if (!notice && !state.transfer) return null;
  if (notice?.kind === "error" && !state.transfer)
    return <Notice status="danger">{commandError(notice.error, t)}</Notice>;
  return (
    <RecordGroup aria-live="polite">
      {notice?.kind === "error" && (
        <Notice status="danger">{commandError(notice.error, t)}</Notice>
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
            {notice.method === METHODS.review
              ? t("review.recorded")
              : t("command.complete", {
                  action: commandLabel(notice.method, t),
                })}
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
