import { useEffect, useLayoutEffect, useMemo, useRef, useState } from "react";
import {
  failureText,
  useKeptState,
  type Translate,
} from "@flame/component-sdk";
import {
  Button,
  ChoiceList,
  ChoiceOption,
  ConfirmDialog,
  DialogPresence,
  Disclosure,
  InlineDiff,
  ListRow,
  Metadata,
  Notice,
  RecordBody,
  RecordGroup,
  RecordMeta,
  RecordSummary,
  Toolbar,
  formatMoment,
  handoffFocus,
  useFocusReturn,
} from "@flame/ui";
import { parseJSON, projectNumbers } from "@frame/sdk/json";
import { z } from "zod/v4";
import { METHODS } from "../contracts/methods";
import { formatTimestamp } from "./archive";
import { choiceRanges } from "./assessments";
import type { Draft } from "./live-draft";
import type { LiveEditor, LiveState } from "./live";
import { suggestionDraft, type SuggestionMerge } from "./suggestion-draft";
import type { Suggestion } from "./types";

const selections = z.record(z.string(), z.array(z.string()));

type Change = { title: string; original: string; revised: string };

interface Props<T, Operation> {
  state: LiveState;
  live: LiveEditor<T, Operation>;
  merge: SuggestionMerge<T, Operation>;
  describe(operation: Operation, base: T): Change;
  dateTime: Intl.DateTimeFormat;
  t: Translate;
}

function Edit({ change, locale }: { change: Change; locale: string }) {
  return (
    <RecordSummary
      title={change.title}
      description={
        <InlineDiff
          original={change.original}
          revised={change.revised}
          locale={locale}
        />
      }
    />
  );
}

interface RowProps<T, Operation> extends Props<T, Operation> {
  suggestion: Suggestion;
  selection?: string[];
  onSelect(value: string[] | undefined): void;
}

type Decision<Operation> = {
  pending: boolean;
  chosen: number[];
  replace?: { from: Draft<Operation> | undefined; draft: Draft<Operation> };
};

