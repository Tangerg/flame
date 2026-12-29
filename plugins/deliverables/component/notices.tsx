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
  ReaderDialog,
  ProgressBar,
  RecordGroup,
  Toolbar,
} from "@flame/ui";
import { METHODS } from "../contracts/methods";
import { previewSetup } from "./capabilities";
import { Source } from "./provenance";
import type { CommandFailure, CommandMethod } from "./types";
import type { DeliverablesState } from "./useDeliverables";

const refusalCode = (error: unknown) =>
  error instanceof OperationFailure ? error.code : undefined;

function commandError(error: unknown, t: Translate) {
  switch (refusalCode(error)) {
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
    default:
      return failureText(error, t);
  }
}

type ErrorContext = Pick<DeliverablesState, "catalog" | "locale" | "selection">;

function engineHelp(
  { error, method, subject }: CommandFailure,
  state: ErrorContext,
  t: Translate,
) {
  switch (refusalCode(error)) {
    case "engine_not_configured":
      if (method === METHODS.recalculate) return t("preview.setupCalculation");
      return previewSetup(
        state.catalog?.engines,
        subject?.format === "pdf",
        state.locale,
        t,
      );
    case "engine_configuration":
      return t("preview.checkPaths");
    case "engine_unavailable":
      return t("preview.unavailable");
    case "engine_busy":
      return t("preview.busy");
    case "engine_timeout":
      return t("preview.timeout");
    default:
      return undefined;
  }
}

function CommandError({
  notice,
  state,
  t,
}: {
  notice: CommandFailure;
  state: ErrorContext;
  t: Translate;
}) {
  const { error, subject } = notice;
  const help = engineHelp(notice, state, t);
  return (
    <>
      <Notice
        status="danger"
        title={
          subject?.id &&
          subject.id !== state.selection?.id && <bdi>{subject.title}</bdi>
        }
      >
        {help ?? commandError(error, t)}
      </Notice>
      {help && (
        <Source
          label={t("common.technicalDetails")}
          value={failureText(error, t)}
        />
      )}
    </>
  );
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

export type DialogNoticeState = ErrorContext &
  Pick<DeliverablesState, "commands" | "notice">;

export function DialogNotice({
  state,
  t,
}: {
  state: DialogNoticeState;
  t: Translate;
}) {
  const [previous] = useState(state.notice);
  if (state.commands.some((command) => command.state === "recoverable")) {
    return <Notice status="warning">{t("command.recoverAfterClose")}</Notice>;
  }
  if (state.notice?.kind === "error" && state.notice !== previous) {
    return <CommandError notice={state.notice} state={state} t={t} />;
  }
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
          <ReaderDialog
            open
            title={t("command.title")}
            closeLabel={t("common.close")}
            onClose={() => setOpener(undefined)}
            bodyRef={content}
            finalFocus={() =>
              opener.isConnected ? opener : (body.current ?? false)
            }
          >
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
          </ReaderDialog>
        )}
      </DialogPresence>
    </>
  );
}

export function Notices({
  state,
  t,
}: {
  state: DeliverablesState;
  t: Translate;
}) {
  const { notice, transfer, locale } = state;
  if (!notice && !transfer) return null;
  if (notice?.kind === "asset" && !transfer) {
    const failed = "error" in notice;
    return (
      <Notice
        status={failed ? "danger" : "default"}
        title={notice.filename}
        action={{
          label: t(failed ? "common.retry" : "common.save"),
          onClick: () => void state.save(notice),
        }}
      >
        {failed ? failureText(notice.error, t) : t("export.ready")}
      </Notice>
    );
  }
  const error = notice?.kind === "error" && (
    <CommandError notice={notice} state={state} t={t} />
  );
  if (error && !transfer) return error;
  return (
    <RecordGroup aria-live="polite">
      {error}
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
          <Metadata>{t(notice.message)}</Metadata>
          {notice.revision &&
            state.selection?.revision !== notice.revision.id && (
              <Button
                onClick={() => {
                  if (notice.revision) {
                    state.open({
                      id: notice.revision.documentId,
                      revision: notice.revision.id,
                    });
                  }
                }}
                variant="ghost"
              >
                {t("command.openRevision")}
              </Button>
            )}
        </>
      )}
      {transfer && (
        <Notice
          title={transfer.filename}
          aria-live="off"
          action={
            transfer.received < transfer.total
              ? {
                  label: t("transfer.cancel"),
                  onClick: state.cancelTransfer,
                }
              : undefined
          }
        >
          {t("transfer.progress", {
            received: formatBytes(locale, transfer.received),
            total: formatBytes(locale, transfer.total),
          })}
          <ProgressBar
            aria-label={t("transfer.title")}
            value={transfer.received}
            max={transfer.total}
          />
        </Notice>
      )}
    </RecordGroup>
  );
}
