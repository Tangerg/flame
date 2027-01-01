import { readToolResult } from "@flame/runtime-client";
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
import { METHODS, REVISION_OPERATIONS } from "../contracts/methods";
import { bindDeliverableOperations } from "./operations";
import { producedRevision } from "./produced-revision";
import { DELIVERABLES_VIEW, encodeTarget } from "./targets";
import { outstanding } from "./archive";
import { catalogs } from "./catalogs";
import type { Header } from "./types";
import { subscribeViewedRevisions, viewedRevision } from "./viewed-revision";

type Review = SessionReview & { needsAction: boolean };

async function readReviews(
  context: WorkbenchContext,
  includeChildren: boolean,
  t: Translate,
  signal: AbortSignal,
): Promise<Review[]> {
  const operations = bindDeliverableOperations(context);
  const heads = new Map<string, Header>();
  let before: string | undefined;
  do {
    const page = await operations.query(
      METHODS.list,
      { limit: LIMITS.pageSize, ...(before ? { before } : {}) },
      signal,
    );
    for (const document of page.entries) {
      heads.set(document.head, document);
    }
    before = page.next;
  } while (before !== undefined);
  if (!heads.size) return [];

  const tools = await context.runtime.tools
    .list({}, signal)
    .autoPagingToArray();
  const matched = await Promise.all(
    REVISION_OPERATIONS.map(async (operation) => {
      const reviews: Review[] = [];
      const tool = tools.find(
        ({ identity }) =>
          identity.origin === "plugin" &&
          identity.installationId === context.component.installationId &&
          identity.name === `deliverables_${operation}`,
      )?.identity;
      if (!tool) return reviews;
      const results = context.runtime.items.results(
        { tool, includeChildren, order: "desc" },
        signal,
      );
      for await (const page of results.pages()) {
        for (const result of page.items) {
          const { sessionId } = result;
          const revision = producedRevision(
            await readToolResult(context.runtime, result, signal),
          );
          if (revision?.operation !== operation) continue;
          const document = heads.get(revision.id);
          if (!document || document.id !== revision.documentId) continue;
          const action = outstanding(document, t);
          reviews.push({
            id: revision.id,
            needsAction: !!action,
            sessionId,
            title: [document.title, action].filter(Boolean).join(" · "),
            componentId: DELIVERABLES_VIEW,
            target: encodeTarget({
              document: document.id,
              revision: revision.id,
            }),
          });
        }
      }
      return reviews;
    }),
  );
  // Pages descend through history, so a fork's copy yields to the original result.
  const byRevision = new Map(
    matched.flat().map((review) => [review.id, review]),
  );
  return [...byRevision.values()];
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
      ? [
          contributionTopic(context),
          { name: "sessions" },
          { name: "runs" },
          { name: "tools" },
        ]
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
