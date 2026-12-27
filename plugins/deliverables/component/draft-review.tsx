import {
  useLayoutEffect,
  useMemo,
  useRef,
  useState,
  type RefObject,
} from "react";
import { Undo } from "@flame/icons/react";
import * as stylex from "@stylexjs/stylex";
import { failureText, type Translate } from "@flame/component-sdk";
import {
  Button,
  Checkbox,
  ChoiceList,
  ChoiceOption,
  ConfirmDialog,
  DialogPresence,
  Disclosure,
  Icon,
  Metadata,
  Notice,
  PanelTitle,
  RecordActions,
  RecordGroup,
  RecordSummary,
  SkeletonText,
  Toolbar,
  Tooltip,
  bequeathFocus,
  refusedControl,
  useFocusReturn,
  vocab,
} from "@flame/ui";
import type { LiveEditor } from "./live";
import {
  reviewDraft,
  type Draft,
  type DraftChoice,
  type Reconciliation,
} from "./live-draft";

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

function Conflict({
  title,
  mine,
  current,
  choice,
  choose,
  disabled,
  t,
}: {
  title: string;
  mine: string;
  current: string;
  choice?: DraftChoice;
  choose(choice: DraftChoice): void;
  disabled: boolean;
  t: Translate;
}) {
  const values = [
    { value: "mine", label: t("draft.keepMine"), text: mine },
    { value: "theirs", label: t("draft.keepCurrent"), text: current },
  ] as const;
  return (
    <RecordGroup>
      <RecordSummary title={title} />
      <ChoiceList
        aria-label={title}
        multiple={false}
        value={choice ? [choice] : []}
        values={["mine", "theirs"]}
        disabled={disabled}
        onValueChange={([value]) => {
          if (value === "mine" || value === "theirs") choose(value);
        }}
      >
        {values.map(({ value, label, text }) => (
          <ChoiceOption
            key={value}
            multiple={false}
            value={value}
            selected={choice === value}
            label={label}
            description={text}
          >
            <RecordSummary
              title={label}
              description={
                <span style={{ whiteSpace: "pre-wrap" }}>{text}</span>
              }
            />
          </ChoiceOption>
        ))}
      </ChoiceList>
    </RecordGroup>
  );
}

export function DraftReview<T, Operation>({
  t,
  live,
  editor,
  reconcile,
  describe,
}: Props<T, Operation>) {
  const { viewed, head, draft, editedDraft, pending, read, baseRead, saving } =
    live;
  const failure = read?.error ?? baseRead?.error;
  const base = baseRead?.value;
  const layout = read?.value;
  const locked = saving || live.switching || live.blocked;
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
  const choose = (index: number, value?: DraftChoice) => {
    if (!draft || !review || locked) return;
    const choices = { ...review.choices };
    if (value) choices[index] = value;
    else delete choices[index];
    live.setDraft({ ...draft, review: { head, choices } });
  };

  return (
    <>
      {newer && !draft && !live.switching && (
        <Notice>{t("draft.historical")}</Notice>
      )}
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
            if (result.status === "clean" || result.status === "applied")
              return null;
            const change = describe(result.operation, base);
            const mine = change.revised || t("draft.blank");
            const choice = review.choices[index];
            if (result.status === "missing")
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
            const theirs = describe(result.rebased, layout);
            return (
              <Conflict
                key={index}
                title={change.title}
                mine={mine}
                current={theirs.original || t("draft.blank")}
                choice={choice}
                choose={(value) => choose(index, value)}
                disabled={locked}
                t={t}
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
      <DraftActions
        t={t}
        live={live}
        editor={editor}
        review={review}
        locked={locked}
        compare={() => {
          comparing.current = true;
          live.open(head);
        }}
      />
    </>
  );
}

function DraftActions<T, Operation>({
  t,
  live,
  editor,
  review,
  locked,
  compare,
}: Pick<Props<T, Operation>, "t" | "live" | "editor"> & {
  review?: ReturnType<typeof reviewDraft<Operation>>;
  locked: boolean;
  compare(): void;
}) {
  const { draft, editedDraft, saving } = live;
  const [discarding, setDiscarding] = useState<Draft<Operation>>();
  const { openedFrom, finalFocus } = useFocusReturn();
  const status = () => {
    if (saving) return t("common.saving");
    if (review?.next)
      return t("draft.ready", { count: review.next.operations.length });
    if (review) return t("draft.remaining", { count: review.remaining });
    if (draft?.operations.length)
      return t("draft.unsaved", { count: draft.operations.length });
    return t("draft.clean");
  };
  return (
    <>
      {(editedDraft || review) && (
        <RecordActions placement="footer" key={review ? "review" : "edit"}>
          <Toolbar
            label={t("draft.title")}
            actions={
              <>
                <Button
                  size="sm"
                  disabled={locked}
                  onClick={(event) => {
                    openedFrom(
                      event.currentTarget,
                      editor.current ?? event.currentTarget,
                    );
                    setDiscarding(draft);
                  }}
                  variant="ghost"
                >
                  {t("draft.discard")}
                </Button>
                {review ? (
                  <Button
                    size="sm"
                    variant="primary"
                    disabled={locked || !review.next}
                    onClick={() => {
                      if (!review.next) return;
                      live.setDraft(review.next);
                      editor.current?.focus({ preventScroll: true });
                      editor.current?.scrollIntoView({ block: "start" });
                    }}
                  >
                    {t(
                      review.next?.operations.length === 0
                        ? "draft.finish"
                        : "draft.rebase",
                    )}
                  </Button>
                ) : live.viewed !== live.head ? (
                  <Button
                    size="sm"
                    variant="primary"
                    disabled={locked}
                    onClick={compare}
                  >
                    {t("draft.compare")}
                  </Button>
                ) : (
                  <Button
                    size="sm"
                    variant="primary"
                    disabled={!live.dirty || !live.editable}
                    onClick={() => {
                      const invalid = refusedControl(editor.current);
                      if (invalid) invalid.focus();
                      else void live.save();
                    }}
                  >
                    {t("draft.save")}
                  </Button>
                )}
              </>
            }
          >
            <div
              {...stylex.props(vocab.line)}
              style={{ inlineSize: "max-content", maxInlineSize: "100%" }}
            >
              {editedDraft && (
                <Tooltip.Button
                  size="sm"
                  variant="ghost"
                  isIconOnly
                  aria-label={t("draft.undo")}
                  disabled={locked || !editedDraft.undo.length}
                  onClick={live.undo}
                >
                  <Icon glyph={Undo} size="sm" />
                </Tooltip.Button>
              )}
              <Metadata role="status">{status()}</Metadata>
            </div>
          </Toolbar>
        </RecordActions>
      )}
      <DialogPresence>
        {discarding && (
          <ConfirmDialog
            open
            destructive
            title={t("draft.discardTitle", {
              title: live.document.document.title,
            })}
            description={t("draft.discardHelp")}
            confirmLabel={t("draft.discard")}
            cancelLabel={t("common.cancel")}
            disabled={locked || discarding !== draft}
            finalFocus={finalFocus}
            onConfirm={() => {
              if (locked || discarding !== draft) return;
              live.setDraft(undefined);
              setDiscarding(undefined);
            }}
            onCancel={() => setDiscarding(undefined)}
          >
            {discarding !== draft && (
              <Notice status="warning">{t("suggestions.draftChanged")}</Notice>
            )}
          </ConfirmDialog>
        )}
      </DialogPresence>
    </>
  );
}
