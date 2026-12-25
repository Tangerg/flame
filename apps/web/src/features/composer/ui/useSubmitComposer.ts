import { use, useCallback } from "react";
import { useAgent } from "@/features/agent/public/agent";
import { useSubmitChatInput } from "@/features/agent/public/input";
import { submitComposer } from "@/features/composer/application/submitComposer";
import { useComposer } from "@/features/composer/public/composer";
import { useRuntime } from "@/features/connection/public/runtime";
import { runtimeCommandsAvailable } from "@/features/connection/public/serviceStatus";
import { useWorkingDirectory } from "@/features/navigation/public/workingDirectory";
import { ComposerCapabilities } from "@/features/composer/ui/composerCapabilities";

export function useSubmitComposer(): () => void {
  const composer = useComposer();
  const runtime = useRuntime();
  const agent = useAgent();
  const sendInput = useSubmitChatInput();
  const directory = useWorkingDirectory();
  const { rejectsImages, readiness } = use(ComposerCapabilities);

  return useCallback(
    () =>
      submitComposer({
        agent,
        composer,
        directory,
        sendInput,
        rejectsImages,
        readiness: () =>
          readiness === "ready" && !runtimeCommandsAvailable(runtime) ? "waiting" : readiness,
      }),
    [agent, composer, runtime, sendInput, directory, rejectsImages, readiness],
  );
}
