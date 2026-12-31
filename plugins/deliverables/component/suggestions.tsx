import { useEffect, useMemo, useRef, useState } from "react";
import { failureText, type Translate } from "@flame/component-sdk";
import {
  EditList,
  ConfirmDialog,
  DialogPresence,
  Disclosure,
  Metadata,
  Notice,
  RecordBody,
  RecordExcerpt,
  RecordGroup,
  RecordMeta,
  RecordDisclosure,
  DecisionBar,
  RecordTime,
  handoffFocus,
  useFocusReturn,
} from "@flame/ui";
import { parseJSON, projectNumbers } from "@frame/sdk/json";
import { METHODS } from "../contracts/methods";
import { choiceRanges } from "./assessments";
import type { Draft } from "./live-draft";
import type { LiveEditor, LiveState } from "./live";
import { suggestionDraft, type SuggestionMerge } from "./suggestion-draft";
import type { Suggestion } from "./types";

type Change = { title: string; original: string; revised: string };

interface Props<T, Operation> {
  state: LiveState;
  live: LiveEditor<T, Operation>;
  merge: SuggestionMerge<T, Operation>;
  describe(operation: Operation, base: T): Change;
  dateTime: Intl.DateTimeFormat;
  t: Translate;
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
  return (
    <RecordGroup>
      {!pending && (
        <RecordMeta>
          {t(`comments.author.${suggestion.author.origin}`)}
          <RecordTime at={suggestion.createdAt} locale={locale} />
        </RecordMeta>
      )}
      {source !== undefined ? (
        <EditList
          label={suggestion.note || t("suggestions.actions")}
          locale={locale}
          items={operations.flatMap((operation, index) => {
            if (
              !pending &&
              suggestion.status !== "dismissed" &&
              !indexes.includes(index)
            ) {
              return [];
            }
            const { title, original, revised } = describe(operation, source);
            return [
              { key: String(index), title, lines: [{ original, revised }] },
            ];
          })}
          describe={(original, revised) =>
            t("suggestions.comparison", { original, revised })
          }
          selection={
            pending
              ? {
                  value: chosen,
                  pending: disabled,
                  onValueChange: (next) =>
                    onSelect(next.length === values.length ? undefined : next),
                }
              : undefined
          }
        />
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
        <DecisionBar
          label={t("suggestions.actions")}
          leading={
            pending &&
            source !== undefined && (
              <Metadata>
                {t("suggestions.selection", {
                  selected: chosen.length,
                  total: values.length,
                })}
              </Metadata>
            )
          }
        >
          {published && (
            <DecisionBar.Action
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
            </DecisionBar.Action>
          )}
          {pending && (
            <DecisionBar.Action
              disabled={disabled}
              variant="ghost"
              onClick={(event) =>
                confirm(event.currentTarget, { pending, chosen: [] })
              }
            >
              {t("suggestions.dismiss")}
            </DecisionBar.Action>
          )}
          {(pending || restorable) && source !== undefined && (
            <DecisionBar.Action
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
                if (next.replaces) {
                  confirm(event.currentTarget, {
                    pending,
                    chosen: indexes,
                    replace: { from: draft, draft: next.draft },
                  });
                } else {
                  apply(event.currentTarget, indexes, next.draft);
                }
              }}
            >
              {pending ? t("suggestions.adopt") : t("suggestions.restore")}
            </DecisionBar.Action>
          )}
        </DecisionBar>
      )}
    </RecordGroup>
  );
}

function SuggestionRow<T, Operation>(props: RowProps<T, Operation>) {
  const { state, live, suggestion, dateTime, t } = props;
  const locale = dateTime.resolvedOptions().locale;
  const pending = suggestion.status === "pending";
  const summary = useRef<HTMLButtonElement>(null);
  // It stands open until it is settled, unless the reader closed it.
  const [chosen, choose] = useState<boolean>();
  const open = chosen ?? pending;
  const [decision, decide] = useState<Decision<Operation>>();
  const { openedFrom, finalFocus } = useFocusReturn();
  const disabled = live.locked;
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
  const { note } = suggestion;
  const name = note || t("suggestions.actions");
  const excerpt = open ? name : <RecordExcerpt>{name}</RecordExcerpt>;
  return (
    <>
      <RecordDisclosure
        open={open}
        onOpenChange={(next) => choose(next === pending ? undefined : next)}
        triggerRef={summary}
        {...(pending
          ? {
              title: excerpt,
              description: t(`comments.author.${suggestion.author.origin}`),
              time: <RecordTime at={suggestion.createdAt} locale={locale} />,
            }
          : {
              title:
                suggestion.status === "dismissed"
                  ? t("suggestions.dismissed")
                  : t("suggestions.chosen", {
                      items: choiceRanges(suggestion.chosen, locale),
                    }),
              description: note && excerpt,
              time: <RecordTime at={suggestion.settledAt} locale={locale} />,
            })}
      >
        <SuggestedEdits
          {...props}
          disabled={disabled}
          apply={(trigger, choices, draft) => {
            handoffFocus(trigger, summary.current);
            apply(choices, draft);
          }}
          confirm={(trigger, next) => {
            openedFrom(trigger, summary.current ?? trigger);
            decide(next);
          }}
        />
      </RecordDisclosure>
      <DialogPresence>
        {decision && (
          <ConfirmDialog
            open
            finalFocus={finalFocus}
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
              if (summary.current) openedFrom(summary.current);
              decide(undefined);
              apply(decision.chosen, decision.replace?.draft);
            }}
          >
            {note && <RecordBody>{note}</RecordBody>}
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
    </>
  );
}

export function Suggestions<T, Operation>(props: Props<T, Operation>) {
  const { state, live, t } = props;
  const { selected, keep } = state.choices;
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
      for (const item of settled) {
        delete next[item.id];
      }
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
                if (value) {
                  next[suggestion.id] = value;
                } else {
                  delete next[suggestion.id];
                }
                return Object.keys(next).length ? next : undefined;
              })
            }
          />
        ))}
      </RecordGroup>
    </Disclosure>
  );
}
