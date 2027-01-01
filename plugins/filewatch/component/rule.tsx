import * as stylex from "@stylexjs/stylex";
import type { ReactNode, Ref } from "react";
import {
  confirmationIssue,
  settingsAction,
  useSessionOpener,
  type Translate,
  type WorkbenchContext,
} from "@flame/component-sdk";
import {
  Button,
  ConfirmDialog,
  type ConfirmDialogProps,
  Facts,
  Link,
  Notice,
  RecordExcerpt,
  RecordGroup,
  RecordHeading,
  RecordMeta,
  vocab,
} from "@flame/ui";
import type {
  FileWatchRead,
  FileWatchState,
  Task,
  Trigger,
} from "./useFileWatch";

export function Paths({ paths }: { paths: readonly string[] }) {
  return paths.map((path) => (
    <span key={path} {...stylex.props(vocab.mono)} style={{ display: "block" }}>
      {path}
    </span>
  ));
}

function Conversation({
  t,
  trigger: { targetSessionId, provider, model },
  current,
  title,
  open,
}: {
  t: Translate;
  trigger: Trigger;
  current: string | undefined;
  title: FileWatchRead["session"];
  open: ReturnType<typeof useSessionOpener>["open"];
}) {
  if (!targetSessionId) {
    return (
      <>
        {t("session.new")}
        <span {...stylex.props(vocab.muted)}>
          {" "}
          {provider}/{model}
        </span>
      </>
    );
  }
  if (targetSessionId === current) return t("session.current");
  if (title === null) {
    return <span {...stylex.props(vocab.warning)}>{t("session.deleted")}</span>;
  }
  const name = title || t("common.untitledSession");
  return open ? (
    <Link
      render={<button type="button" />}
      onClick={() => open(targetSessionId)}
    >
      {name}
      <Link.Icon />
    </Link>
  ) : (
    name
  );
}

export function Rule({
  t,
  context,
  read: { settings, status, session },
  trigger,
  busy,
  mainRef,
  onEdit,
  onStop,
  onRearm,
}: {
  t: Translate;
  context: WorkbenchContext;
  read: FileWatchRead;
  trigger: Trigger;
  busy: boolean;
  mainRef: Ref<HTMLButtonElement>;
  onEdit(opener: HTMLElement): void;
  onStop(opener: HTMLElement): void;
  onRearm(): void;
}) {
  const { open, failure } = useSessionOpener(context, t);
  const inactive = status.phase === "inactive";
  const applying =
    !inactive && String(status.revision) !== String(settings.revision);
  const failed = !applying && status.phase === "failed";
  return (
    <RecordGroup>
      <RecordHeading
        title={trigger.title}
        status={
          !inactive &&
          !failed && (
            <RecordMeta>
              {t(applying ? "state.applying" : "state.watching")}
            </RecordMeta>
          )
        }
        description={<RecordExcerpt>{trigger.instructions}</RecordExcerpt>}
        controls={
          <>
            <Button
              ref={mainRef}
              variant="tertiary"
              disabled={busy}
              focusableWhenDisabled
              onClick={(event) => onEdit(event.currentTarget)}
            >
              {t("common.edit")}
            </Button>
            <Button
              variant="tertiary"
              disabled={busy}
              focusableWhenDisabled
              onClick={(event) => onStop(event.currentTarget)}
            >
              {t("stop")}
            </Button>
          </>
        }
      />
      {inactive && (
        <Notice status="warning" action={settingsAction(context, "plugin", t)}>
          {t("inactive")}
        </Notice>
      )}
      {failed && (
        <Notice
          status="danger"
          title={t("failed")}
          action={{ label: t("rearm"), onClick: onRearm, disabled: busy }}
        >
          {status.error}
        </Notice>
      )}
      {status.dispatchError && (
        <Notice title={t("waiting")}>{status.dispatchError}</Notice>
      )}
      <Facts
        layout="rows"
        values={[
          [t("paths"), <Paths paths={trigger.paths} />],
          [
            t("session"),
            <Conversation
              t={t}
              trigger={trigger}
              current={context.sessionId}
              title={session}
              open={open}
            />,
          ],
          [
            t("folder"),
            trigger.workspace === context.workspace?.hostPath ? null : (
              <Paths paths={[trigger.workspace]} />
            ),
          ],
        ]}
      />
      {failure && <Notice status="warning">{failure.text}</Notice>}
    </RecordGroup>
  );
}

export function StopConfirmation({
  t,
  task,
  feedback,
  watch: { busy, running, cancel, reading, conflict, configure },
  finalFocus,
}: {
  t: Translate;
  task: Extract<Task, { kind: "stop" }>;
  feedback: ReactNode;
  watch: FileWatchState;
  finalFocus: ConfirmDialogProps["finalFocus"];
}) {
  const current = reading.value?.settings;
  return (
    <ConfirmDialog
      open
      title={t("stop.title", { title: task.title })}
      description={t("stop.description")}
      confirmLabel={t("stop")}
      cancelLabel={t("common.cancel")}
      destructive
      isPending={running}
      disabled={busy}
      invalidated={
        !busy &&
        confirmationIssue(
          t,
          task.revision,
          current?.trigger && current.revision,
          conflict,
        )
      }
      feedback={feedback}
      finalFocus={finalFocus}
      onConfirm={() => configure(task.revision)}
      onCancel={cancel}
    />
  );
}
