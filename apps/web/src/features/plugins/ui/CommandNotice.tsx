import { isErrorType } from "@flame/runtime-client";
import { Notice, type NoticeAction, type NoticeDismissal } from "@flame/ui";
import type { CommandState } from "@/features/plugins/application/trackedCommands";
import { useT } from "@/lib/i18n/index";
import { failureText } from "@/lib/rpcErrors";

/** What became of a command that has not worked. */
export function CommandNotice({
  command,
  title,
  remedy,
  dismiss,
}: {
  command: CommandState | undefined;
  /** Names what was refused, where nothing around it does. */
  title?: string;
  /** The way on from a refusal. */
  remedy?: NoticeAction;
  /** Puts a refusal aside. */
  dismiss?: NoticeDismissal;
}) {
  const t = useT();
  if (command?.phase === "refused") {
    return (
      <Notice status="danger" title={title} action={remedy} dismiss={dismiss}>
        {isErrorType(command.error, "version_conflict")
          ? t("plugins.refused.changed")
          : failureText(t, command.error, t("common.failed"))}
      </Notice>
    );
  }
  if (command?.phase !== "unanswered") return null;
  return (
    <Notice
      status="warning"
      title={t("common.commandUnknown")}
      action={{
        label: t("common.checkResult"),
        onClick: command.check,
        isPending: command.isChecking,
      }}
    >
      {failureText(t, command.error, t("common.failed"))}
    </Notice>
  );
}
