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
  Metadata,
  ScrollRegion,
  TextEditorDialog,
  Button,
  Tooltip,
  Icon,
} from "@flame/ui";
import { leading } from "@flame/ui/tokens.stylex";
import {
  useEffect,
  useEffectEvent,
  useMemo,
  useSyncExternalStore,
} from "react";
import { catalogs } from "./catalogs";

type Edit = Pick<GoalEditorInput, "goalId" | "version" | "save"> & {
  draft: string;
};
type Failure = { type: "conflict" } | { type: "error"; message: string };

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
  const [failure, setFailure] = useContextState<Failure>(context);
  const activity = useMemo(
    () => new CommandActivity<{ objective: string }>(context.signal),
    [context.signal],
  );
  const busy = Boolean(
    useSyncExternalStore(activity.subscribe, activity.snapshot),
  );
  const conflict =
    !!edit &&
    (edit.goalId !== input.goalId ||
      edit.version !== input.version ||
      failure?.type === "conflict");
  const draft = edit?.draft ?? input.objective;
  const objective = draft.trim();
  const canSave =
    !!edit &&
    !conflict &&
    !input.disabled &&
    objective.length > 0 &&
    objective !== input.objective;

  const begin = () => {
    const { goalId, version, objective, save } = input;
    setEdit({ goalId, version, draft: objective, save });
    setFailure(undefined);
  };
  const openFromSummary = useEffectEvent(begin);
  const { registerOpen } = input;
  useEffect(() => registerOpen(() => openFromSummary()), [registerOpen]);

  const close = () => {
    setEdit(undefined);
    setFailure(undefined);
  };
  const save = () => {
    if (!edit || !canSave) return;
    void activity.run({ objective }, async () => {
      setFailure(undefined);
      try {
        await context.track(() => edit.save(objective));
        close();
      } catch (error) {
        setFailure(
          isErrorType(error, "goal_stale")
            ? { type: "conflict" }
            : { type: "error", message: failureText(error, t("failed")) },
        );
      }
    });
  };

  const latest = t("latest");
  return (
    <>
      <Tooltip>
        <Button
          type="button"
          aria-label={t("edit")}
          disabled={busy || input.disabled}
          onClick={begin}
          variant="ghost"
          isIconOnly
          size="sm"
        >
          <Icon glyph={Pencil} size="xs" />
        </Button>
        <Tooltip.Content>{t("edit")}</Tooltip.Content>
      </Tooltip>
      <TextEditorDialog
        open={!!edit}
        onOpenChange={(open) => {
          if (!open) close();
        }}
        title={t("edit")}
        closeLabel={input.closeLabel}
        value={draft}
        onChange={(value) => {
          if (edit) setEdit({ ...edit, draft: value });
          if (failure?.type === "error") setFailure(undefined);
        }}
        cancelLabel={input.cancelLabel}
        saveLabel={t("save")}
        savingLabel={t("saving")}
        busy={busy}
        error={
          conflict
            ? t("conflict")
            : failure?.type === "error"
              ? failure.message
              : undefined
        }
        feedbackBody={
          conflict && (
            <div>
              <Metadata>{latest}</Metadata>
              <ScrollRegion
                label={latest}
                style={{
                  maxHeight: "20dvh",
                  whiteSpace: "pre-wrap",
                  overflowWrap: "anywhere",
                  lineHeight: leading.body,
                }}
                data-focus-inset=""
              >
                {input.objective}
              </ScrollRegion>
            </div>
          )
        }
        saveDisabled={!canSave}
        onSave={save}
      />
    </>
  );
}
