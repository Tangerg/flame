import type { Annotation, Source } from "@flame/runtime-client/wire";

import { useSyncExternalStore } from "react";
import {
  defineComponent,
  failureText,
  useTranslator,
  type ComponentContext,
  type PluginComponentProps,
} from "@flame/component-sdk";
import {
  mutationSettlementIsUnknown,
  type MutationPromise,
} from "@flame/runtime-client";
import { Button, Tooltip, Icon } from "@flame/ui";
import { ThumbsUp, ThumbsDown } from "@flame/icons/react";
import { catalogs } from "./catalogs";
import { ratings as choices } from "./ratings.generated";

type FeedbackRating = (typeof choices)[keyof typeof choices];

function recordedRating(entry?: Annotation) {
  const payload = entry?.payload;
  if (
    payload &&
    typeof payload === "object" &&
    "rating" in payload &&
    (payload.rating === choices.positive || payload.rating === choices.negative)
  )
    return payload.rating;
}

function sameSource(a: Source, b: Source) {
  return (
    a.installationId === b.installationId &&
    a.release === b.release &&
    a.contributionId === b.contributionId &&
    a.contract === b.contract &&
    a.contractDigest === b.contractDigest
  );
}

type Attempt = { rating: FeedbackRating; command: MutationPromise<Annotation> };
type Selection = {
  accepted?: Annotation;
  busy?: boolean;
  unresolved?: Attempt;
  failure?: unknown;
};
const idle: Selection = Object.freeze({});

class MessageRatings {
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
    if (this.signal.aborted) return;
    this.selections.set(key, selection);
    this.listeners.forEach((listener) => listener());
  }
  async submit(
    key: string,
    rating: FeedbackRating,
    track: ComponentContext["track"],
    load: (signal: AbortSignal) => Promise<Annotation | undefined>,
    create: (previous?: Annotation) => MutationPromise<Annotation>,
  ) {
    const { accepted, busy, unresolved } = this.read(key);
    if (
      this.signal.aborted ||
      busy ||
      (unresolved && unresolved.rating !== rating)
    )
      return;
    this.publish(key, { accepted, busy: true });
    let attempt = unresolved;
    try {
      const latest = unresolved ? accepted : await track(load);
      if (!unresolved && recordedRating(latest) === rating) {
        this.publish(key, { accepted: latest });
        return;
      }
      const command = track(() =>
        unresolved ? unresolved.command.retry() : create(latest),
      );
      attempt = { rating, command };
      const annotation = await command;
      this.publish(key, { accepted: annotation });
    } catch (failure) {
      this.publish(key, {
        accepted,
        failure,
        unresolved: mutationSettlementIsUnknown(failure) ? attempt : undefined,
      });
    }
  }
}

export const RateResponse = defineComponent((source) => {
  const ratings = new MessageRatings(source.signal);
  return function FeedbackAction({ context, locale }: PluginComponentProps) {
    const message = context.message;
    const binding = context.binding;
    const t = useTranslator(catalogs, locale);
    const key = JSON.stringify([
      message?.sessionId,
      message?.historyId,
      message?.feedback?.digest,
      binding?.release,
      message?.itemId,
    ]);
    const state = useSyncExternalStore(ratings.subscribe, () =>
      ratings.read(key),
    );
    if (!message?.feedback || message.role !== "assistant" || !binding)
      return null;
    const { sessionId, historyId, itemId, feedback } = message;
    const source = feedback.sources.find((value) => sameSource(value, binding));
    if (!source) return null;
    const load = async (signal: AbortSignal) => {
      const { items } = await context.runtime.trajectory.list(
        { sessionId, historyId, itemId, kind: "item" },
        signal,
      );
      const annotations =
        items.find((entry) => entry.itemId === itemId)?.annotations ?? [];
      const superseded = new Set(
        annotations.map((entry) => entry.supersedesId),
      );
      return annotations.findLast(
        (entry) =>
          entry.digest === feedback.digest &&
          !superseded.has(entry.id) &&
          entry.author.kind === "owner" &&
          sameSource(source, entry.source) &&
          recordedRating(entry) !== undefined,
      );
    };
    return (
      <>
        {Object.values(choices).map((rating) => (
          <Tooltip key={rating}>
            <Button
              aria-label={t(rating === choices.positive ? "good" : "poor")}
              aria-pressed={recordedRating(state.accepted) === rating}
              disabled={
                state.busy ||
                Boolean(state.unresolved && state.unresolved.rating !== rating)
              }
              onClick={() =>
                void ratings.submit(
                  key,
                  rating,
                  context.track,
                  load,
                  (previous) =>
                    context.runtime.feedback.record({
                      sessionId,
                      historyId,
                      source,
                      target: feedback.ref,
                      digest: feedback.digest,
                      payload: { rating },
                      supersedesId: previous?.id,
                    }),
                )
              }
              variant="ghost"
              isIconOnly
              size="sm"
            >
              <Icon
                glyph={rating === choices.positive ? ThumbsUp : ThumbsDown}
                size="sm"
              />
            </Button>
            <Tooltip.Content>
              {t(rating === choices.positive ? "good" : "poor")}
            </Tooltip.Content>
          </Tooltip>
        ))}
        {state.failure != null && (
          <span role="alert">{failureText(state.failure, t("failed"))}</span>
        )}
      </>
    );
  };
});
