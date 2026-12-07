import { useState, useTransition, type ReactNode } from "react";
import { failureText, type ComponentContext } from "@flame/component-sdk";
import {
  Badge,
  Button,
  Facts,
  ListRow,
  Metadata,
  ModalDialog,
  ActionMenu,
  Disclosure,
  RecordBody,
  RecordExcerpt,
  RecordHeading,
} from "@flame/ui";
import { type Schedule } from "./types";
import { type ScheduleState } from "./useSchedules";
import { METHODS } from "./methods";

export function ScheduleDeletion({
  t,
  item,
  feedback,
  busy,
  deleteCancel,
  resolveOpener,
  cancelTask,
  deleteConfirmed,
}: Pick<
  ScheduleState,
  | "t"
  | "busy"
  | "deleteCancel"
  | "resolveOpener"
  | "cancelTask"
  | "deleteConfirmed"
> & { item: Schedule; feedback: ReactNode }) {
  return (
    <ModalDialog
      open
      role="alertdialog"
      title={t("delete.title", { name: item.title || item.id })}
      description={t("delete.description")}
      closeLabel={t("delete.close")}
      size="sm"
      initialFocus={deleteCancel}
      finalFocus={resolveOpener}
      dismissible={!busy}
      onOpenChange={(open) => {
        if (!open) cancelTask();
      }}
      auxiliaryAction={feedback}
      footer={
        <>
          <Button
            ref={deleteCancel}
            variant="ghost"
            disabled={busy}
            onClick={cancelTask}
          >
            {t("cancel")}
          </Button>
          <Button
            variant="tonal"
            tone="negative"
            disabled={busy}
            onClick={deleteConfirmed}
          >
            {t("delete.confirm")}
          </Button>
        </>
      }
    />
  );
}

export function ScheduleRow({
  t,
  dateTime,
  item,
  disabled,
  command,
  feedbackElement,
  runNow,
  editSchedule,
  toggleEnabled,
  confirmDeletion,
  openSession,
  signal,
}: Pick<
  ScheduleState,
  | "t"
  | "dateTime"
  | "disabled"
  | "command"
  | "feedbackElement"
  | "runNow"
  | "editSchedule"
  | "toggleEnabled"
  | "confirmDeletion"
> & { item: Schedule; openSession: ComponentContext["openSession"]; signal: AbortSignal }) {
  const title = item.title || t("untitled");
  const nextRunAt = item.nextRunAt;
  const { provider, model, reasoningEffort } = item.modelSelection;
  return (
    <ListRow>
      <RecordHeading
        title={title}
        description={
          <>
            {nextRunAt !== undefined && (
              <span>
                {t("nextFiring.label")} ·{" "}
                <time dateTime={nextRunAt}>
                  {dateTime.format(new Date(nextRunAt))}
                </time>
              </span>
            )}
            {item.instructions && (
              <RecordExcerpt lines={1}>{item.instructions}</RecordExcerpt>
            )}
          </>
        }
        titleActions={
          <ActionMenu
            label={t("actions.more", { name: title })}
            disabled={disabled}
            finalFocus={
              command?.method === METHODS.runNow
                ? feedbackElement
                : undefined
            }
            items={[
              { label: t("action.runNow"), onSelect: () => runNow(item) },
              {
                label: t("action.edit"),
                onSelect: (opener) => editSchedule(item, opener),
              },
              {
                label:
                  nextRunAt === undefined ? t("action.enable") : t("action.disable"),
                onSelect: () => toggleEnabled(item),
              },
              {
                label: t("action.delete"),
                tone: "negative",
                onSelect: (opener) => confirmDeletion(item, opener),
              },
            ]}
          />
        }
        // Enabled is the resting state; only a paused schedule needs a word.
        status={
          nextRunAt === undefined ? (
            <Badge>{t("status.disabled")}</Badge>
          ) : undefined
        }
      />
      <Disclosure title={t("details.title")}>
        {item.instructions && <RecordBody>{item.instructions}</RecordBody>}
        <Facts
          values={[
            [t("fact.cron"), item.cron],
            [t("fact.timeZone"), item.timeZone],
            [t("fact.schedule"), item.id],
            [t("fact.revision"), String(item.revision)],
            [t("fact.workspace"), item.cwd || t("runtimeDefault")],
            [
              t("field.model"),
              provider && model ? `${provider}/${model}` : t("runtimeDefault"),
            ],
            [t("field.reasoning"), reasoningEffort || undefined],
            [
              t("fact.lastFiring"),
              item.latestRun !== undefined
                ? dateTime.format(new Date(item.latestRun.firedAt))
                : t("fact.neverFired"),
            ],
            [t("fact.created"), dateTime.format(new Date(item.createdAt))],
          ]}
        />
        {item.latestRun && openSession && (
          <OpenScheduledConversation
            key={item.latestRun.runId}
            sessionId={item.latestRun.sessionId}
            open={openSession}
            signal={signal}
            t={t}
            label={t("action.openLastSession")}
            variant="ghost"
            size="sm"
          />
        )}
      </Disclosure>
    </ListRow>
  );
}

export function ScheduleFeedback({
  t,
  notice,
  feedbackElement,
  command,
  pending,
  reconcile,
  openSession,
  signal,
}: Pick<
  ScheduleState,
  "t" | "notice" | "feedbackElement" | "command" | "pending" | "reconcile"
> & { openSession: ComponentContext["openSession"]; signal: AbortSignal }) {
  return (
    <section
      ref={feedbackElement}
      tabIndex={-1}
      data-focus-inset=""
      aria-label={t("command.status.label")}
    >
      {notice &&
        (typeof notice === "string" ? (
          <p role="status">{notice}</p>
        ) : (
          <>
            <p role="status">
              {t("notice.accepted", {
                run: notice.runId,
                session: notice.sessionId,
              })}
            </p>
            {openSession && (
              <OpenScheduledConversation
                key={notice.runId}
                sessionId={notice.sessionId}
                open={openSession}
                signal={signal}
                t={t}
              />
            )}
          </>
        ))}
      {command && (
        <p role="status">{t("command.progress", { label: command.label })}</p>
      )}
      {pending && (
        <>
          <p role="alert">{t("command.uncertain")}</p>
          <Metadata>{t("command.original", { key: pending.idempotencyKey })}</Metadata>
          <Button
            variant="soft"
            disabled={command !== undefined}
            onClick={() => reconcile(pending.idempotencyKey)}
          >
            {t("command.reconcile")}
          </Button>
        </>
      )}
    </section>
  );
}

function OpenScheduledConversation({
  sessionId,
  open,
  signal,
  t,
  label = t("notice.openSession"),
  variant = "soft",
  size,
}: {
  sessionId: string;
  open: NonNullable<ComponentContext["openSession"]>;
  signal: AbortSignal;
  t: ScheduleState["t"];
  label?: string;
  variant?: "soft" | "ghost";
  size?: "sm";
}) {
  const [pending, startOpening] = useTransition();
  const [problem, setProblem] = useState<string>();
  return (
    <>
      <Button
        variant={variant}
        size={size}
        pending={pending}
        onClick={() => {
          setProblem(undefined);
          startOpening(async () => {
            try {
              if ((await open(sessionId)) === "missing")
                setProblem(t("notice.sessionMissing"));
            } catch (error) {
              if (!signal.aborted) setProblem(failureText(error));
            }
          });
        }}
      >
        {label}
      </Button>
      {problem && <p role="alert">{problem}</p>}
    </>
  );
}
