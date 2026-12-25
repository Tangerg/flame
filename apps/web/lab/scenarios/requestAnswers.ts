import type { RespondRunRequest } from "@flame/runtime-client/wire";
import { run, type RuntimeAgentSessionSnapshot } from "./agentSessionSnapshots";
import { VISUAL_NOW } from "./agentFixtureFacts";
export function answerVisualRequests(
  snapshot: RuntimeAgentSessionSnapshot,
  submission: RespondRunRequest,
) {
  const at = new Date(VISUAL_NOW).toISOString();
  const first = snapshot.requests?.[0];
  if (
    !first ||
    first.answer.condition !== submission.condition ||
    snapshot.requests?.length !== submission.answers.length
  )
    throw new Error("The visual questions changed");
  for (const answer of submission.answers) {
    const request = snapshot.requests.find((r) => r.id === answer.requestId);
    const item = snapshot.items.find((i) => i.id === request?.itemId);
    if (
      item?.body.type !== "question" &&
      item?.body.type !== "planReview" &&
      item?.body.type !== "tool"
    )
      throw new Error("No visual item for this answer");
    item.body.resolution = {
      at,
      resolvedBy: "owner",
      decision: answer.decision,
      reason: "reason" in answer ? answer.reason : undefined,
      values: "values" in answer ? answer.values : undefined,
    };
    if (answer.decision === "allow") continue;
    item.state = answer.decision === "deny" ? "canceled" : "settled";
    item.finishedAt = at;
  }
  snapshot.requests = [];
  snapshot.runs = snapshot.runs.map((value) =>
    value.status === "waiting" ? run("running", value) : value,
  );
  return first.itemId;
}
