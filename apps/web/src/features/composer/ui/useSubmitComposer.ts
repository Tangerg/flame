import { use, useCallback } from "react";
import { isConcealed, useContentVisible } from "@flame/ui";
import { useAgent } from "@/features/agent/public/agent";
import { useSubmitChatInput } from "@/features/agent/public/input";
import { submitComposer } from "@/features/composer/application/submitComposer";
import { useComposer } from "@/features/composer/public/composer";
import { useRuntime } from "@/features/connection/public/runtime";
import { runtimeCommandsAvailable } from "@/features/connection/public/serviceStatus";
import { useWorkingDirectory } from "@/features/navigation/public/workingDirectory";
import { useTranscriptReader } from "@/ui/agent/transcript-reader";
import { ComposerCapabilities } from "@/features/composer/ui/composerCapabilities";

export function useSubmitComposer(): () => void {
  const composer = useComposer();
  const runtime = useRuntime();
  const agent = useAgent();
  const sendInput = useSubmitChatInput();
  const directory = useWorkingDirectory();
  const visible = useContentVisible();
  const reader = useTranscriptReader();
  const list = reader?.list;
  const sessionId = reader?.sessionId;
  const { rejectsImages, agentCanSend } = use(ComposerCapabilities);

  return useCallback(() => {
    const submission = composer.captureSubmission();
    if (rejectsImages && submission.draft.hasImages) return;
    const viewport = visible ? list?.getScrollableNode() : undefined;
    const offset = viewport?.scrollTop ?? 0;
    const focused = viewport?.ownerDocument.activeElement;
    submitComposer({
      submission,
      restoreFocus: composer.captureFocus(),
      sendInput,
      first: {
        prepare: (input) => agent.captureFirstInput(input, submission.model),
        choose: (submit) => directory.open({ kind: "send", submit }),
      },
      canSend: () => (!submission.sessionId || agentCanSend) && runtimeCommandsAvailable(runtime),
      onAccepted: (acceptedSessionId) => {
        if (
          acceptedSessionId !== sessionId ||
          !viewport?.isConnected ||
          isConcealed(viewport) ||
          Math.abs(viewport.scrollTop - offset) > 1 ||
          viewport.ownerDocument.activeElement !== focused
        )
          return;
        void list?.scrollToEnd({ animated: false });
      },
    });
  }, [
    agent,
    composer,
    runtime,
    sendInput,
    directory,
    visible,
    list,
    sessionId,
    rejectsImages,
    agentCanSend,
  ]);
}
