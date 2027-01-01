import { NoticeTray } from "@flame/ui";
import { describeSessionProblem, useActiveSessionProblem } from "@/features/agent/public/run";
import { useComposer } from "@/features/composer/public/composer";
import { focusComposer } from "@/features/composer/public/focus";
import { useSettingsRemedy } from "@/features/settings/public/remedy";
import { useT } from "@/lib/i18n/index";
import { refusedWithoutFolder } from "./ClosedSessionRow";

/** What the Runtime refused to do here, when no message in the conversation can show it. */
export function SessionProblemRow() {
  const t = useT();
  const composer = useComposer();
  const active = useActiveSessionProblem();
  const notice = refusedWithoutFolder(active) ? null : active;
  const problem = notice?.problem;
  const told = problem && describeSessionProblem(t, problem);
  const run = problem?.kind === "run" ? problem : undefined;
  const failure = problem?.kind === "command" ? problem : run?.outcome;
  const remedy = useSettingsRemedy(failure && "error" in failure ? failure.error.code : undefined);
  return (
    <div data-session-run-problem={run?.runId} tabIndex={run ? -1 : undefined}>
      <NoticeTray.Item
        shown={notice !== null}
        status={run?.outcome.type === "lost" ? "warning" : "danger"}
        action={remedy}
        dismiss={notice ? { label: t("common.close"), onClick: notice.dismiss } : undefined}
        onFocusExit={() => focusComposer(composer)}
      >
        <span title={told?.detail}>{told?.headline}</span>
      </NoticeTray.Item>
    </div>
  );
}
