import * as stylex from "@stylexjs/stylex";
import { Button, vocab } from "@flame/ui";
import { describeSessionProblem, useActiveSessionProblem } from "@/features/agent/public/run";
import { refusedWithoutFolder } from "@/features/shell/workbench/panel/ClosedSessionRow";
import { useT } from "@/lib/i18n/index";
import { AgentTrayNotice } from "@/ui/agent/index";
import { Icon } from "@/ui/index";

/** What the Runtime refused to do here, when no message in the conversation can show it. */
export function SessionProblemRow() {
  const t = useT();
  const active = useActiveSessionProblem();
  const problem = refusedWithoutFolder(active) ? null : active;
  const told = problem && describeSessionProblem(t, problem.error);
  return (
    <div data-session-run-problem={problem?.runId} tabIndex={problem?.runId ? -1 : undefined}>
      <AgentTrayNotice
        shown={problem !== null}
        mark={
          <Icon
            name="alert"
            size="sm"
            className={
              stylex.props(vocab.hold, problem?.error.lossReason ? vocab.warning : vocab.danger)
                .className
            }
          />
        }
        action={
          <Button
            aria-label={t("common.close")}
            onClick={problem?.dismiss}
            variant="ghost"
            isIconOnly
            size="sm"
          >
            <Icon name="x" size="sm" />
          </Button>
        }
      >
        <span title={told?.detail}>{told?.headline}</span>
      </AgentTrayNotice>
    </div>
  );
}
