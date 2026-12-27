import type { SessionComponentContext } from "@flame/component-sdk";
import {
  mutationSettlementIsUnknown,
  MutationJournalError,
} from "@flame/runtime-client";
import type {
  Annotation,
  FeedbackRequest,
  Source,
} from "@flame/runtime-client/wire";
import { isJSONObject } from "@frame/sdk/json";
import { ratings } from "./ratings.generated";

export type Rating = (typeof ratings)[keyof typeof ratings];
export type Draft = {
  previous?: Annotation;
  rating?: Rating;
  text: string;
};

export function edit(previous?: Annotation): Draft {
  const payload = previous?.payload;
  const { rating, text } = isJSONObject(payload) ? payload : {};
  return {
    previous,
    rating:
      rating === ratings.positive || rating === ratings.negative
        ? rating
        : undefined,
    text: typeof text === "string" ? text : "",
  };
}

function sameParty(a?: Source, b?: Source) {
  return (
    a?.installationId === b?.installationId &&
    a?.contributionId === b?.contributionId
  );
}

async function current(
  { runtime }: SessionComponentContext,
  source: Source,
  target: Target,
  signal: AbortSignal,
) {
  const { sessionId, historyId, itemId, digest } = target;
  const [{ actor }, { items }] = await Promise.all([
    runtime.runtime.describe(signal),
    runtime.trajectory.list(
      { sessionId, historyId, itemId, kind: "item" },
      signal,
    ),
  ]);
  const annotations =
    items.find((entry) => entry.itemId === itemId)?.annotations ?? [];
  const superseded = new Set(annotations.map((entry) => entry.supersedesId));
  return annotations.findLast(
    (entry) =>
      entry.digest === digest &&
      entry.block === undefined &&
      !entry.span &&
      !entry.location &&
      !superseded.has(entry.id) &&
      entry.author.kind === actor.kind &&
      sameParty(entry.author.source, actor.source) &&
      sameParty(entry.source, source),
  );
}

interface Target {
  sessionId: string;
  historyId: string;
  itemId: string;
  digest: string;
}

function requestFor(
  source: Source,
  { sessionId, historyId, itemId, digest }: Target,
  { previous, rating, text }: Draft,
): FeedbackRequest {
  const before = previous?.payload;
  const payload = isJSONObject(before) ? { ...before } : {};
  if (rating) payload.rating = rating;
  else delete payload.rating;
  if (text) payload.text = text;
  else delete payload.text;
  return {
    sessionId,
    historyId,
    source,
    target: { type: "Item", id: itemId },
    digest,
    payload,
    supersedesId: previous?.id,
  };
}

type Original = { key: string; request: FeedbackRequest };
export type Action = Rating | "edit" | Draft;
type Selection = {
  accepted?: Annotation;
  busy?: Rating | "edit";
  failure?: {
    action: Action;
    cause: unknown;
    original?: Original;
  };
};
const idle: Selection = Object.freeze({});

export class MessageRatings {
  private readonly selections = new Map<string, Selection>();
  private readonly listeners = new Set<() => void>();
  constructor(private readonly signal: AbortSignal) {}

  read(key: string) {
    return this.selections.get(key) ?? idle;
  }

  subscribe = (listener: () => void) => {
    this.listeners.add(listener);
    return () => {
      this.listeners.delete(listener);
    };
  };

  private publish(key: string, selection: Selection) {
    if (!this.signal.aborted) {
      this.selections.set(key, selection);
      this.listeners.forEach((listener) => listener());
    }
    return selection;
  }

  async perform(
    key: string,
    context: SessionComponentContext,
    source: Source,
    target: Target,
    action: Action,
  ) {
    const state = this.read(key);
    if (this.signal.aborted || context.signal.aborted || state.busy) return;
    const original = state.failure?.original;
    if (original && action !== state.failure?.action) return;
    let accepted = state.accepted;
    this.publish(key, {
      accepted,
      busy: typeof action === "string" ? action : "edit",
      failure: original ? state.failure : undefined,
    });
    let pending: Original | undefined;
    try {
      if (typeof action === "string") {
        accepted = await context.track((signal) =>
          current(context, source, target, signal),
        );
        const draft = edit(accepted);
        if (action === "edit" || draft.rating === action)
          return this.publish(key, { accepted });
        action = { ...draft, rating: action };
      }
      const request = original?.request ?? requestFor(source, target, action);
      const { feedback } = context.runtime;
      const command = context.track(() =>
        original
          ? feedback.retry(original.key, request)
          : feedback.record(request),
      );
      pending = { key: command.idempotencyKey, request };
      return this.publish(key, { accepted: await command });
    } catch (cause) {
      return this.publish(key, {
        accepted,
        failure: {
          action,
          cause,
          original: !pending
            ? original
            : mutationSettlementIsUnknown(cause) ||
                cause instanceof MutationJournalError
              ? pending
              : undefined,
        },
      });
    }
  }
}
