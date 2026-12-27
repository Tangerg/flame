import type {
  Annotation,
  FeedbackRequest,
  ListTrajectoryRequest,
  Source,
} from "@flame/runtime-client/wire";
import type { RuntimeAgentSessionSnapshot } from "./agentSessionSnapshots";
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
  const item = reply && visualTrajectory(snapshot).find((row) => row.itemId === reply.id);
  if (!reply?.evidenceDigest || !item) throw new Error("A recorded reply is required to rate it");
  const digest = reply.evidenceDigest;
  const annotations: Annotation[] = [];
  const append = (payload: unknown) => {
    const note: Annotation = {
      sessionId: reply.sessionId,
      digest,
      source: VISUAL_FEEDBACK_BINDING,
      target: { type: "Item", id: reply.id },
      payload,
      supersedesId: annotations.at(-1)?.id,
      author: { kind: "owner", id: "local" },
      createdAt: new Date().toISOString(),
      id: crypto.randomUUID(),
    };
    annotations.push(note);
    return note;
  };
  const competing = mode === "conflict" || mode === "interrupted";
  if (competing) append({ text: "Please add a source." });
  let interrupt = mode === "unread";
  return {
    read({ itemId }: ListTrajectoryRequest) {
      if (interrupt) {
        interrupt = false;
        throw new VisualRefusal("unavailable", "Feedback is unavailable.");
      }
      return { items: itemId === reply.id ? [{ ...item, annotations: [...annotations] }] : [] };
    },
    record(opinion: FeedbackRequest) {
      if (competing && annotations.length === 1) {
        append({ rating: "positive", text: "Please link the change log." });
        interrupt = mode === "interrupted";
      }
      if (
        mode === "interrupted" &&
        annotations.length === 2 &&
        opinion.supersedesId === annotations[1]?.id
      )
        append({ rating: "positive", text: "Please link the published change log." });
      if (
        mode === "changed" ||
        opinion.target.id !== reply.id ||
        opinion.sessionId !== reply.sessionId ||
        opinion.historyId !== reply.historyId ||
        opinion.digest !== digest ||
        opinion.supersedesId !== annotations.at(-1)?.id
      )
        throw new VisualRefusal("source_changed", "The reply or its feedback changed.", true);
      const note = append(opinion.payload);
      if (mode === "lost" && annotations.length === 1) throw VisualLostReply.checking(note);
      return note;
    },
  };
}
