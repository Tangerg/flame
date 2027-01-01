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
import { subscribeViewedRevisions, viewedRevision } from "./viewed-revision";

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
        origin?.tool.origin !== "plugin" ||
        origin.tool.installationId !== context.component.installationId ||
        origin.tool.fingerprint !== context.component.release ||
        origin.tool.name !== `deliverables_${headCall.operation}`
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
    if (!register || !reviews?.length) return;
    const installation = context.component.installationId;
    let unregister: (() => void) | undefined;
    const publish = () => {
      if (context.signal.aborted) return;
      unregister?.();
      unregister = register(
        reviews
          .filter(
            ({ id, needsAction }) =>
              needsAction || viewedRevision(installation, id) === false,
          )
          .map(({ needsAction: _, ...review }) => review),
      );
    };
    publish();
    const stop = subscribeViewedRevisions(installation, publish);
    return () => {
      stop();
      unregister?.();
    };
  }, [context, register, reviews]);
  return null;
}
