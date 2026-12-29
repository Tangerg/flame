import type {
  Annotation,
  FeedbackRequest,
  Item,
  ListTrajectoryRequest,
  Source,
} from "@flame/runtime-client/wire";
import { message, run, type RuntimeAgentSessionSnapshot } from "./agentSessionSnapshots";
import { visualTrajectory } from "./trajectorySnapshot";
import { VisualLostReply, VisualRefusal } from "./visualRefusal";

export const VISUAL_FEEDBACK_BINDING: Source = {
  installationId: "222070e4-54fe-5e6e-bccb-1ae97eaf5d0b",
  release: "b".repeat(64),
  contributionId: "feedback",
  contract: "flame.feedback.v2",
  contractDigest: "f".repeat(64),
};

export function visualFeedback(snapshot: RuntimeAgentSessionSnapshot, mode: string) {
  const reply = snapshot.items.find((row) => row.kind === "assistant");
  if (!reply?.evidenceDigest) throw new Error("A recorded reply is required to rate it");
  const annotations: Annotation[] = [];
  snapshot.annotations = annotations;
  const latest = (id: string) => annotations.findLast((note) => note.target.id === id);
  const append = (target: Item, payload: unknown, supersedesId?: string) => {
    if (!target.evidenceDigest) throw new Error("Missing reply evidence");
    const note: Annotation = {
      sessionId: target.sessionId,
      digest: target.evidenceDigest,
      source: VISUAL_FEEDBACK_BINDING,
      target: { type: "Item", id: target.id },
      payload,
      supersedesId,
      author: { kind: "owner", id: "local" },
      createdAt: new Date().toISOString(),
      id: crypto.randomUUID(),
    };
    annotations.push(note);
    return note;
  };
  const competing = mode === "conflict" || mode === "interrupted" || mode === "similar";
  if (competing) {
    append(reply, {
      text:
        mode === "similar"
          ? "The summary covers deployment and rollback.\nPlease link the staging checklist before sign-off."
          : "Please add a source.",
    });
  }
  if (mode === "history" || mode === "offline") {
    append(reply, { rating: "positive", text: "Clear separation of responsibilities." });
    if (mode === "history") {
      const followup = run("finished", {
        id: "review-followup",
        finishedAt: reply.finishedAt,
        outcome: { kind: "completed" },
      });
      const response = {
        ...message(
          "assistant",
          "reply-example",
          "Keep idempotency keys with the application.",
          followup.id,
        ),
        evidenceDigest: "d".repeat(64),
      };
      snapshot.runs.push(followup);
      snapshot.items.push(
        message("user", "request-example", "Give me an example.", followup.id),
        response,
      );
      append(response, { rating: "negative" });
    }
  }
  let interrupt = mode === "unread" || mode === "offline";
  return {
    read({ itemId }: ListTrajectoryRequest) {
      if (interrupt) {
        interrupt = false;
        throw new VisualRefusal("unavailable", "Feedback is unavailable.");
      }
      return { items: visualTrajectory(snapshot).filter((row) => row.itemId === itemId) };
    },
    record(opinion: FeedbackRequest) {
      if ((competing && annotations.length === 1) || (mode === "first" && !annotations.length)) {
        append(
          reply,
          mode === "similar"
            ? {
                text: "The summary covers deployment and rollback.\nPlease link the production checklist before sign-off.",
              }
            : { rating: "positive", text: "Please link the change log." },
          latest(reply.id)?.id,
        );
        interrupt = mode === "interrupted";
      }
      if (
        mode === "interrupted" &&
        annotations.length === 2 &&
        opinion.supersedesId === annotations[1]?.id
      ) {
        append(
          reply,
          { rating: "positive", text: "Please link the published change log." },
          opinion.supersedesId,
        );
      }
      const target = snapshot.items.find((item) => item.id === opinion.target.id);
      const current = latest(opinion.target.id);
      if (
        mode === "changed" ||
        target?.kind !== "assistant" ||
        opinion.sessionId !== target.sessionId ||
        opinion.historyId !== target.historyId ||
        opinion.digest !== target.evidenceDigest ||
        (opinion.ifAbsent && current) ||
        (opinion.supersedesId && opinion.supersedesId !== current?.id)
      ) {
        throw new VisualRefusal("source_changed", "The reply or its feedback changed.", true);
      }
      const note = append(target, opinion.payload, opinion.supersedesId);
      if (mode === "lost" && annotations.length === 1) throw VisualLostReply.checking(note);
      return note;
    },
  };
}
