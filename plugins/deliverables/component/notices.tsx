import { useRef, useState, type RefObject } from "react";
import {
  codeLabels,
  failureText,
  OperationFailure,
  settingsAction,
  type Translate,
} from "@flame/component-sdk";
import {
  Announcement,
  SourceDetails,
  Button,
  Notice,
  handoffFocus,
  Metadata,
  RecordBody,
  DialogPresence,
  ReaderDialog,
  TransferProgress,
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
    case "archive_capacity":
      return t("command.full");
    case "revision_conflict":
      return t("command.outdated");
    case "invalid_restore":
      return t("history.same");
    default:
      return failureText(error, t);
  }
}

type ErrorContext = Pick<
  DeliverablesState,
  "catalog" | "context" | "locale" | "selection"
>;

// The programs that work on documents are among the plugin's own settings.
function missesTool(error: unknown) {
  const code = refusalCode(error);
  return code === "engine_not_configured" || code === "engine_configuration";
}

function commandHelp(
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
    case "format_platform":
      return t("preview.unavailable");
    case "engine_busy":
    case "formats_busy":
      return t("preview.busy");
    case "engine_timeout":
    case "format_timeout":
      return t("preview.timeout");
    case "invalid_native":
      return method === METHODS.import ? t("import.unreadable") : undefined;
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
  const help = commandHelp(notice, state, t);
  return (
    <>
      <Notice
        status="danger"
        title={
          subject?.id &&
          subject.id !== state.selection?.id && <bdi>{subject.title}</bdi>
        }
        action={
          missesTool(error)
            ? settingsAction(state.context, "configuration", t)
            : undefined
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
          <SourceDetails
            summary={t("common.technicalDetails")}
            labels={codeLabels(t, t("common.copyDetails"))}
            language="json"
          >
            {() =>
              JSON.stringify(
                {
                  idempotencyKey: command.id,
                  method: command.method,
                  error: command.error && failureText(command.error.cause, t),
                },
                null,
                2,
              )
            }
          </SourceDetails>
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
      {unconfirmed.length > 0 && (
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
      )}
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
  covered,
  t,
}: {
  state: DeliverablesState;
  /** A dialog in front of the page reports its own errors. */
  covered: boolean;
  t: Translate;
}) {
  const { notice, transfer, locale } = state;
  const result = notice?.kind === "command" ? notice : undefined;
  const elsewhere =
    result?.revision && result.revision.id !== state.selection?.revision
      ? result.revision
      : undefined;
  const failed = notice?.kind === "asset" && "error" in notice;
  return (
    <>
      <Announcement>{result && !elsewhere && t(result.message)}</Announcement>
      {result && elsewhere && (
        <Notice
          action={{
            label: t("command.openRevision"),
            onClick: () =>
              state.open({
                id: elsewhere.documentId,
                revision: elsewhere.id,
              }),
          }}
        >
          {t(result.message)}
        </Notice>
      )}
      {notice?.kind === "error" && !covered && (
        <CommandError notice={notice} state={state} t={t} />
      )}
      {notice?.kind === "asset" && !transfer && (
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
      )}
      {notice?.kind === "canceled" && (
        <Metadata role="status">
          {t("command.canceled", { action: commandLabel(notice.method, t) })}
        </Metadata>
      )}
      {notice?.kind === "save" && (
        <Metadata role="status">
          {t(`save.${notice.result}`, { filename: notice.filename })}
        </Metadata>
      )}
      {transfer && (
        <TransferProgress
          {...transfer}
          locale={locale}
          label={t("transfer.title")}
          formatAmount={(values) => t("transfer.progress", values)}
          cancel={{
            label: t("transfer.cancel"),
            onClick: state.cancelTransfer,
          }}
        />
      )}
    </>
  );
}
