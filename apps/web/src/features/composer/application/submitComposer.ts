import type { DraftPart } from "@/features/agent/public/contentBlock";
import { type ComposerSubmission } from "@/features/composer/application/state";
import { type SubmitChatInput } from "@/features/agent/public/input";
import { lookupSlashCommandOwner, SLASH_COMMAND } from "@/features/composer/public/extensionPoints";
import { lookupExtensionByKey } from "@/extensions/selectors/extensions";
import { reportPluginError } from "@/extensions/errors";
type Settlement = { status: "accepted"; sessionId: string } | { status: "unknown" | "retired" };

interface SubmitDeps {
  submission: ComposerSubmission;
  sendInput: SubmitChatInput;
  first?: {
    prepare(input: DraftPart[]): (workspaceId: string) => Promise<Settlement> | null;
    choose(submit: (workspaceId: string) => Promise<void>): void;
  };
  canSend: () => boolean;
  restoreFocus: () => void;
  onAccepted?: (sessionId: string) => void;
}

export function submitComposer({
  submission,
  sendInput,
  first,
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
  const dispatch = async (send: () => Promise<Settlement> | null) => {
    if (!canSend()) return;
    const delivery = submission.claimInputDelivery();
    if (!delivery) return;
    let result: Settlement;
    try {
      const pending = send();
      if (!pending) {
        delivery.settle("restore");
        return;
      }
      delivery.detachDraft();
      result = await pending;
    } catch (error) {
      delivery.settle("restore");
      restoreFocus();
      // Existing conversations publish failures in the transcript. The
      // workspace picker owns the error for a first submission.
      if (!submission.sessionId) throw error;
      return;
    }
    delivery.settle("consume");
    if (result.status === "accepted") onAccepted?.(result.sessionId);
    restoreFocus();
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
  if (submission.sessionId) {
    void dispatch(() => sendInput(submission.sessionId, draft.toInput()));
  } else if (first && canSend()) {
    const start = first.prepare(draft.toInput());
    first.choose((workspaceId) => dispatch(() => start(workspaceId)));
  }
}
