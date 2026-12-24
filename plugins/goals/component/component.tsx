import { Pencil } from "@flame/icons/react";
import {
  CommandActivity,
  failureText,
  isErrorType,
  useContextState,
  useTranslator,
  type SessionComponentContext,
  type GoalEditorInput,
  type SessionComponentProps,
} from "@flame/component-sdk";
import {
  DialogPresence,
  Icon,
  Notice,
  RecordExcerpt,
  TextEditorDialog,
  Tooltip,
} from "@flame/ui";
import {
  useEffect,
  useEffectEvent,
  useMemo,
  useSyncExternalStore,
} from "react";
import { catalogs } from "./catalogs";

type Edit = Pick<GoalEditorInput, "goalId" | "version"> & { draft: string };
type Refusal = { reason: "stale" } | { reason: "other"; error: unknown };

export function GoalEditor({
  context,
  input,
  locale,
}: SessionComponentProps<GoalEditorInput>) {
  return input ? (
    <ObjectiveEditor context={context} input={input} locale={locale} />
  ) : null;
}

function ObjectiveEditor({
  context,
  input,
  locale,
}: {
  context: SessionComponentContext;
  input: GoalEditorInput;
  locale: string;
}) {
  const t = useTranslator(catalogs, locale);
  const [edit, setEdit] = useContextState<Edit>(context);
  const [refusal, setRefusal] = useContextState<Refusal>(context);
  const activity = useMemo(
    () => new CommandActivity<{ objective: string }>(context.signal),
    [context.signal],
  );
  const busy = Boolean(
    useSyncExternalStore(activity.subscribe, activity.snapshot),
  );
  const { goalId, version, registerOpen } = input;
  const draft = edit?.draft ?? "";
  const objective = draft.trim();
  const replaced =
    !busy &&
    edit !== undefined &&
    (edit.goalId !== goalId ||
      edit.version !== version ||
      refusal?.reason === "stale");

  const begin = () => {
    setEdit({ goalId, version, draft: input.objective });
    setRefusal(undefined);
  };
  const openFromSummary = useEffectEvent(begin);
  useEffect(() => registerOpen(() => openFromSummary()), [registerOpen]);

  const save = () =>
    void activity.run({ objective }, async () => {
      setRefusal(undefined);
      try {
        await context.track(() => input.save(objective));
        setEdit(undefined);
      } catch (error) {
        setRefusal(
          isErrorType(error, "goal_stale")
            ? { reason: "stale" }
            : { reason: "other", error },
        );
      }
    });

  return (
    <>
      <Tooltip.Button
        aria-label={t("edit")}
        disabled={busy || input.disabled}
        onClick={begin}
        variant="ghost"
        isIconOnly
        size="sm"
      >
        <Icon glyph={Pencil} />
      </Tooltip.Button>
      <DialogPresence>
        {edit && (
          <TextEditorDialog
            open
            title={t("edit")}
            feedback={
              refusal?.reason === "other" ? (
                <Notice status="danger">
                  {failureText(refusal.error, t, t("failed"))}
                </Notice>
              ) : (
                replaced && (
                  <Notice status="warning" title={t("conflict")}>
                    <RecordExcerpt>{input.objective}</RecordExcerpt>
                  </Notice>
                )
              )
            }
            value={draft}
            onValueChange={(value) => {
              setEdit({ ...edit, draft: value });
              if (refusal?.reason === "other") setRefusal(undefined);
            }}
            submitLabel={t("common.save")}
            cancelLabel={t("common.cancel")}
            isPending={busy}
            disabled={
              input.disabled || !objective || objective === input.objective
            }
            onSubmit={save}
            onClose={() => setEdit(undefined)}
          />
        )}
      </DialogPresence>
    </>
  );
}
