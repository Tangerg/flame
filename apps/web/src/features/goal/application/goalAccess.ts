import type { GoalCommandAccess } from "./goalCommands";
import type { GoalComposerSubmissionOwner } from "./goalComposerSubmission";

export interface GoalAccess {
  readonly commands: GoalCommandAccess;
  readonly submissions: Pick<
    GoalComposerSubmissionOwner,
    "snapshot" | "subscribe" | "confirmReplacement" | "cancelReplacement"
  >;
}
