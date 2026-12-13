import { useMemo, useState } from "react";
import type { Translate } from "@flame/component-sdk";
import {
  Button,
  Callout,
  Checkbox,
  Disclosure,
  Metadata,
  RecordBody,
  RecordGroup,
  Toolbar,
  Label,
} from "@flame/ui";
import { parseJSON, projectNumbers } from "@frame/sdk/json";
import { METHODS } from "../contracts/methods";
import { formatTimestamp } from "./archive";
import { edited, type Draft } from "./live-draft";
import type { LiveEditor, LiveState } from "./live";
import type { Suggestion } from "./types";

type SuggestionMerge<Layout, Operation> = (
  draft: Draft<Operation>,
  layout: Layout,
  offered: Operation[],
) => Draft<Operation>;

function SuggestionCard<T, Operation>({
  state,
  live,
  suggestion,
  merge,
  describe,
  dateTime,
  t,
}: {
  state: LiveState;
  live: LiveEditor<T, Operation>;
  suggestion: Suggestion;
  merge: SuggestionMerge<T, Operation>;
  describe(operation: Operation): string;
  dateTime: Intl.DateTimeFormat;
  t: Translate;
}) {
  const operations = useMemo(
    () =>
      (
        projectNumbers(parseJSON(suggestion.operationsJSON)) as {
          operations: Operation[];
        }
      ).operations,
    [suggestion.operationsJSON],
  );
  const [chosen, setChosen] = useState<ReadonlySet<number>>(
    () => new Set(operations.keys()),
  );
  const draft = live.draft;
  const elsewhere =
    !!draft?.operations.length && draft.base !== suggestion.revision;
  const projection =
    live.viewed === suggestion.revision
      ? live.read?.value
      : live.pending === suggestion.revision
        ? live.baseRead?.value
        : undefined;
  const needsProjection =
    !!draft?.operations.length && projection === undefined;
  const settle = (outcome: "adopted" | "dismissed") =>
    state.run(METHODS.settle, {
      id: suggestion.documentId,
      suggestion: suggestion.id,
      outcome,
      chosen: outcome === "adopted" ? [...chosen].sort((a, b) => a - b) : [],
    });
  return (
    <RecordGroup>
      <Metadata>
        {t(`comments.author.${suggestion.author.origin}`)} ·{" "}
        {formatTimestamp(suggestion.createdAt, dateTime)} ·{" "}
        {t("suggestions.revision", { id: suggestion.revision.slice(0, 12) })}
      </Metadata>
      {suggestion.note && <RecordBody>{suggestion.note}</RecordBody>}
      {operations.map((operation, index) => (
        <Checkbox
          key={index}
          checked={chosen.has(index)}
          onCheckedChange={(checked) => {
            const next = new Set(chosen);
            if (checked) next.add(index);
            else next.delete(index);
            setChosen(next);
          }}
        >
          <Checkbox.Content>
            <Checkbox.Control>
              <Checkbox.Indicator />
            </Checkbox.Control>
            <Label>{describe(operation)}</Label>
          </Checkbox.Content>
        </Checkbox>
      ))}
      {elsewhere && <Callout kind="note">{t("suggestions.elsewhere")}</Callout>}
      <Toolbar label={t("suggestions.actions")}>
        <Button
          variant="primary"
          disabled={
            state.blocked || elsewhere || needsProjection || !chosen.size
          }
          onClick={() => {
            const offered = operations.filter((_, index) => chosen.has(index));
            const base = suggestion.revision;
            let accepted = false;
            live.setDraft((current) => {
              if (current?.operations.length) {
                if (current.base !== base || projection === undefined)
                  return current;
                accepted = true;
                return merge(current, projection, offered);
              }
              accepted = true;
              return current?.base === base
                ? edited(current, offered)
                : { base, operations: offered, undo: [] };
            });
            if (accepted) void settle("adopted");
          }}
        >
          {t("suggestions.adopt")}
        </Button>
        <Button
          disabled={state.blocked}
          onClick={() => void settle("dismissed")}
          variant="ghost"
        >
          {t("suggestions.dismiss")}
        </Button>
      </Toolbar>
    </RecordGroup>
  );
}

// Pending suggestions for the document. Adopting fills the local draft, which
// the person still reviews and saves; a suggestion on an earlier revision
// reaches the head through the draft's own reconciliation.
export function Suggestions<T, Operation>({
  state,
  live,
  merge,
  describe,
  dateTime,
  t,
}: {
  state: LiveState;
  live: LiveEditor<T, Operation>;
  merge: SuggestionMerge<T, Operation>;
  describe(operation: Operation): string;
  dateTime: Intl.DateTimeFormat;
  t: Translate;
}) {
  const pending =
    state.suggestions?.value?.entries.filter(
      (entry) =>
        entry.status === "pending" && entry.documentId === live.documentId,
    ) ?? [];
  const failure = state.suggestions?.error;
  if (!pending.length && !failure) return null;
  return (
    <Disclosure defaultOpen>
      <Disclosure.Heading>
        <Disclosure.Trigger>
          {t("suggestions.title", { count: pending.length })}
          <Disclosure.Indicator />
        </Disclosure.Trigger>
      </Disclosure.Heading>
      <Disclosure.Content>
        <Disclosure.Body>
          {failure && (
            <Callout kind="warning">
              {t("annotations.incomplete")} {failure}{" "}
              <Button variant="ghost" onClick={() => void state.refresh()}>
                {t("refresh")}
              </Button>
            </Callout>
          )}
          {pending.map((suggestion) => (
            <SuggestionCard
              key={suggestion.id}
              state={state}
              live={live}
              suggestion={suggestion}
              merge={merge}
              describe={describe}
              dateTime={dateTime}
              t={t}
            />
          ))}
        </Disclosure.Body>
      </Disclosure.Content>
    </Disclosure>
  );
}
