import { type Translate } from "@flame/component-sdk";
import { Button, Disclosure, Metadata, RecordBody, useCopy } from "@flame/ui";
import {
  type CommandIntent,
  type CommandState,
  type Notice,
  type SkillRecord,
  type SkillSnapshot,
} from "./types";
import { type SkillsState } from "./useSkills";

function commandLabel(intent: CommandIntent, t: Translate) {
  return t(`command.${intent.action}`, { name: intent.name });
}

function noticeText(notice: Notice, t: Translate) {
  switch (notice.kind) {
    case "completed":
      return t("notice.completed", { label: commandLabel(notice.intent, t) });
    case "revisionConflict":
      return t("notice.revisionConflict");
    case "failure":
      return notice.detail;
  }
}

export function SkillCommandFeedback({
  command,
  notice,
  reconcile,
  t,
}: Pick<SkillsState, "command" | "notice" | "reconcile" | "t">) {
  return (
    <>
      {notice && <p role="status">{noticeText(notice, t)}</p>}
      {command && (
        <section aria-label={t("command.status.label")}>
          <p role={command.phase === "uncertain" ? "alert" : "status"}>
            {command.phase === "uncertain"
              ? t("command.uncertain")
              : t("command.pending", {
                  label: commandLabel(command.command.intent, t),
                })}
          </p>
          {command.phase === "uncertain" && (
            <>
              <RecordBody>{command.error}</RecordBody>
              <Metadata>
                {t("command.original", {
                  key: command.command.promise.idempotencyKey,
                })}
              </Metadata>
              <Button onClick={reconcile} variant="ghost">
                {t("command.reconcile")}
              </Button>
            </>
          )}
        </section>
      )}
    </>
  );
}

export function SkillReadStatus({
  opened,
  read,
  snapshot,
  skillDocument,
  target,
  observationError,
  t,
}: Pick<
  SkillsState,
  | "opened"
  | "read"
  | "snapshot"
  | "skillDocument"
  | "target"
  | "observationError"
  | "t"
>) {
  const catalogError = !opened ? read.error : undefined;
  const retained = opened ? Boolean(skillDocument) : Boolean(snapshot);
  const readDetail = catalogError?.detail ?? opened?.error;
  const manualUpdates = Boolean(retained && !readDetail && observationError);
  const diagnostic =
    readDetail ?? (manualUpdates ? observationError : undefined);
  const copy = useCopy(diagnostic ?? "", t("common.technicalDetails"));
  return (
    <>
      {!opened && read.loading && <p role="status">{t("reading")}</p>}
      {catalogError?.kind === "unavailable" ? (
        <p role="status">
          {t("read.unavailable")} {t("read.connection")}
          {snapshot && ` ${t("read.retained")}`}
        </p>
      ) : catalogError ? (
        <p role="alert">
          {t(`read.error.${target}`)} {t("read.retry")}
          {snapshot && ` ${t("read.retained")}`}
        </p>
      ) : null}
      {opened?.loading && (
        <p role="status">
          {t("document.reading", { name: opened.skill.name })}
        </p>
      )}
      {opened?.error && (
        <p role="alert">
          {t(skillDocument ? "document.error.refresh" : "document.error.read", {
            name: opened.skill.name,
          })}
        </p>
      )}
      {opened?.error && skillDocument && (
        <Metadata>
          {t("document.retained", { name: opened.skill.name })}
        </Metadata>
      )}
      {manualUpdates && (
        <Metadata role="status">{t("observation.error")}</Metadata>
      )}
      {diagnostic && (
        <Disclosure>
          <Disclosure.Heading>
            <Disclosure.Trigger>
              {t("common.technicalDetails")}
              <Disclosure.Indicator />
            </Disclosure.Trigger>
          </Disclosure.Heading>
          <Disclosure.Content>
            <Disclosure.Body>
              <RecordBody>{diagnostic}</RecordBody>
              <div>
                <Button onClick={copy} variant="ghost" size="sm">
                  {t("common.copyDetails")}
                </Button>
              </div>
            </Disclosure.Body>
          </Disclosure.Content>
        </Disclosure>
      )}
    </>
  );
}

// Archive and restore feedback sits on the row it concerns while that row is listed.
export function feedbackRowName(
  command: CommandState | undefined,
  notice: Notice | undefined,
  snapshot: SkillSnapshot | undefined,
  matching: readonly SkillRecord[],
): string | undefined {
  const intent = command?.command.intent ?? notice?.intent;
  if (intent?.action !== "archive" && intent?.action !== "restore") return;
  if (snapshot?.type !== "library") return;
  return matching.some((item) => item.name === intent.name)
    ? intent.name
    : undefined;
}