function SuggestedEdits<T, Operation>({
  live,
  suggestion,
  merge,
  describe,
  dateTime,
  t,
  selection,
  onSelect,
  state,
  disabled,
  apply,
  confirm,
}: RowProps<T, Operation> & {
  disabled: boolean;
  apply(
    trigger: HTMLButtonElement,
    chosen: number[],
    draft: Draft<Operation>,
  ): void;
  confirm(trigger: HTMLButtonElement, decision: Decision<Operation>): void;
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
  const locale = dateTime.resolvedOptions().locale;
  const pending = suggestion.status === "pending";
  const values = operations.map((_, index) => String(index));
  const selected = selection && new Set(selection);
  const chosen = pending
    ? selected
      ? values.filter((key) => selected.has(key))
      : values
    : suggestion.chosen.map(String);
  const indexes = chosen.map(Number);
  const source =
    live.viewed === suggestion.revision
      ? live.read?.value
      : live.pending === suggestion.revision
        ? live.baseRead?.value
        : undefined;
  const { draft } = live;
  const elsewhere =
    !!draft?.operations.length && draft.base !== suggestion.revision;
  const inDraft = draft?.origins?.some(
    (link) =>
      link.step === draft.undo.length && link.suggestion === suggestion.id,
  );
  const published = !pending && suggestion.publication;
  const restorable = suggestion.status === "adopted" && !published && !inDraft;
  const awaitingSource =
    source === undefined && suggestion.revision === live.viewed;
  const author = t(`comments.author.${suggestion.author.origin}`);
  return (
    <RecordGroup>
      <RecordMeta>
        {author}
        <time
          dateTime={suggestion.createdAt}
          title={formatTimestamp(suggestion.createdAt, dateTime)}
        >
          {formatMoment(locale, suggestion.createdAt)}
        </time>
      </RecordMeta>
      {pending && suggestion.note && <RecordBody>{suggestion.note}</RecordBody>}
      {source !== undefined ? (
        pending ? (
          <ChoiceList
            multiple
            aria-label={suggestion.note || t("suggestions.actions")}
            value={chosen}
            values={values}
            pending={disabled}
            onValueChange={(next) =>
              onSelect(next.length === values.length ? undefined : next)
            }
          >
            {operations.map((operation, index) => {
              const change = describe(operation, source);
              const key = String(index);
              return (
                <ChoiceOption
                  key={key}
                  multiple
                  value={key}
                  selected={!selected || selected.has(key)}
                  label={change.title}
                  description={t("suggestions.comparison", {
                    original: change.original,
                    revised: change.revised,
                  })}
                  pending={disabled}
                >
                  <Edit change={change} locale={locale} />
                </ChoiceOption>
              );
            })}
          </ChoiceList>
        ) : (
          operations.map((operation, index) =>
            suggestion.status === "dismissed" || indexes.includes(index) ? (
              <Edit
                key={index}
                change={describe(operation, source)}
                locale={locale}
              />
            ) : null,
          )
        )
      ) : (
        live.viewed !== suggestion.revision && (
          <Notice
            action={{
              label: t("suggestions.open"),
              onClick: () => live.open(suggestion.revision),
            }}
          >
            {t("suggestions.different")}
          </Notice>
        )
      )}
      {(pending || restorable) && source !== undefined && elsewhere && (
        <Notice>{t("suggestions.elsewhere")}</Notice>
      )}
      {!awaitingSource && (pending || restorable || published) && (
        <Toolbar label={t("suggestions.actions")}>
          {(pending || restorable) && source !== undefined && (
            <Button
              variant={pending ? "primary" : "ghost"}
              disabled={disabled || elsewhere || !chosen.length}
              onClick={(event) => {
                const next = suggestionDraft(
                  draft,
                  suggestion,
                  source,
                  operations,
                  indexes,
                  merge,
                );
                if (next.replaces)
                  confirm(event.currentTarget, {
                    pending,
                    chosen: indexes,
                    replace: { from: draft, draft: next.draft },
                  });
                else apply(event.currentTarget, indexes, next.draft);
              }}
            >
              {pending ? t("suggestions.adopt") : t("suggestions.restore")}
            </Button>
          )}
          {pending && (
            <Button
              disabled={disabled}
              variant="ghost"
              onClick={(event) =>
                confirm(event.currentTarget, { pending, chosen: [] })
              }
            >
              {t("suggestions.dismiss")}
            </Button>
          )}
          {pending && source !== undefined && (
            <Metadata>
              {t("suggestions.selection", {
                selected: chosen.length,
                total: values.length,
              })}
            </Metadata>
          )}
          {published && (
            <Button
              variant="ghost"
              onClick={() =>
                state.open({
                  id: suggestion.documentId,
                  revision: published.revision,
                  changes: true,
                })
              }
            >
              {t("suggestions.published", {
                items: choiceRanges(published.choices, locale),
              })}
            </Button>
          )}
        </Toolbar>
      )}
    </RecordGroup>
  );
}

function SuggestionRow<T, Operation>(props: RowProps<T, Operation>) {
  const { state, live, suggestion, dateTime, t } = props;
  const locale = dateTime.resolvedOptions().locale;
  const pending = suggestion.status === "pending";
  const row = useRef<HTMLElement>(null);
  const summary = useRef<HTMLButtonElement>(null);
  useLayoutEffect(() => {
    const record = row.current;
    if (record && record.ownerDocument.activeElement === record)
      summary.current?.focus({ preventScroll: true });
  }, [pending]);
  const [decision, decide] = useState<Decision<Operation>>();
  const { openedFrom, finalFocus } = useFocusReturn();
  const disabled = state.blocked || live.saving || live.switching;
  const changed =
    decision &&
    (decision.pending !== pending ||
      (decision.replace && decision.replace.from !== live.draft));
  function apply(chosen: number[], draft?: Draft<Operation>) {
    if (disabled) return;
    if (!pending) {
      if (draft) live.setDraft(draft);
      return;
    }
    void state.run(
      METHODS.settle,
      {
        id: suggestion.documentId,
        suggestion: suggestion.id,
        outcome: draft ? "adopted" : "dismissed",
        chosen,
      },
      () => {
        if (draft) live.setDraft(draft);
      },
    );
  }
  const body = (
    <SuggestedEdits
      {...props}
      disabled={disabled}
      apply={(trigger, choices, draft) => {
        handoffFocus(trigger, summary.current ?? row.current);
        apply(choices, draft);
      }}
      confirm={(trigger, next) => {
        openedFrom(trigger, summary.current ?? row.current ?? trigger);
        decide(next);
      }}
    />
  );
  return (
    <ListRow
      ref={row}
      tabIndex={-1}
      aria-label={suggestion.note || t("suggestions.actions")}
    >
      {pending ? (
        body
      ) : (
        <Disclosure
          triggerRef={summary}
          summary={
            <RecordSummary
              title={
                suggestion.status === "dismissed"
                  ? t("suggestions.dismissed")
                  : t("suggestions.chosen", {
                      items: choiceRanges(suggestion.chosen, locale),
                    })
              }
              description={suggestion.note}
              time={
                <time
                  dateTime={suggestion.settledAt}
                  title={formatTimestamp(suggestion.settledAt, dateTime)}
                >
                  {formatMoment(locale, suggestion.settledAt)}
                </time>
              }
            />
          }
        >
          {body}
        </Disclosure>
      )}
      <DialogPresence>
        {decision && (
          <ConfirmDialog
            open
            finalFocus={() => {
              const target = finalFocus();
              return target === row.current && summary.current
                ? summary.current
                : target;
            }}
            destructive
            title={t(
              !decision.replace
                ? "suggestions.dismissTitle"
                : "suggestions.replaceTitle",
            )}
            description={t(
              !decision.replace
                ? "suggestions.dismissHelp"
                : "suggestions.replaceHelp",
            )}
            confirmLabel={t(
              !decision.replace ? "suggestions.dismiss" : "suggestions.replace",
            )}
            cancelLabel={t("common.cancel")}
            disabled={disabled || changed}
            onCancel={() => decide(undefined)}
            onConfirm={() => {
              const target = summary.current ?? row.current;
              if (target) openedFrom(target);
              decide(undefined);
              apply(decision.chosen, decision.replace?.draft);
            }}
          >
            {suggestion.note && <RecordBody>{suggestion.note}</RecordBody>}
            {changed && (
              <Notice status="warning">
                {t(
                  decision.pending !== pending
                    ? "suggestions.changed"
                    : "suggestions.draftChanged",
                )}
              </Notice>
            )}
          </ConfirmDialog>
        )}
      </DialogPresence>
    </ListRow>
  );
}

export function Suggestions<T, Operation>(props: Props<T, Operation>) {
  const { state, live, t } = props;
  const [selected, keep] = useKeptState(
    state.context,
    "suggestion-choices",
    (value) => selections.safeParse(value).data,
  );
  const snapshot = state.suggestions?.value;
  useEffect(() => {
    if (!snapshot) return;
    keep((previous) => {
      if (!previous) return previous;
      const settled = snapshot.entries.filter(
        (item) => item.status !== "pending" && previous[item.id],
      );
      if (!settled.length) return previous;
      const next = { ...previous };
      for (const item of settled) delete next[item.id];
      return Object.keys(next).length ? next : undefined;
    });
  }, [snapshot, keep]);
  const entries =
    snapshot?.entries.filter((entry) => entry.documentId === live.documentId) ??
    [];
  const pending = entries.filter((entry) => entry.status === "pending");
  const settled = entries.filter((entry) => entry.status !== "pending");
  const failure = state.suggestions?.error;
  if (!entries.length && failure === undefined) return null;
  const label = pending.length
    ? t("suggestions.title", { count: pending.length })
    : t("suggestions.history");
  return (
    <Disclosure
      defaultOpen={!!pending.length || failure !== undefined}
      summary={label}
    >
      {failure !== undefined && (
        <Notice
          status="warning"
          title={t("annotations.incomplete")}
          action={{ label: t("common.retry"), onClick: state.refresh }}
        >
          {failureText(failure, t)}
        </Notice>
      )}
      <RecordGroup variant="list" aria-label={label}>
        {[...pending, ...settled].map((suggestion) => (
          <SuggestionRow
            key={suggestion.id}
            {...props}
            suggestion={suggestion}
            selection={selected?.[suggestion.id]}
            onSelect={(value) =>
              keep((previous) => {
                const next = { ...previous };
                if (value) next[suggestion.id] = value;
                else delete next[suggestion.id];
                return Object.keys(next).length ? next : undefined;
              })
            }
          />
        ))}
      </RecordGroup>
    </Disclosure>
  );
}
