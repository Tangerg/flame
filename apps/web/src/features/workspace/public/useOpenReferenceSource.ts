import { isConcealed } from "@flame/ui";
import { useAgent } from "@/features/agent/public/agent";
import { type InstalledViewTarget } from "@flame/component-sdk/view-reference";
import { useNotifications } from "@/features/notifications/public/notifier";
import { type FileReference } from "@/features/workspace/public/fileReference";
import {
  openWorkspaceSubagentRun,
  useSetWorkspaceToolExpanded,
} from "@/features/workspace/public/navigation";
import { useWorkspace } from "@/features/workspace/public/workspace";
import { useT } from "@/lib/i18n/index";
import { useTranscriptReader, useTranscriptReveal } from "@/ui/agent/transcript-reader";
import { type TranscriptSource } from "@/ui/agent/transcript-source";

export function useOpenReferenceSource() {
  const agent = useAgent();
  const workspace = useWorkspace();
  const [, reveal] = useTranscriptReveal();
  const reader = useTranscriptReader();
  const expandTool = useSetWorkspaceToolExpanded();
  const { messages } = useNotifications();
  const t = useT();

  return async (
    source: FileReference | TranscriptSource | InstalledViewTarget,
    origin?: HTMLElement,
    signal = new AbortController().signal,
  ) => {
    if (signal.aborted) return;
    try {
      if (!("kind" in source)) {
        workspace.navigation.openView(source.view, { target: source.target, origin, source: source.source ?? null });
        return;
      }
      if (source.sessionId && agent.getActiveSessionId() !== source.sessionId) {
        const opened = await agent.openExistingAgentSession(source.sessionId, signal);
        if (signal.aborted) return;
        if (opened === "missing") messages.notify("info", t("reference.sourceUnavailable"));
        if (opened !== "opened") return;
      }
      if (source.kind === "file") {
        workspace.navigation.openFile(source.path, source.startLine, { origin, expectedSha256: source.sha256 });
        return;
      }
      if (!reveal) {
        messages.notify("info", t("reference.sourceUnavailable"));
        return;
      }
      if (source.childRunId) {
        openWorkspaceSubagentRun(workspace, source.childRunId, origin);
      } else {
        const viewport =
          reader?.sessionId === source.sessionId ? reader.list.getScrollableNode() : null;
        if (!viewport?.isConnected || isConcealed(viewport)) {
          workspace.navigation.selectChat("hide-dock");
        }
      }
      if (source.kind === "tool") expandTool(source.itemId, true);
      reveal({ kind: "quote", sessionId: source.sessionId, source });
    } catch {
      if (!signal.aborted) messages.notify("error", t("reference.sourceUnavailable"));
    }
  };
}
