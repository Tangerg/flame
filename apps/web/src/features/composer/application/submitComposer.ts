import type { AgentAccess } from "@/features/agent/public/agent";
import type { SubmitChatInput } from "@/features/agent/public/input";
import type { ComposerSubmission } from "./state";
import type { ComposerAccess } from "@/features/composer/public/composer";
import { lookupSlashCommandOwner, SLASH_COMMAND } from "@/features/composer/public/extensionPoints";
import type { SlashCommandHandler } from "@/features/composer/public/types";
import { lookupExtensionByKey } from "@/extensions/selectors/extensions";
import { reportPluginError } from "@/extensions/errors";
import type { WorkingDirectoryAccess } from "@/features/navigation/public/workingDirectory";
import { t } from "@/lib/i18n/index";

export type SendReadiness = "ready" | "waiting" | "refused";

interface SubmitDeps {
  agent: Pick<AgentAccess, "getDraftPlace" | "startDraft" | "openDraft">;
  composer: Pick<
    ComposerAccess,
    "captureSubmission" | "captureFocus" | "captureDraftRecovery" | "takeBackSend" | "moveDraft"
  >;
  directory: Pick<WorkingDirectoryAccess, "choose">;
  sendInput: SubmitChatInput;
  rejectsImages: boolean;
  /** Whether the message can go out, only has to wait for something still on its way, or cannot. */
  readiness: () => SendReadiness;
}

interface CapturedCommand {
  name: string;
  args: string;
  run: SlashCommandHandler;
  startsWork: boolean;
}

function capturedCommand({ draft }: ComposerSubmission): CapturedCommand | undefined {
  if (!draft.slashCommand) return undefined;
  const { command: name, args } = draft.slashCommand;
  const spec = lookupExtensionByKey(SLASH_COMMAND, name);
  if (!spec?.run) return undefined;
  return { name, args, run: spec.run, startsWork: spec.startsWork?.(args) ?? false };
}

function runCommand(
  { name, args, run }: CapturedCommand,
  submission: ComposerSubmission,
  restoreFocus: () => void,
): void {
  let settled = false;
  const accept = () => {
    if (settled) return;
    settled = true;
    if (submission.consume()) restoreFocus();
  };
  const report = (error: unknown) => {
    const owner = lookupSlashCommandOwner(name) ?? "unknown";
    reportPluginError(owner, "command", error, `command: ${name}`);
  };
  try {
    const { hasAttachments } = submission.draft;
    void Promise.resolve(run({ args, hasAttachments, accept })).catch(report);
  } catch (error) {
    report(error);
  }
}

async function deliver(
  { composer, sendInput }: Pick<SubmitDeps, "composer" | "sendInput">,
  submission: ComposerSubmission,
  restoreFocus: () => void,
): Promise<void> {
  const delivery = submission.draft.attachmentsReady && submission.claimInputDelivery();
  if (!delivery) return;
  try {
    const pending = sendInput(submission.sessionId, submission.draft.toInput());
    if (!pending) {
      delivery.settle("restore");
      return;
    }
    delivery.detachDraft();
    const settlement = await pending;
    delivery.settle("consume");
    if (settlement.status === "unknown") {
      const restore = composer.captureDraftRecovery(submission.sessionId);
      void settlement.answered.catch(() => restore(submission.draft.toInput()));
    }
  } catch {
    // The transcript shows the failure.
    delivery.settle("restore");
  }
  restoreFocus();
}

export function submitComposer(deps: SubmitDeps): void {
  const { agent, composer, directory, rejectsImages, readiness } = deps;
  const submission = composer.captureSubmission();
  const { draft, sessionId, model } = submission;
  if (!draft.hasInput || (rejectsImages && draft.hasImages)) return;
  const command = capturedCommand(submission);
  if (command && draft.attachmentsReady && (sessionId || !command.startsWork)) {
    runCommand(command, submission, composer.captureFocus());
    return;
  }
  const ready = readiness();
  if (ready === "waiting") {
    submission.hold();
  } else {
    composer.takeBackSend();
  }
  if (ready !== "ready") return;
  if (sessionId) {
    void deliver(deps, submission, composer.captureFocus());
    return;
  }
  const { folder, projectId } = agent.getDraftPlace() ?? {};
  if (!folder) {
    directory.choose({
      confirmLabel: t("composer.action.send"),
      chosen: (chosen) => {
        agent.startDraft({ place: { folder: chosen, projectId } });
        submitComposer(deps);
      },
    });
    return;
  }
  void agent
    .openDraft({ workspaceId: folder.workspaceId, projectId, model }, (opened) => {
      composer.moveDraft(sessionId, opened.sessionId);
      const moved = composer.captureSubmission(opened.sessionId);
      if (!moved.draft.hasInput) return false;
      const shown = opened.show();
      const restoreFocus = shown ? composer.captureFocus() : () => undefined;
      const start = capturedCommand(moved);
      // A command acts on the conversation on the page. Out of sight, its text waits in the Session.
      if (!start) {
        void deliver(deps, moved, restoreFocus);
      } else if (shown) {
        runCommand(start, moved, restoreFocus);
      }
      return true;
    })
    .then((outcome) => {
      if (outcome === "interrupted") submission.hold();
    });
}
