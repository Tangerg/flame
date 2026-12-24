import * as stylex from "@stylexjs/stylex";
import { useRef, type ReactNode, type Ref, type RefObject } from "react";
import {
  useSessionOpener,
  type Translate,
  type WorkbenchContext,
} from "@flame/component-sdk";
import {
  AlertDialog,
  Button,
  Facts,
  Link,
  Notice,
  RecordExcerpt,
  RecordGroup,
  RecordHeading,
  RecordMeta,
  vocab,
} from "@flame/ui";
import type { FileWatchRead, FileWatchState, Trigger } from "./useFileWatch";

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
  title: FileWatchRead["conversation"];
  open: ReturnType<typeof useSessionOpener>["open"];
}) {
  if (!targetSessionId)
    return (
      <>
        {t("session.new")}
        <span {...stylex.props(vocab.muted)}>
          {" "}
          {provider}/{model}
        </span>
      </>
    );
  if (targetSessionId === current) return t("session.current");
  if (title === null)
    return <span {...stylex.props(vocab.warning)}>{t("session.deleted")}</span>;
  const name = title || t("session.untitled");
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
  read: { settings, status, conversation },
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
  const { open, failure } = useSessionOpener(context, t("session.missing"));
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
        actions={
          <>
            <Button
              ref={mainRef}
              variant="tertiary"
              disabled={busy}
              focusableWhenDisabled
              onClick={(event) => onEdit(event.currentTarget)}
            >
              {t("edit")}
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
      {inactive && <Notice status="warning">{t("inactive")}</Notice>}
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
              title={conversation}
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
  title,
  feedback,
  watch: { busy, running, checking, cancel },
  opener,
  onConfirm,
}: {
  t: Translate;
  title: string;
  feedback: ReactNode;
  watch: FileWatchState;
  opener: RefObject<HTMLElement | null>;
  onConfirm(): void;
}) {
  const cancelButton = useRef<HTMLButtonElement>(null);
  return (
    <AlertDialog open onOpenChange={(open) => !open && cancel()}>
      <AlertDialog.Backdrop
        isDismissable={!running}
        isKeyboardDismissDisabled={running}
      >
        <AlertDialog.Container
          size="sm"
          initialFocus={cancelButton}
          finalFocus={opener}
        >
          <AlertDialog.Dialog>
            <AlertDialog.CloseTrigger
              aria-label={t("stop.close")}
              disabled={running}
            />
            <AlertDialog.Header>
              <AlertDialog.Icon status="danger" />
              <AlertDialog.Heading>
                {t("stop.title", { title })}
              </AlertDialog.Heading>
            </AlertDialog.Header>
            <AlertDialog.Body>
              <AlertDialog.Description>
                {t("stop.description")}
              </AlertDialog.Description>
              {feedback}
            </AlertDialog.Body>
            <AlertDialog.Footer>
              <Button
                ref={cancelButton}
                variant="tertiary"
                disabled={running}
                onClick={cancel}
              >
                {t("cancel")}
              </Button>
              <Button
                variant="danger"
                disabled={busy}
                isPending={running && !checking}
                onClick={onConfirm}
              >
                {t("stop")}
              </Button>
            </AlertDialog.Footer>
          </AlertDialog.Dialog>
        </AlertDialog.Container>
      </AlertDialog.Backdrop>
    </AlertDialog>
  );
}
