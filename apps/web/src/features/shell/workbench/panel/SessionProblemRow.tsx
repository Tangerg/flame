import { X } from "@flame/icons/react";
import { NoticeTray } from "@flame/ui";
import { describeSessionProblem, useActiveSessionProblem } from "@/features/agent/public/run";
import { refusedWithoutFolder } from "@/features/shell/workbench/panel/ClosedSessionRow";
import { useT } from "@/lib/i18n/index";

/** What the Runtime refused to do here, when no message in the conversation can show it. */
export function SessionProblemRow() {
  const t = useT();
  const active = useActiveSessionProblem();
  const notice = refusedWithoutFolder(active) ? null : active;
  const problem = notice?.problem;
  const told = problem && describeSessionProblem(t, problem);
  const run = problem?.kind === "run" ? problem : undefined;
  return (
    <div data-session-run-problem={run?.runId} tabIndex={run ? -1 : undefined}>
      <NoticeTray.Item
        shown={notice !== null}
        status={run?.outcome.type === "lost" ? "warning" : "danger"}
        action={notice ? { label: t("common.close"), icon: X, onClick: notice.dismiss } : undefined}
      >
        <span title={told?.detail}>{told?.headline}</span>
      </NoticeTray.Item>
    </div>
  );
}
