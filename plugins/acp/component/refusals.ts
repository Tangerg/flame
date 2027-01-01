import {
  failureText,
  OperationFailure,
  settingsAction,
  type Translate,
  type WorkbenchContext,
} from "@flame/component-sdk";

const REFUSED: Readonly<Record<string, string>> = {
  agent_changed: "refused.agentChanged",
  agent_failed: "refused.agentFailed",
  agent_unavailable: "refused.agentUnavailable",
  conflict: "refused.changed",
  invalid_prompt: "refused.tooLong",
  permission_closed: "refused.answered",
  session_disconnected: "refused.disconnected",
  session_unavailable: "refused.sessionMissing",
  sign_in_required: "refused.signIn",
  turn_conflict: "refused.changed",
  workspace_unavailable: "refused.folder",
};

export const refusalCode = (error: unknown) =>
  error instanceof OperationFailure ? error.code : undefined;

/** Why a command was refused, with the agent's own words where it gave some. */
export function refusalText(error: unknown, t: Translate, agent: string) {
  const key = REFUSED[refusalCode(error) ?? ""];
  if (!key || !(error instanceof Error)) return failureText(error, t);
  return t(key, { agent, words: error.message });
}

/** The paths of the agents' programs are the plugin's own settings. */
export const refusalRemedy =
  (context: WorkbenchContext, t: Translate) => (error: unknown) =>
    refusalCode(error) === "agent_unavailable"
      ? settingsAction(context, "configuration", t)
      : undefined;
