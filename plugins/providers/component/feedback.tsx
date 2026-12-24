import {
  failureText,
  isErrorType,
  type Translate,
  type WorkbenchContext,
} from "@flame/component-sdk";
import { Notice } from "@flame/ui";
import type { Command } from "./settings";

const CHANGED = ["source_changed", "version_conflict"] as const;

/** What became of a command that has not worked. */
export function CommandFeedback({
  context,
  command,
  onSettled,
  t,
}: {
  context: WorkbenchContext;
  command: Command | undefined;
  /** An unanswered command turned out to have worked. */
  onSettled?(): void;
  t: Translate;
}) {
  if (command?.phase === "refused") {
    const { error } = command;
    return (
      <Notice status="danger">
        {CHANGED.some((type) => isErrorType(error, type))
          ? t("providers.refused.changed")
          : failureText(error, t)}
      </Notice>
    );
  }
  if (command?.phase !== "unknown") return null;
  return (
    <Notice
      status="warning"
      title={t("common.commandUnknown")}
      action={{
        label: t("common.checkResult"),
        onClick: async () => {
          if (await command.check(context)) onSettled?.();
        },
        isPending: command.isChecking,
      }}
    >
      {failureText(command.error, t)}
    </Notice>
  );
}
