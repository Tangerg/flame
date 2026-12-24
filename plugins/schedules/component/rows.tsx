import { useRef, useState, type ReactNode } from "react";
import { useSessionOpener, type WorkbenchContext } from "@flame/component-sdk";
import { Ellipsis } from "@flame/icons/react";
import {
  Button,
  ConfirmDialog,
  Facts,
  ListRow,
  Dropdown,
  Icon,
  Disclosure,
  Notice,
  RecordBody,
  RecordExcerpt,
  RecordMeta,
  RecordSummary,
} from "@flame/ui";
import { type Schedule } from "./types";
import { type ScheduleState } from "./useSchedules";

export function ScheduleDeletion({
  t,
  item,
  feedback,
  command,
  busy,
  resolveOpener,
  cancelTask,
  deleteConfirmed,
}: Pick<
  ScheduleState,
  "t" | "command" | "busy" | "resolveOpener" | "cancelTask" | "deleteConfirmed"
> & { item: Schedule; feedback: ReactNode }) {
  return (
    <ConfirmDialog
      open
      title={t("delete.title", { name: item.title || t("untitled") })}
      description={t("delete.description")}
      confirmLabel={t("common.delete")}
      cancelLabel={t("common.cancel")}
      destructive
      isPending={!!command && !command.recovering}
      disabled={busy}
      finalFocus={resolveOpener}
      onConfirm={deleteConfirmed}
      onCancel={cancelTask}
    >
      {feedback}
    </ConfirmDialog>
  );
}

export function ScheduleRow({
  t,
  dateTime,
  item,
  busy,
  command,
  runNow,
  editSchedule,
  toggleEnabled,
  confirmDeletion,
  context,
}: Pick<
  ScheduleState,
  | "t"
  | "dateTime"
  | "busy"
  | "command"
  | "runNow"
  | "editSchedule"
  | "toggleEnabled"
  | "confirmDeletion"
> & { item: Schedule; context: WorkbenchContext }) {
  const title = item.title || t("untitled");
  const actionsLabel = t("actions.more", { name: title });
  const actionsTrigger = useRef<HTMLButtonElement>(null);
  const nextRunAt = item.nextRunAt;
  const progress =
    command?.row?.id === item.id ? command.row.progress : undefined;
  const { provider, model, reasoningEffort } = item.modelSelection;
  const [expanded, setExpanded] = useState(false);
  const lastSession = item.latestRun?.sessionId;
  const { open, failure } = useSessionOpener(context, t);
  return (
    <ListRow>
      <Disclosure open={expanded} onOpenChange={setExpanded}>
        <Disclosure.Heading>
          <Disclosure.Trigger>
            <RecordSummary
              title={title}
              // Enabled is the resting state; only a paused schedule needs a word.
              status={
                (progress || nextRunAt === undefined) && (
                  <RecordMeta>{progress ?? t("status.disabled")}</RecordMeta>
                )
              }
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
                  {item.instructions && !expanded && (
                    <RecordExcerpt lines={1}>{item.instructions}</RecordExcerpt>
                  )}
                </>
              }
            />
            <Disclosure.Indicator />
          </Disclosure.Trigger>
          <Dropdown>
            <Button
              ref={actionsTrigger}
              aria-label={actionsLabel}
              disabled={busy}
              focusableWhenDisabled
              variant="ghost"
              isIconOnly
            >
              <Icon glyph={Ellipsis} />
            </Button>
            <Dropdown.Popover placement="bottom end" aria-label={actionsLabel}>
              <Dropdown.Menu>
                <Dropdown.Item onClick={() => runNow(item)}>
                  {t("action.runNow")}
                </Dropdown.Item>
                <Dropdown.Item
                  onClick={() => editSchedule(item, actionsTrigger.current!)}
                >
                  {t("common.edit")}
                </Dropdown.Item>
                <Dropdown.Item onClick={() => toggleEnabled(item)}>
                  {nextRunAt === undefined
                    ? t("action.enable")
                    : t("action.disable")}
                </Dropdown.Item>
                {open && lastSession && (
                  <Dropdown.Item onClick={() => open(lastSession)}>
                    {t("action.openLastSession")}
                  </Dropdown.Item>
                )}
                <Dropdown.Item
                  variant="danger"
                  onClick={() => confirmDeletion(item, actionsTrigger.current!)}
                >
                  {t("common.delete")}
                </Dropdown.Item>
              </Dropdown.Menu>
            </Dropdown.Popover>
          </Dropdown>
        </Disclosure.Heading>
        <Disclosure.Content>
          <Disclosure.Body>
            {item.instructions && <RecordBody>{item.instructions}</RecordBody>}
            <Facts
              values={[
                [t("fact.cron"), item.cron],
                [t("fact.timeZone"), item.timeZone],
                [t("fact.workspace"), item.cwd || t("runtimeDefault")],
                [
                  t("field.model"),
                  provider && model
                    ? `${provider}/${model}`
                    : t("runtimeDefault"),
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
          </Disclosure.Body>
        </Disclosure.Content>
      </Disclosure>
      {failure && failure.sessionId === lastSession && (
        <Notice status="warning">{failure.text}</Notice>
      )}
    </ListRow>
  );
}

/** What came of the last command: beside the dialog that sent it, or above the list. */
export function ScheduleFeedback({
  t,
  outcome,
  command,
  pending,
  reconcile,
  edit,
  context,
}: Pick<
  ScheduleState,
  "t" | "outcome" | "command" | "pending" | "reconcile" | "edit"
> & { context: WorkbenchContext }) {
  const { open, opening, failure } = useSessionOpener(context, t);
  if (pending || command?.recovering)
    return (
      <Notice
        status="warning"
        title={t("common.commandUnknown")}
        action={{
          label: t("common.checkResult"),
          onClick: () => pending && reconcile(pending.idempotencyKey),
          isPending: command?.recovering,
        }}
      >
        {outcome?.kind === "problem" && outcome.text}
      </Notice>
    );
  if (outcome?.kind === "started") {
    const { sessionId } = outcome;
    return failure?.sessionId === sessionId ? (
      <Notice status="warning">{failure.text}</Notice>
    ) : (
      <Notice
        status="success"
        action={
          open && {
            label: t("common.openSession"),
            onClick: () => open(sessionId),
            isPending: opening,
          }
        }
      >
        {t("notice.started")}
      </Notice>
    );
  }
  // The editor marks the field a refusal is about.
  if (outcome?.kind === "problem" && !(edit && outcome.field))
    return <Notice status="danger">{outcome.text}</Notice>;
  return null;
}
