import { matchesPluginTool } from "@flame/runtime-client";
import { useEffect } from "react";
import {
  type WorkbenchContext,
  type PluginComponentProps,
  type SessionReview,
  contributionTopic,
  useRuntimeSnapshot,
  useTranslator,
  type Translate,
} from "@flame/component-sdk";
import { LIMITS } from "../contracts/limits";
import { METHODS } from "../contracts/methods";
import { bindDeliverableOperations } from "./operations";
import { DELIVERABLES_VIEW, encodeTarget } from "./targets";
import { outstanding } from "./archive";
import { catalogs } from "./catalogs";
import { useViewedRevisions } from "./viewed-revisions";

type Review = SessionReview & { needsAction: boolean };

async function readReviews(
  context: WorkbenchContext,
  includeChildren: boolean,
  t: Translate,
  signal: AbortSignal,
): Promise<Review[]> {
  const operations = bindDeliverableOperations(context);
  const reviews: Review[] = [];
  let before: string | undefined;
  do {
    const page = await operations.query(
      METHODS.list,
      { limit: LIMITS.pageSize, ...(before ? { before } : {}) },
      signal,
    );
    before = page.next;
    const invocationIds = page.entries.flatMap(
      ({ headCall }) => headCall?.invocationId ?? [],
    );
    if (!invocationIds.length) continue;

    const { origins } = await context.runtime.items.resultOrigins(
      { invocationIds, includeChildren },
      signal,
    );
    for (const document of page.entries) {
      const { headCall } = document;
      if (!headCall) continue;
      const origin = origins[headCall.invocationId];
      if (
        !origin ||
        !matchesPluginTool(
          origin.tool,
          context.component,
          `deliverables_${headCall.operation}`,
        )
      ) {
        continue;
      }
      const action = outstanding(document, t);
      reviews.push({
        id: document.head,
        needsAction: !!action,
        sessionId: origin.sessionId,
        title: [document.title, action].filter(Boolean).join(" · "),
        componentId: DELIVERABLES_VIEW,
        target: encodeTarget({
          document: document.id,
          revision: document.head,
        }),
      });
    }
  } while (before !== undefined);
  return reviews;
}

/** Offer reviews for recorded revisions that are still the head of a document. */
export function DeliverableReviews({ context, locale }: PluginComponentProps) {
  const t = useTranslator(catalogs, locale);
  const register = context.registerSessionReviews;
  const revisions = useViewedRevisions(context);
  const capabilities = useRuntimeSnapshot(context, [], async (signal) => {
    if (!register) return;
    const { features } = await context.runtime.runtime.describe(signal);
    if (features.includes("toolResultHistory")) {
      return { includeChildren: features.includes("childRuns") };
    }
  });
  const history = capabilities.value;
  const { value: reviews, error } = useRuntimeSnapshot(
    context,
    history
      ? [contributionTopic(context), { name: "sessions" }, { name: "runs" }]
      : [],
    async (signal) => {
      if (history) {
        return readReviews(context, history.includeChildren, t, signal);
      }
    },
    { refreshOn: locale },
  );

  const failure = capabilities.error ?? error;
  useEffect(() => {
    if (failure) {
      console.error("deliverables: pending reviews unavailable", failure);
    }
  }, [failure]);
  useEffect(() => {
    if (!register || !reviews?.length || context.signal.aborted) return;
    return register(
      reviews
        .filter(
          ({ id, needsAction }) =>
            needsAction || revisions.get(id).viewed === false,
        )
        .map(({ needsAction: _, ...review }) => review),
    );
  }, [context, register, reviews, revisions]);
  return null;
}
