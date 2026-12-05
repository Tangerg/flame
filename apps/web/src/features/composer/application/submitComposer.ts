import type { InputBlock } from "@flame/runtime-client/wire";
import { type ComposerSubmission } from "@/features/composer/application/state";
import {
  type AgentInputSettlement,
  type SubmitChatInput,
  useSubmitChatInput,
} from "@/features/agent/public/input";
import { useComposer } from "@/features/composer/public/composer";
import { useRuntime } from "@/features/connection/public/runtime";
import { runtimeCommandsAvailable } from "@/features/connection/public/serviceStatus";
import { useCallback } from "react";
import {
  lookupSlashCommandOwner,
  SLASH_COMMAND,
} from "@/features/composer/public/extensionPoints";
import { lookupExtensionByKey } from "@/extensions/selectors/extensions";
import { reportPluginError } from "@/extensions/errors";
interface SubmitDeps {
  submission: ComposerSubmission;
  sendInput: SubmitChatInput;
  canSend: () => boolean;
  restoreFocus: () => void;
}

export function useSubmitComposer(): () => void {
  const composer = useComposer();
  const runtime = useRuntime();
  const sendInput = useSubmitChatInput();
  return useCallback(
    () =>
      submitComposer({
        submission: composer.captureSubmission(),
        restoreFocus: composer.captureFocus(),
        sendInput,
        canSend: () => runtimeCommandsAvailable(runtime),
      }),
    [composer, runtime, sendInput],
  );
}

export function submitComposer({ submission, sendInput, canSend, restoreFocus }: SubmitDeps): void {
  const { draft } = submission;
  if (!draft.attachmentsReady || !draft.hasInput) return;

  let settled = false;
  const accept = () => {
    if (settled) return;
    settled = true;
    if (submission.consume()) restoreFocus();
  };
  const dispatch = (input: InputBlock[]): boolean => {
    if (!canSend()) return false;
    const delivery = submission.claimInputDelivery();
    if (!delivery) return false;
    let pending: Promise<AgentInputSettlement> | null = null;
    try {
      pending = sendInput(delivery.sessionId, input);
      if (!pending) return false;
      // A known refusal keeps the original editable draft. Uncertain delivery
      // leaves the command journal responsible for its captured input.
      void pending.then(accept, restoreFocus).finally(delivery.release);
      return true;
    } finally {
      if (!pending) delivery.release();
    }
  };

  const slash = draft.slashCommand;
  if (slash) {
    const spec = lookupExtensionByKey(SLASH_COMMAND, slash.command);
    if (spec?.run) {
      const owner = lookupSlashCommandOwner(slash.command) ?? "unknown";
      const report = (err: unknown) => {
        reportPluginError(owner, "command", err, `command: ${slash.command}`);
      };
      try {
        void Promise.resolve(
          spec.run({
            args: slash.args,
            hasAttachments: draft.hasAttachments,
            accept,
          }),
        ).catch(report);
      } catch (error) {
        report(error);
      }
      return;
    }
  }
  dispatch(draft.toInput());
}
