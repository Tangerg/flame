import { useRef, useState, useTransition, type ReactNode } from "react";
import { failureText, type ComponentContext } from "@flame/component-sdk";
import { Ellipsis } from "@flame/icons/react";
import {
  Button,
  Facts,
  ListRow,
  Metadata,
  Dropdown,
  Icon,
  Disclosure,
  RecordBody,
  RecordExcerpt,
  RecordHeading,
  Chip,
  AlertDialog,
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
    <AlertDialog
      open
      onOpenChange={(open) => {
        if (!open) cancelTask();
      }}
    >
      <AlertDialog.Backdrop
        isDismissable={!busy}
        isKeyboardDismissDisabled={!!busy}
      >
        <AlertDialog.Container
          size="sm"
          initialFocus={deleteCancel}
          finalFocus={resolveOpener}
        >
          <AlertDialog.Dialog>
            <AlertDialog.CloseTrigger
              aria-label={t("delete.close")}
              disabled={!!busy}
            />
            <AlertDialog.Header>
              <AlertDialog.Icon status="danger" />
              <AlertDialog.Heading>
                {t("delete.title", { name: item.title || item.id })}
              </AlertDialog.Heading>
            </AlertDialog.Header>
            <AlertDialog.Body>
              <AlertDialog.Description>
                {t("delete.description")}
              </AlertDialog.Description>
            </AlertDialog.Body>
            <AlertDialog.Footer>
              <Button
                ref={deleteCancel}
                variant="tertiary"
                disabled={busy}
                onClick={cancelTask}
              >
                {t("cancel")}
              </Button>
              <Button
                disabled={busy}
                onClick={deleteConfirmed}
                variant="danger"
              >
                {t("delete.confirm")}
              </Button>
            </AlertDialog.Footer>
          </AlertDialog.Dialog>
        </AlertDialog.Container>
      </AlertDialog.Backdrop>
    </AlertDialog>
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
> & {
  item: Schedule;
  openSession: ComponentContext["openSession"];
  signal: AbortSignal;
}) {
  const title = item.title || t("untitled");
  const actionsLabel = t("actions.more", { name: title });
  const actionsTrigger = useRef<HTMLButtonElement>(null);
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
          <Dropdown>
            <Button
              ref={actionsTrigger}
              aria-label={actionsLabel}
              disabled={disabled}
              variant="ghost"
              isIconOnly
            >
              <Icon glyph={Ellipsis} />
            </Button>
            <Dropdown.Popover
              placement="bottom end"
              aria-label={actionsLabel}
              finalFocus={
                command?.method === METHODS.runNow ? feedbackElement : undefined
              }
            >
              <Dropdown.Menu>
                <Dropdown.Item onClick={() => runNow(item)}>
                  {t("action.runNow")}
                </Dropdown.Item>
                <Dropdown.Item
                  onClick={() => editSchedule(item, actionsTrigger.current!)}
                >
                  {t("action.edit")}
                </Dropdown.Item>
                <Dropdown.Item onClick={() => toggleEnabled(item)}>
                  {nextRunAt === undefined
                    ? t("action.enable")
                    : t("action.disable")}
                </Dropdown.Item>
                <Dropdown.Item
                  variant="danger"
                  onClick={() => confirmDeletion(item, actionsTrigger.current!)}
                >
                  {t("action.delete")}
                </Dropdown.Item>
              </Dropdown.Menu>
            </Dropdown.Popover>
          </Dropdown>
        }
        // Enabled is the resting state; only a paused schedule needs a word.
        status={
          nextRunAt === undefined ? (
            <Chip>{t("status.disabled")}</Chip>
          ) : undefined
        }
      />
      <Disclosure>
        <Disclosure.Heading>
          <Disclosure.Trigger>
            {t("details.title")}
            <Disclosure.Indicator />
          </Disclosure.Trigger>
        </Disclosure.Heading>
        <Disclosure.Content>
          <Disclosure.Body>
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
          </Disclosure.Body>
        </Disclosure.Content>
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
          <Metadata>
            {t("command.original", { key: pending.idempotencyKey })}
          </Metadata>
          <Button
            disabled={command !== undefined}
            onClick={() => reconcile(pending.idempotencyKey)}
            variant="tertiary"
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
  variant = "tertiary",
  size,
}: {
  sessionId: string;
  open: NonNullable<ComponentContext["openSession"]>;
  signal: AbortSignal;
  t: ScheduleState["t"];
  label?: string;
  variant?: "tertiary" | "ghost";
  size?: "sm";
}) {
  const [pending, startOpening] = useTransition();
  const [problem, setProblem] = useState<string>();
  return (
    <>
      <Button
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
        variant={variant}
        size={size}
        isPending={pending}
      >
        {label}
      </Button>
      {problem && <p role="alert">{problem}</p>}
    </>
  );
}
