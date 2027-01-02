import { useSyncExternalStore } from "react";
import {
  failureText,
  isVersionConflict,
  ResultCheck,
  type WorkbenchContext,
  type Translate,
} from "@flame/component-sdk";
import { Notice, type NoticeAction } from "@flame/ui";
import type { MCPSettings, Read } from "./settings";

export function ReadFailure({
  read,
  title,
  t,
  retry,
}: {
  read: Read<unknown> | undefined;
  title?: string;
  t: Translate;
  retry(): void;
}) {
  if (read?.phase !== "failed") return null;
  return (
    <Notice
      status="danger"
      title={title ?? (read.data !== undefined && t("common.outOfDate"))}
      action={{ label: t("common.retry"), onClick: retry }}
    >
      {failureText(read.error, t)}
    </Notice>
  );
}

/** What became of the last command on the resource. */
export function CommandFeedback({
  context,
  settings,
  resource,
  refusalTitle,
  title,
  t,
  onSettled,
  onDismiss,
  finalFocus,
}: {
  context: WorkbenchContext;
  settings: MCPSettings;
  resource: string;
  /** What the refused command did achieve. */
  refusalTitle?: string;
  title?: string;
  t: Translate;
  onSettled?(): void;
  onDismiss?(): void;
  finalFocus?: NoticeAction["finalFocus"];
}) {
  const state = useSyncExternalStore(settings.subscribe, settings.getSnapshot);
  const command = state.commands.get(resource);
  const feedback = state.feedback.get(resource);
  if (command?.phase === "unknown") {
    return (
      <ResultCheck
        title={title}
        t={t}
        error={command.error}
        checking={command.checking}
        finalFocus={finalFocus}
        check={async () => {
          if (
            (await settings.recover(context, resource)) &&
            !context.signal.aborted
          ) {
            onSettled?.();
          }
        }}
      />
    );
  }
  if (feedback?.kind === "error") {
    const { error } = feedback;
    return (
      <Notice
        status="danger"
        title={refusalTitle ?? title}
        dismiss={
          onDismiss && {
            label: t("common.close"),
            onClick: onDismiss,
            finalFocus,
          }
        }
      >
        {isVersionConflict(error)
          ? t("mcp.refused.changed")
          : failureText(error, t)}
      </Notice>
    );
  }
  if (feedback?.kind === "untested") {
    return <Notice status="warning">{t("mcp.test.needsSaved")}</Notice>;
  }
  if (!feedback) return null;
  const { problem, toolCount } = feedback.status;
  if (problem) {
    return <Notice status="danger">{t(`mcpStatus.${problem.code}`)}</Notice>;
  }
  return (
    <Notice status="success" title={t("mcp.connectionOk")}>
      {toolCount !== undefined && t("mcp.toolCount", { count: toolCount })}
    </Notice>
  );
}
