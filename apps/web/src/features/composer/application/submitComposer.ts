import type { AgentAccess } from "@/features/agent/public/agent";
import type { SubmitChatInput } from "@/features/agent/public/input";
import type { ComposerInputDelivery, ComposerSubmission } from "./state";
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
  delivery: ComposerInputDelivery,
  restoreFocus: () => void,
): Promise<void> {
  const { sessionId, draft } = delivery;
  try {
    const pending = sendInput(sessionId, draft.toInput());
    if (!pending) {
      delivery.settle("restore");
      return;
    }
    delivery.detachDraft();
    const settlement = await pending;
    delivery.settle("consume");
    if (settlement.status === "unknown") {
      const restore = composer.captureDraftRecovery(sessionId);
      void settlement.answered.catch(() => restore(draft.toInput()));
    }
  } catch {
    // The transcript shows the failure.
    delivery.settle("restore");
  }
  restoreFocus();
}

type OpenDraft = AgentAccess["openDraft"];
type Opening = ReturnType<OpenDraft>;

/** The message leaves the draft at once, so what is written until its Session is there stays. */
async function openForMessage(
  deps: SubmitDeps,
  destination: Parameters<OpenDraft>[0],
  submission: ComposerSubmission,
): Opening {
  const { agent, composer } = deps;
  const delivery = submission.claimInputDelivery();
  if (!delivery) return "settled";
  delivery.detachDraft();
  const outcome = await agent.openDraft(destination, (opened) => {
    const moved = delivery.moveTo(opened.sessionId);
    const restoreFocus = opened.show() ? composer.captureFocus() : () => undefined;
    void deliver(deps, moved, restoreFocus);
    return true;
  });
  // Changes nothing once the message went along with its Session.
  delivery.settle("restore");
  return outcome;
}

/** The text of a command stays in the draft until the command accepts it. */
function openForCommand(
  { agent, composer }: SubmitDeps,
  destination: Parameters<OpenDraft>[0],
): Opening {
  return agent.openDraft(destination, (opened) => {
    composer.moveDraft("", opened.sessionId);
    const submission = composer.captureSubmission(opened.sessionId);
    if (!submission.draft.hasInput) return false;
    // It acts on the conversation on the page. Out of sight, its text waits in the Session.
    if (!opened.show()) return true;
    const command = capturedCommand(submission);
    if (command) runCommand(command, submission, composer.captureFocus());
    return true;
  });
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
  if (ready !== "ready") return;
  if (sessionId) {
    const delivery = submission.claimInputDelivery();
    if (delivery) void deliver(deps, delivery, composer.captureFocus());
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
  const destination = { workspaceId: folder.workspaceId, projectId, model };
  const opening = command
    ? openForCommand(deps, destination)
    : openForMessage(deps, destination, submission);
  void opening.then((outcome) => {
    if (outcome === "interrupted") submission.hold();
  });
}
