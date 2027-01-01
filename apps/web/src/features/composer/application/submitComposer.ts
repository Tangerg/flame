import type { AgentAccess } from "@/features/agent/public/agent";
import type { SubmitChatInput } from "@/features/agent/public/input";
import type { SessionFolder } from "@/features/agent/public/session";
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
  agent: Pick<AgentAccess, "getDraftPlace" | "startDraft" | "openDraft" | "shownRequest">;
  composer: Pick<
    ComposerAccess,
    "captureSubmission" | "captureFocus" | "captureDraftRecovery" | "takeBackSend"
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
  rowKey?: string,
): Promise<void> {
  const restore = composer.captureDraftRecovery(submission.sessionId);
  try {
    const pending = sendInput(submission.sessionId, submission.draft.toInput(), rowKey);
    if (!pending) {
      submission.settle("restore");
      return;
    }
    const settlement = await pending;
    submission.settle("consume");
    if (settlement.status === "unknown") {
      void settlement.answered.catch(() => restore(submission.draft.toInput()));
    }
  } catch {
    // The transcript shows the failure.
    submission.settle("restore");
  }
  restoreFocus();
}

export function submitComposer(deps: SubmitDeps): void {
  const { agent, composer, directory, rejectsImages, readiness } = deps;
  const submission = composer.captureSubmission();
  const { draft, sessionId, model } = submission;
  if (!draft.hasInput || (rejectsImages && draft.hasImages)) return;
  if (agent.shownRequest.takeWords()) return;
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
  if (ready !== "ready" || !draft.attachmentsReady) return;
  if (sessionId) {
    const restoreFocus = composer.captureFocus();
    if (submission.beginDelivery()) void deliver(deps, submission, restoreFocus);
    return;
  }
  const { folder, projectId } = agent.getDraftPlace() ?? {};
  const open = (destination: SessionFolder) => {
    if (!command && !submission.beginDelivery()) return;
    if (!folder) agent.startDraft({ place: { folder: destination, projectId } });
    const input = command ? undefined : draft.toInput();
    void agent
      .openDraft({ workspaceId: destination.workspaceId, projectId, model, input }, (opened) => {
        if (!submission.openIn(opened.sessionId)) return false;
        const shown = opened.show();
        const restoreFocus = shown ? composer.captureFocus() : () => undefined;
        // A command acts on the conversation on the page. Out of sight, its text waits in the Session.
        if (!command) {
          void deliver(deps, submission, restoreFocus, opened.rowKey);
        } else if (shown) {
          runCommand(command, submission, restoreFocus);
        }
        return true;
      })
      .then((outcome) => {
        if (submission.sessionId) return;
        submission.settle("restore");
        if (outcome === "interrupted") submission.hold();
      });
  };
  if (folder) {
    open(folder);
  } else {
    directory.choose({ confirmLabel: t("composer.action.send"), chosen: open });
  }
}
