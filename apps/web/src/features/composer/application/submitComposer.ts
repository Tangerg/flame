import type { DraftPart } from "@/features/agent/public/contentBlock";
import { type ComposerSubmission } from "@/features/composer/application/state";
import { type AgentInputSettlement, type SubmitChatInput } from "@/features/agent/public/input";
import { lookupSlashCommandOwner, SLASH_COMMAND } from "@/features/composer/public/extensionPoints";
import { lookupExtensionByKey } from "@/extensions/selectors/extensions";
import { reportPluginError } from "@/extensions/errors";
interface SubmitDeps {
  submission: ComposerSubmission;
  sendInput: SubmitChatInput;
  canSend: () => boolean;
  restoreFocus: () => void;
  onAccepted?: (sessionId: string) => void;
}

export function submitComposer({
  submission,
  sendInput,
  canSend,
  restoreFocus,
  onAccepted,
}: SubmitDeps): void {
  const { draft } = submission;
  if (!draft.attachmentsReady || !draft.hasInput) return;

  let settled = false;
  const accept = () => {
    if (settled) return;
    settled = true;
    if (submission.consume()) restoreFocus();
  };
  const dispatch = (input: DraftPart[]): boolean => {
    if (!canSend()) return false;
    const delivery = submission.claimInputDelivery();
    if (!delivery) return false;
    let pending: Promise<AgentInputSettlement> | null = null;
    try {
      pending = sendInput(delivery.sessionId, input);
      if (!pending) return false;
      void pending.then(
        (result) => {
          // An uncertain delivery leaves recovery with the command journal.
          delivery.settle("consume");
          if (result.status === "accepted") onAccepted?.(result.sessionId);
          restoreFocus();
        },
        () => {
          delivery.settle("restore");
          restoreFocus();
        },
      );
      delivery.detachDraft();
      return true;
    } finally {
      if (!pending) delivery.settle("restore");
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
