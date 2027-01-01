import type {
  ApprovalPreview,
  PreviewRequest,
  RespondRunRequest,
} from "@flame/runtime-client/wire";
import { equalJSON, isJSONObject } from "@frame/sdk/json";
import { run, type RuntimeAgentSessionSnapshot } from "./agentSessionSnapshots";
import { VISUAL_NOW } from "./agentFixtureFacts";

export function visualRequestAnswers(snapshot: RuntimeAgentSessionSnapshot) {
  const previews = new Map<string, ApprovalPreview>();
  return {
    async previewAnswer(request: PreviewRequest) {
      const pending = snapshot.requests?.find((r) => r.id === request.requestId);
      if (pending?.kind !== "approval") throw new Error("No matching visual approval");
      const { proposal } = pending.options;
      const args = request.arguments ?? proposal.arguments;
      const targetLabel =
        proposal.tool.origin === "builtin" &&
        proposal.tool.name === "shell" &&
        isJSONObject(args) &&
        typeof args.command === "string"
          ? args.command
          : proposal.targetLabel;
      const review: ApprovalPreview = {
        conflicts: [],
        decision: request.decision,
        proposal: { ...proposal, arguments: args, targetLabel },
        preview: {
          id: crypto.randomUUID(),
          condition: request.condition,
          expiresAt: "2027-07-31T08:01:00.000Z",
        },
      };
      previews.set(request.requestId, review);
      return review;
    },
    answer: (submission: RespondRunRequest) => answerVisualRequests(snapshot, submission, previews),
  };
}

function answerVisualRequests(
  snapshot: RuntimeAgentSessionSnapshot,
  submission: RespondRunRequest,
  previews: ReadonlyMap<string, ApprovalPreview>,
) {
  const at = new Date(VISUAL_NOW).toISOString();
  const first = snapshot.requests?.[0];
  if (
    !first ||
    first.answer.condition !== submission.condition ||
    snapshot.requests?.length !== submission.answers.length
  ) {
    throw new Error("The visual questions changed");
  }
  for (const answer of submission.answers) {
    const request = snapshot.requests.find((r) => r.id === answer.requestId);
    const item = snapshot.items.find((i) => i.id === request?.itemId);
    if (
      item?.body.type !== "question" &&
      item?.body.type !== "planReview" &&
      item?.body.type !== "tool"
    ) {
      throw new Error("No visual item for this answer");
    }
    item.body.resolution = {
      at,
      resolvedBy: "owner",
      decision: answer.decision,
      reason: "reason" in answer ? answer.reason : undefined,
      values: "values" in answer ? answer.values : undefined,
    };
    if (answer.decision === "allow") {
      if (answer.preview && item.body.type === "tool") {
        const review = previews.get(answer.requestId);
        if (review?.preview.id !== answer.preview.id) throw new Error("Visual review changed");
        // The transcript keeps the submitted arguments alongside the approved target.
        item.body.target = review.proposal.targetLabel;
        const { tool, arguments: args } = review.proposal;
        if (
          tool.origin === "builtin" &&
          (tool.name === "edit" || tool.name === "apply_patch") &&
          !equalJSON(args, item.body.arguments)
        ) {
          item.body.editedArguments = args;
        }
      }
      continue;
    }
    item.state = answer.decision === "deny" ? "canceled" : "settled";
    item.finishedAt = at;
  }
  snapshot.requests = [];
  snapshot.runs = snapshot.runs.map((value) =>
    value.status === "waiting" ? run("running", value) : value,
  );
  return first.itemId;
}
