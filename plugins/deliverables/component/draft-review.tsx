import { useLayoutEffect, useMemo, useRef, type RefObject } from "react";
import { failureText, type Translate } from "@flame/component-sdk";
import {
  Checkbox,
  Disclosure,
  EditBar,
  type EditBarProps,
  Metadata,
  Notice,
  PanelTitle,
  RecordActions,
  RecordGroup,
  RecordSummary,
  RevisionChoice,
  type RevisionSide,
  SkeletonText,
  bequeathFocus,
} from "@flame/ui";
import type { LiveEditor } from "./live";
import { reviewDraft, type Reconciliation } from "./live-draft";

type Change = { title: string; revised: string; original: string };

interface Props<T, Operation> {
  live: LiveEditor<T, Operation>;
  editor: RefObject<HTMLElement | null>;
  reconcile(
    current: T,
    operations: Operation[],
    base: T,
  ): Reconciliation<Operation>[];
  describe(operation: Operation, layout: T): Change;
  t: Translate;
}

export function DraftReview<T, Operation>({
  t,
  live,
  editor,
  reconcile,
  describe,
}: Props<T, Operation>) {
  const {
    viewed,
    head,
    draft,
    editedDraft,
    pending,
    read,
    baseRead,
    saving,
    locked,
  } = live;
  const failure = read?.error ?? baseRead?.error;
  const base = baseRead?.value;
  const layout = read?.value;
  const results = useMemo(
    () =>
      pending && draft && viewed === head && base && layout
        ? reconcile(layout, draft.operations, base)
        : undefined,
    [pending, draft?.operations, viewed, head, base, layout, reconcile],
  );
  const review = results && draft && reviewDraft(draft, head, results);
  const heading = useRef<HTMLHeadingElement>(null);
  const comparing = useRef(false);
  const newer = viewed !== head;
  const visible = !!review;
  useLayoutEffect(() => {
    const title = heading.current;
    if (!title || !visible) return;
    const page = title.ownerDocument;
    const region = title.closest('[role="region"]');
    if (
      page.activeElement === region ||
      (comparing.current && page.activeElement === page.body)
    ) {
      title.focus({ preventScroll: true });
      title.scrollIntoView({ block: "start" });
    }
    comparing.current = false;
  }, [visible, head]);
  function choose(index: number, value?: RevisionSide) {
    if (!draft || !review || locked) return;
    const choices = { ...review.choices };
    if (value) {
      choices[index] = value;
    } else {
      delete choices[index];
    }
    live.setDraft({ ...draft, review: { head, choices } });
  }

  function status() {
    if (saving) return t("common.saving");
    if (review?.next) {
      return t("draft.ready", { count: review.next.operations.length });
    }
    if (review) return t("draft.remaining", { count: review.remaining });
    if (draft?.operations.length) {
      return t("draft.unsaved", { count: draft.operations.length });
    }
    return t("draft.clean");
  }

  function primary(): EditBarProps["action"] {
    if (review) {
      const { next } = review;
      return {
        label: t(
          next?.operations.length === 0 ? "draft.finish" : "draft.rebase",
        ),
        disabled: !next,
        onClick() {
          if (!next) return;
          live.setDraft(next);
          editor.current?.focus({ preventScroll: true });
          editor.current?.scrollIntoView({ block: "start" });
        },
      };
    }
    if (newer) {
      return {
        label: t("draft.compare"),
        onClick() {
          comparing.current = true;
          live.open(head);
        },
      };
    }
    return {
      label: t("draft.save"),
      disabled: !live.dirty || !live.editable,
      validate: true,
      onClick: live.save,
    };
  }

  return (
    <>
      {editedDraft && newer && !saving && (
        <Notice status="warning">{t("draft.newer")}</Notice>
      )}
      {pending && newer && (
        <Notice
          action={{
            label: t("draft.openDraft"),
            onClick: () => live.open(pending),
          }}
        >
          {t("draft.elsewhere")}
        </Notice>
      )}
      {pending && !newer && !results && failure === undefined && read && (
        <SkeletonText label={t("common.loading")} />
      )}
      {failure !== undefined && (
        <Notice
          status="warning"
          action={{ label: t("common.retry"), onClick: live.retry }}
        >
          {failureText(failure, t)}
        </Notice>
      )}
      {!read && <SkeletonText label={t("common.loading")} />}
      {results && review && base && layout && (
        <RecordGroup ref={bequeathFocus}>
          <PanelTitle ref={heading} tabIndex={-1}>
            {t("draft.review")}
          </PanelTitle>
          {results.map((result, index) => {
            if (result.status === "clean" || result.status === "applied") {
              return null;
            }
            const change = describe(result.operation, base);
            const mine = change.revised || t("draft.blank");
            const choice = review.choices[index];
            if (result.status === "missing") {
              return (
                <RecordGroup key={index}>
                  <RecordSummary title={change.title} description={mine} />
                  <Metadata>{t("draft.status.missing")}</Metadata>
                  <Checkbox
                    checked={choice === "theirs"}
                    disabled={locked}
                    onCheckedChange={(checked) =>
                      choose(index, checked ? "theirs" : undefined)
                    }
                  >
                    {t("draft.drop")}
                  </Checkbox>
                </RecordGroup>
              );
            }
            const theirs = describe(result.rebased, layout);
            return (
              <RevisionChoice
                key={index}
                label={change.title}
                mine={{ label: t("common.keepMine"), text: mine }}
                theirs={{
                  label: t("common.keepCurrent"),
                  text: theirs.original || t("draft.blank"),
                }}
                value={choice}
                onValueChange={(value) => choose(index, value)}
                disabled={locked}
              />
            );
          })}
          {(["clean", "applied"] as const).map((status) => {
            const entries = results.filter(
              (result) => result.status === status,
            );
            if (!entries.length) return null;
            return (
              <Disclosure
                key={status}
                summary={t(`draft.status.${status}`, { count: entries.length })}
              >
                <RecordGroup>
                  {entries.map(({ operation }, index) => {
                    const { title, revised } = describe(operation, base);
                    return (
                      <RecordSummary
                        key={index}
                        title={title}
                        description={revised || t("draft.blank")}
                      />
                    );
                  })}
                </RecordGroup>
              </Disclosure>
            );
          })}
        </RecordGroup>
      )}
      <RecordActions placement="footer" key={review ? "review" : "edit"}>
        <EditBar
          label={t("draft.title")}
          editor={editor}
          target={review ? draft : editedDraft}
          disabled={locked}
          isPending={saving}
          status={status()}
          undo={editedDraft && { label: t("draft.undo"), onClick: live.undo }}
          discard={{
            label: t("draft.discard"),
            title: t("draft.discardTitle", {
              title: live.document.document.title,
            }),
            description: t("draft.discardHelp"),
            cancelLabel: t("common.cancel"),
            invalidated: t("suggestions.draftChanged"),
            onConfirm: () => live.setDraft(undefined),
          }}
          action={primary()}
        />
      </RecordActions>
    </>
  );
}
