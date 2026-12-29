import { GoalCommandOwner } from "./goalCommands";
import { GoalComposerSubmissionOwner } from "./goalComposerSubmission";
import type { GoalAccess } from "./goalAccess";

export function createGoals() {
  const commands = new GoalCommandOwner();
  const submissions = new GoalComposerSubmissionOwner();
  const access: GoalAccess = { commands, submissions };
  return {
    commands,
    submissions,
    access,
    dispose() {
      submissions.dispose();
      commands.dispose();
    },
  };
}

export type Goals = ReturnType<typeof createGoals>;
