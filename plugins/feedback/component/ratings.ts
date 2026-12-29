import {
  isVersionConflict,
  type SessionComponentContext,
} from "@flame/component-sdk";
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

export function sameFeedback(a: Draft, b: Draft) {
  return a.rating === b.rating && a.text === b.text;
}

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
  if (rating) {
    payload.rating = rating;
  } else {
    delete payload.rating;
  }
  if (text) {
    payload.text = text;
  } else {
    delete payload.text;
  }
  return {
    sessionId,
    historyId,
    source,
    target: { type: "Item", id: itemId },
    digest,
    payload,
    ...(previous ? { supersedesId: previous.id } : { ifAbsent: true }),
  };
}

type Original = { key: string; request: FeedbackRequest };
export type Action = Rating | "edit" | Draft;
type Selection = {
  accepted?: Annotation;
  observed?: string;
  unread?: boolean;
  busy?: Rating | "edit";
  failure?: {
    action: Action;
    cause?: unknown;
    original?: Original;
    refresh?: "unread" | "changed";
  };
};

type Outcome = Selection & { compare?: Draft };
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

  observe(
    key: string,
    context: SessionComponentContext,
    source: Source,
    target: Target,
    annotationCount: string,
  ) {
    const before = this.read(key);
    if (
      context.signal.aborted ||
      before.observed === annotationCount ||
      before.busy ||
      before.failure?.original
    ) {
      return;
    }
    const controller = new AbortController();
    const apply = (next: Selection) => {
      if (
        !controller.signal.aborted &&
        !context.signal.aborted &&
        this.read(key) === before
      ) {
        this.publish(key, next);
      }
    };
    void context
      .track((signal) =>
        current(
          context,
          source,
          target,
          AbortSignal.any([signal, controller.signal]),
        ),
      )
      .then(
        (accepted) => apply({ accepted, observed: annotationCount }),
        () => apply({ ...before, unread: true }),
      );
    return () => controller.abort();
  }

  async perform(
    key: string,
    context: SessionComponentContext,
    source: Source,
    target: Target,
    action: Action,
    observed?: string,
  ): Promise<Outcome | undefined> {
    const state = this.read(key);
    if (this.signal.aborted || context.signal.aborted || state.busy) return;
    const failure = state.failure;
    const original = failure?.original;
    if (original && action !== failure.action) return;
    let accepted = state.accepted;
    const retryRead = failure?.refresh && failure.action === action;
    this.publish(key, {
      accepted,
      busy: typeof action === "string" ? action : "edit",
      failure: original || retryRead ? failure : undefined,
    });
    const read = () =>
      context.track((signal) => current(context, source, target, signal));
    const refresh = async (draft: Draft): Promise<Outcome> => {
      try {
        accepted = await read();
      } catch (cause) {
        return this.publish(key, {
          accepted,
          failure: { action: draft, cause, refresh: "unread" },
        });
      }
      if (!accepted || accepted.id === draft.previous?.id) {
        return this.publish(key, {
          accepted,
          failure: { action: draft, refresh: "changed" },
        });
      }
      const latest = this.publish(key, { accepted, observed });
      if (sameFeedback(draft, edit(accepted))) return latest;
      return { accepted, compare: draft };
    };
    if (retryRead && typeof action === "object") return refresh(action);
    let pending: Original | undefined;
    try {
      if (typeof action === "string") {
        accepted = await read();
        const draft = edit(accepted);
        if (action === "edit" || draft.rating === action) {
          return this.publish(key, { accepted, observed });
        }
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
      const unknown =
        mutationSettlementIsUnknown(cause) ||
        cause instanceof MutationJournalError;
      if (
        pending &&
        !unknown &&
        typeof action === "object" &&
        isVersionConflict(cause)
      ) {
        return refresh(action);
      }
      return this.publish(key, {
        accepted,
        failure: {
          action,
          cause,
          original: !pending ? original : unknown ? pending : undefined,
        },
      });
    }
  }
}
