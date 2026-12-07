import { useAgent } from "@/features/agent/public/agent";
import { useNotifications } from "@/features/notifications/public/notifier";
import {
  openWorkspaceSubagentRun,
  useSetWorkspaceToolExpanded,
} from "@/features/workspace/public/navigation";
import { useWorkspace } from "@/features/workspace/public/workspace";
import { useT } from "@/lib/i18n/index";
import { useTranscriptReveal } from "@/ui/agent/transcript-reader";
import { type TranscriptSource } from "@/ui/agent/transcript-source";

export function useOpenTranscriptSource() {
  const agent = useAgent();
  const workspace = useWorkspace();
  const [, reveal] = useTranscriptReveal();
  const expandTool = useSetWorkspaceToolExpanded();
  const { messages } = useNotifications();
  const t = useT();

  return async (source: TranscriptSource, origin?: HTMLElement) => {
    if (!reveal) return;
    if (agent.getActiveSessionId() !== source.sessionId) {
      try {
        const opened = await agent.openExistingAgentSession(source.sessionId, new AbortController().signal);
        if (opened === "missing") messages.notify("info", t("reference.sourceUnavailable"));
        if (opened !== "opened") return;
      } catch {
        messages.notify("error", t("reference.sourceUnavailable"));
        return;
      }
    }
    if (source.childRunId) openWorkspaceSubagentRun(workspace, source.childRunId, origin);
    else workspace.navigation.selectChat("hide-dock");
    if (source.kind === "tool") expandTool(source.itemId, true);
    reveal({ kind: "quote", sessionId: source.sessionId, source });
  };
}
