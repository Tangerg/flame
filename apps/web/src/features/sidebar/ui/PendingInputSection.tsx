import * as stylex from "@stylexjs/stylex";
import { vocab } from "@flame/ui";
import { AgentRow } from "@/ui/agent/index";
import { DataView } from "@/ui/index";
import { useTranscriptReveal } from "@/ui/agent/transcript-reader";
import { useT } from "@/lib/i18n/index";
import { usePendingRunInputs } from "@/features/agent/public/run";
import { sessionDisplayTitle, useAgentSessions } from "@/features/agent/public/session";
import { approvalHeadline } from "@/features/chat/public/message/rendering";
import { useRuntimeCommandsAvailable } from "@/features/connection/public/serviceStatus";
import { useWorkIndexActions } from "@/features/navigation/public/workIndex";
import {
  openWorkspaceSubagentRun,
  selectWorkspaceChat,
} from "@/features/workspace/public/navigation";
import { useWorkspace } from "@/features/workspace/public/workspace";
import { CollectionSection } from "./CollectionSection";

const styles = stylex.create({
  list: { listStyle: "none", margin: 0, padding: 0 },
});

export function PendingInputSection() {
  const t = useT();
  const { data: sessions } = useAgentSessions();
  const inputs = usePendingRunInputs();
  const available = useRuntimeCommandsAvailable();
  const actions = useWorkIndexActions();
  const workspace = useWorkspace();
  const [, setReveal] = useTranscriptReveal();
  const sessionById = new Map(sessions?.map((session) => [session.id, session]));
  const pending = inputs.data?.flatMap((input) => {
    const session = sessionById.get(input.sessionId);
    return session ? [{ input, session }] : [];
  }) ?? [];

  if (pending.length === 0 && !(available && inputs.isError)) return null;

  return (
    <CollectionSection title={t("workIndex.section.pending")} collapsible defaultOpen>
      <DataView
        items={pending}
        isLoading={false}
        failure={inputs.error}
        error={{ title: t("workIndex.pending.loadFailed"), size: "compact" }}
        onRetry={() => void inputs.refetch()}
      >
        {(items) => (
          <ul role="list" {...stylex.props(styles.list, vocab.column)}>
            {items.map(({ input, session }) => {
              const title = sessionDisplayTitle(t, session.title);
              const action = input.type === "question"
                ? input.prompt || t("question.action.open")
                : t("workIndex.pending.approval", {
                    action: approvalHeadline(t, input.tool.name, input.tool.category),
                  });
              const detail = input.childRunId
                ? t("workIndex.pending.subagent", { action })
                : action;
              return (
                <li key={input.itemId}>
                  <AgentRow
                    look="quiet"
                    revealOverflow
                    detail={<bdi>{detail}</bdi>}
                    onClick={({ currentTarget }) => {
                      actions.selectSession(input.sessionId);
                      setReveal?.({
                        kind: "interrupt",
                        sessionId: input.sessionId,
                        itemId: input.itemId,
                        childRunId: input.childRunId,
                      });
                      if (input.childRunId)
                        openWorkspaceSubagentRun(workspace, input.childRunId, currentTarget);
                      else selectWorkspaceChat(workspace, "hide-dock");
                    }}
                  >
                    {title}
                  </AgentRow>
                </li>
              );
            })}
          </ul>
        )}
      </DataView>
    </CollectionSection>
  );
}
