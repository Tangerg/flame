import { useEffect } from "react";
import {
  type ComponentContext,
  type PluginComponentProps,
  type SessionReview,
  contributionTopic,
  watchRuntimeTopics,
  useTranslator,
  type Translate,
} from "@flame/component-sdk";
import { LIMITS } from "../contracts/limits";
import { METHODS, REVISION_TOOLS } from "../contracts/methods";
import { bindDeliverableOperations } from "./operations";
import { producedRevision } from "./produced-revision";
import { DELIVERABLES_VIEW, encodeTarget } from "./targets";
import { outstanding } from "./archive";
import { catalogs } from "./catalogs";
import { type Header } from "./types";
import { subscribeViewedRevisions, viewedRevision } from "./viewed-revision";

type Review = SessionReview & { needsAction: boolean };

async function readReviews(
  context: ComponentContext,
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
    for (const document of page.entries) heads.set(document.head, document);
    before = page.next;
  } while (before !== undefined);
  if (!heads.size) return [];

  const directory = await context.runtime.mcp
    .servers({ origin: "installation" }, signal)
    .autoPagingToArray();
  const server = directory.find(
    (entry) =>
      entry.release?.installationId === context.component.installationId &&
      entry.release.release === context.component.release &&
      entry.name === "deliverables",
  );
  if (!server) return [];
  const tools = await context.runtime.tools
    .list({}, signal)
    .autoPagingToArray();
  const matched = await Promise.all(
    REVISION_TOOLS.map(async (name) => {
      const reviews: Review[] = [];
      const tool = tools.find(
        ({ identity }) =>
          identity.origin === "mcp" &&
          identity.serverId === server.id &&
          identity.name === name,
      )?.identity;
      if (!tool) return reviews;
      const results = context.runtime.items.results(
        { tool, includeChildren, order: "desc" },
        signal,
      );
      for await (const page of results.pages()) {
        for (const { sessionId, content, blocks, structured } of page.items) {
          let payload = structured;
          if (content)
            payload = new TextDecoder("utf-8", { fatal: true }).decode(
              await context.runtime.content.read(content, signal),
            );
          else if (blocks[0]?.kind === "text") payload = blocks[0].text;
          const revision = producedRevision(payload);
          if (!revision || revision.operation !== name) continue;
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

export function DeliverableReviews({ context, locale }: PluginComponentProps) {
  const t = useTranslator(catalogs, locale);
  const register = context.registerSessionReviews;
  useEffect(() => {
    if (!register) return;
    const controller = new AbortController();
    const signal = AbortSignal.any([context.signal, controller.signal]);
    const installation = context.component.installationId;
    let reviews: readonly Review[] = [];
    let unregister: (() => void) | undefined;
    let reading = false;
    let dirty = false;

    const publish = () => {
      if (signal.aborted) return;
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
    const warn = (error: unknown) => {
      if (!signal.aborted)
        console.error("deliverables: pending reviews unavailable", error);
    };
    const stopStorage = subscribeViewedRevisions(installation, publish);
    void context
      .track(async () => {
        const capabilities = await context.runtime.runtime.describe(signal);
        if (
          !capabilities.features.includes("toolResultHistory") ||
          signal.aborted
        )
          return;
        const includeChildren = capabilities.features.includes("childRuns");
        await watchRuntimeTopics(
          context.runtime,
          {
            topics: [
              contributionTopic(context),
              { name: "sessions" },
              { name: "runs" },
            ],
          },
          signal,
          () => {
            dirty = true;
            if (reading) return;
            reading = true;
            void context
              .track(async () => {
                try {
                  while (dirty && !signal.aborted) {
                    dirty = false;
                    try {
                      reviews = await readReviews(
                        context,
                        includeChildren,
                        t,
                        signal,
                      );
                      publish();
                    } catch (error) {
                      warn(error);
                    }
                  }
                } finally {
                  reading = false;
                }
              })
              .catch(warn);
          },
        );
      })
      .catch(warn);
    return () => {
      controller.abort();
      stopStorage();
      unregister?.();
    };
  }, [context, register, t]);
  return null;
}
