import {
  failureText,
  isErrorType,
  ResultCheck,
  type Translate,
  type WorkbenchContext,
} from "@flame/component-sdk";
import { Notice, type NoticeAction } from "@flame/ui";
import type { Command } from "./settings";

const CHANGED = ["source_changed", "version_conflict"] as const;

/** What became of a command that has not worked. */
export function CommandFeedback({
  context,
  command,
  title,
  onSettled,
  finalFocus,
  t,
}: {
  context: WorkbenchContext;
  command: Command | undefined;
  title?: string;
  /** An unanswered command turned out to have worked. */
  onSettled?(): void;
  finalFocus?: NoticeAction["finalFocus"];
  t: Translate;
}) {
  if (command?.phase === "refused") {
    const { error } = command;
    return (
      <Notice status="danger" title={title}>
        {CHANGED.some((type) => isErrorType(error, type))
          ? t("providers.refused.changed")
          : failureText(error, t)}
      </Notice>
    );
  }
  if (command?.phase !== "unknown") return null;
  return (
    <ResultCheck
      title={title}
      t={t}
      error={command.error}
      checking={command.isChecking}
      finalFocus={finalFocus}
      check={async () => {
        if (await command.check(context)) onSettled?.();
      }}
    />
  );
}
