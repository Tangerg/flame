import { useAgent } from "@/features/agent/public/agent";
import type { InstalledViewTarget } from "@flame/component-sdk/view-reference";
import { useNotifications } from "@/features/notifications/public/notifier";
import type { FileReference } from "./fileReference";
import { openWorkspaceSubagentRun, useSetWorkspaceToolExpanded } from "./navigation";
import { useWorkspace } from "./workspace";
import { useShowTranscript } from "./useShowTranscript";
import { useT } from "@/lib/i18n/index";
import { useTranscriptActions } from "@/ui/agent/transcript-reader";
import type { TranscriptSource } from "@/ui/agent/transcript-source";

/** Everything a source can be shown in. */
function usePlaces() {
  return {
    agent: useAgent(),
    workspace: useWorkspace(),
    messages: useNotifications().messages,
    showTranscript: useShowTranscript(),
    expandTool: useSetWorkspaceToolExpanded(),
    transcript: useTranscriptActions(),
    t: useT(),
  };
}

type Source = FileReference | TranscriptSource | InstalledViewTarget;

interface Opening {
  quote?: string;
  signal?: AbortSignal;
}

async function openSource(
  {
    agent,
    workspace,
    messages,
    showTranscript,
    expandTool,
    transcript,
    t,
  }: ReturnType<typeof usePlaces>,
  source: Source,
  origin: HTMLElement | undefined,
  { quote, signal = new AbortController().signal }: Opening,
) {
  if (signal.aborted) return;
  try {
    if (!("kind" in source)) {
      workspace.navigation.openView(source.view, {
        target: source.target,
        origin,
        source: source.source ?? null,
      });
      return;
    }
    if (source.sessionId && agent.getActiveSessionId() !== source.sessionId) {
      const opened = await agent.openExistingAgentSession(source.sessionId, signal);
      if (signal.aborted) return;
      if (opened === "missing") messages.notify("info", t("reference.sourceUnavailable"));
      if (opened !== "opened") return;
    }
    if (source.kind === "file") {
      workspace.navigation.openFile(source.path, source.startLine, {
        origin,
        endLine: source.endLine,
        expectedSha256: source.sha256,
      });
      return;
    }
    if (!transcript) {
      messages.notify("info", t("reference.sourceUnavailable"));
      return;
    }
    if (source.childRunId) {
      openWorkspaceSubagentRun(workspace, source.childRunId, origin);
    } else {
      showTranscript(source.sessionId);
    }
    if (source.kind === "tool") expandTool(source.itemId, true);
    transcript.setReveal({ kind: "quote", sessionId: source.sessionId, source, text: quote });
  } catch {
    if (!signal.aborted) messages.notify("error", t("reference.sourceUnavailable"));
  }
}

export function useOpenReferenceSource() {
  const places = usePlaces();
  return (source: Source, origin?: HTMLElement, opening: Opening = {}) =>
    openSource(places, source, origin, opening);
}
