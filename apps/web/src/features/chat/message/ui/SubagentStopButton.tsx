import { useAgent } from "@/features/agent/public/agent";
import { Button, Tooltip, Icon } from "@flame/ui";
import { useT } from "@/lib/i18n/index";

import { useRuntimeCommandsAvailable } from "@/features/connection/public/serviceStatus";
import { type AgentRunView } from "@/features/agent/public/sessionView";
import { useRunCancellationPending } from "@/features/agent/public/run";
import { iconGlyph } from "@/ui/icons/index";
export function isSubagentStopButton(element: Element): boolean {
  return element.matches("[data-subagent-stop]");
}

export function SubagentStopButton({
  run,
  runLabel,
  descriptionId,
}: {
  run: Pick<AgentRunView, "id" | "sessionId" | "rootRunId">;
  runLabel: string;
  descriptionId?: string;
}) {
  const agentAccess = useAgent();

  const t = useT();
  const available = useRuntimeCommandsAvailable();
  const canceling = useRunCancellationPending(run.id);
  const stoppingTurn = useRunCancellationPending(run.rootRunId);
  return (
    <Tooltip>
      <Button
        data-subagent-stop=""
        focusableWhenDisabled
        disabled={!available || canceling || stoppingTurn}
        aria-busy={canceling || stoppingTurn}
        aria-label={
          stoppingTurn
            ? t("composer.action.stopping")
            : t(
                canceling
                  ? "agent.runTree.action.cancelingNamed"
                  : "agent.runTree.action.cancelNamed",
                {
                  title: runLabel,
                },
              )
        }
        aria-describedby={descriptionId}
        onClick={() => agentAccess.cancelSessionRun({ sessionId: run.sessionId, runId: run.id })}
        variant="tertiary"
        isIconOnly
        size="sm"
      >
        <Icon glyph={iconGlyph("stop")} size="sm" />
      </Button>
      <Tooltip.Content>
        {stoppingTurn
          ? t("composer.action.stopping")
          : t(
              canceling
                ? "agent.runTree.action.cancelingNamed"
                : "agent.runTree.action.cancelNamed",
              {
                title: runLabel,
              },
            )}
      </Tooltip.Content>
    </Tooltip>
  );
}
