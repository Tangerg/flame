import { type AgentRunStartOptions } from "@/features/agent/public/runOptions";
import {
  type SlashCommandContext,
  type SlashCommandHandler,
} from "@/features/composer/public/types";
import { goalCanResume, type GoalMaterial } from "@/features/goal/application/goalReadModel";
import type { StartObjective } from "@/features/goal/application/ports/goalCommandsGateway";
import {
  type CompleteGoalSubmission,
  type GoalComposerSubmissionOwner,
} from "@/features/goal/application/goalComposerSubmission";
interface GoalComposerCommandDependencies {
  getActiveSessionId(): string | null;
  readGoal(sessionId: string): GoalMaterial | undefined;
  canStart(existing: GoalMaterial["current"]): boolean;
  runOptions(sessionId: string): AgentRunStartOptions;
  captureStart(): (input: StartObjective) => Promise<void>;
  prepareObjective(): void;
  reportUnavailable(): void;
  reportUnsupportedAttachments(): void;
  reportStartError(error: unknown): void;
  retired(error: unknown): boolean;
}

export function createGoalComposerCommand(
  owner: GoalComposerSubmissionOwner,
  dependencies: GoalComposerCommandDependencies,
): SlashCommandHandler {
  return (context) => submitGoalCommand(owner, dependencies, context);
}

function admitGoalSubmission(
  dependencies: GoalComposerCommandDependencies,
  context: SlashCommandContext,
) {
  const sessionId = dependencies.getActiveSessionId();
  const material = sessionId ? dependencies.readGoal(sessionId) : undefined;
  if (!sessionId || !material || !dependencies.canStart(material.current)) {
    dependencies.reportUnavailable();
    return undefined;
  }
  if (context.hasAttachments) {
    dependencies.reportUnsupportedAttachments();
    return undefined;
  }
  const existing = material.current;
  if (existing && !goalCanResume(existing)) {
    dependencies.reportUnavailable();
    return undefined;
  }
  return { sessionId, existing, historyId: material.historyId };
}

function submitGoalCommand(
  owner: GoalComposerSubmissionOwner,
  dependencies: GoalComposerCommandDependencies,
  context: SlashCommandContext,
): void {
  const objective = context.args.trim();
  if (!objective) {
    dependencies.prepareObjective();
    return;
  }
  const admitted = admitGoalSubmission(dependencies, context);
  if (!admitted) return;
  const { sessionId, existing, historyId } = admitted;

  let input: StartObjective;
  try {
    input = captureStartObjective(
      sessionId,
      historyId,
      objective,
      dependencies.runOptions(sessionId),
      existing,
    );
  } catch (error) {
    if (!dependencies.retired(error)) dependencies.reportStartError(error);
    return;
  }
  const startCommand = dependencies.captureStart();
  const start = (complete: CompleteGoalSubmission) => {
    void startGoal(complete, dependencies, startCommand, context, input);
  };
  if (existing) {
    owner.requestReplacement(sessionId, existing.objective, start);
    return;
  }
  const complete = owner.begin(sessionId);
  if (complete) start(complete);
}

function captureStartObjective(
  sessionId: string,
  historyId: string,
  objective: string,
  { provider, model, reasoningEffort }: AgentRunStartOptions,
  existing: GoalMaterial["current"],
): StartObjective {
  return {
    sessionId,
    historyId,
    objective,
    ...(existing
      ? { replace: { sessionId, historyId, goalId: existing.goalId, version: existing.version } }
      : {}),
    ...(provider && model ? { model: { provider, model, reasoningEffort } } : {}),
  };
}

async function startGoal(
  complete: CompleteGoalSubmission,
  dependencies: GoalComposerCommandDependencies,
  startCommand: (input: StartObjective) => Promise<void>,
  context: SlashCommandContext,
  input: StartObjective,
): Promise<void> {
  try {
    await startCommand(input);
    if (complete()) context.accept();
  } catch (error) {
    complete();
    if (!dependencies.retired(error)) dependencies.reportStartError(error);
  }
}
