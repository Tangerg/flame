import { useNotifications } from "@/features/notifications/public/notifier";
import { useGoalAuthorAvailable } from "@/features/plugins/public/workflows";
import { useRuntime } from "@/features/connection/public/runtime";
import { useRuntimeCapability } from "@/features/connection/public/capabilities";
import { tupleKey } from "@/lib/tupleKey";
import * as stylex from "@stylexjs/stylex";
import { wasGenerationRetired } from "@/lib/asyncOwnership";
import { useCallback, useRef, useState } from "react";
import { ConfirmDialog, Icon } from "@/ui/index";
import { Slot } from "@/extensions/host/Slot";
import {
  Button,
  Dropdown,
  Disclosure,
  ScrollRegion,
  vocab,
  Modal,
  ButtonPrimitive,
  Tooltip,
} from "@flame/ui";
import { leading, space, type as typeStep } from "@flame/ui/tokens.stylex";
import { useT } from "@/lib/i18n/index";
import { durationText } from "@/lib/format";
import { useElapsedMillis } from "@/lib/useElapsedMillis";
import { useCommandAction } from "@/features/command/public/commandAction";
import { useComposer } from "@/features/composer/public/composer";
import { focusComposer } from "@/features/composer/public/focus";
import { useActiveGoalMaterial, useGoalCommands } from "@/features/goal/public/goals";
import { GoalEditorTarget } from "@/features/goal/public/editorTarget";
import {
  GOAL_STATUS_I18N,
  goalReasonLabel,
  goalCreatedAtMillis,
} from "@/features/goal/ui/goalStatusPresentation";
import {
  goalCanChangeStatus,
  goalCanEdit,
  goalIsActive,
  type GoalReadModel,
} from "@/features/goal/application/goalReadModel";
import { GOAL_RUNTIME_FEATURE } from "@/features/goal/application/goalCommands";
import {
  runtimeCommandsAvailable,
  useRuntimeCommandsAvailable,
} from "@/features/connection/public/serviceStatus";
const gs = stylex.create({
  bar: {
    display: "flex",
    width: "100%",
    alignItems: "center",
    justifyContent: "space-between",
    gap: space.s2,
    paddingInline: space.s3,
    paddingBlock: space.s1,
  },
  identity: { minWidth: 0, flex: 1 },
  summary: {
    display: "flex",
    minWidth: 0,
    alignItems: "center",
    textAlign: "start",
    gap: space.s2,
    minHeight: "max(calc(var(--spacing) * 6), var(--control-target-min))",
    textDecorationLine: "underline",
    textDecorationColor: {
      default: "transparent",
      ":hover:not(:disabled, [aria-disabled=true], [data-disabled])": "currentColor",
    },
    cursor: { default: null, ':is(:disabled, [aria-disabled="true"])': "default" },
    opacity: { default: null, ':is(:disabled, [aria-disabled="true"])': 1 },
  },
  actions: {
    display: "flex",
    flexShrink: 0,
    alignItems: "center",
    gap: space.s2,
    marginInlineStart: "auto",
  },
  reason: {
    display: "grid",
    gridTemplateColumns: "minmax(0,1fr)",
    gap: space.s1,
    paddingInline: space.s3,
    paddingBottom: space.s2,
  },
  reasonDetail: {
    maxHeight: "20vh",
    whiteSpace: "pre-wrap",
    overflowWrap: "anywhere",
  },
  objectiveReader: {
    maxHeight: "40dvh",
    whiteSpace: "pre-wrap",
    overflowWrap: "anywhere",
    lineHeight: leading.body,
  },
  clearObjective: {
    display: "block",
    marginBlockStart: space.s2,
    whiteSpace: "pre-wrap",
    overflowWrap: "anywhere",
  },
});

export function GoalStatusSurface() {
  const material = useActiveGoalMaterial();
  const goal = material.value;
  const authorAvailable = useGoalAuthorAvailable(goal?.author);
  const capability = useRuntimeCapability(GOAL_RUNTIME_FEATURE);

  if (!goal) return null;
  const writable = authorAvailable && capability;
  return (
    <div key={tupleKey(goal.sessionId, material.generation.toString())}>
      <GoalRow key={writable ? "writable" : "read-only"} goal={goal} writable={writable} />
    </div>
  );
}

function GoalRow({ goal, writable }: { goal: GoalReadModel; writable: boolean }) {
  const { messages } = useNotifications();
  const runtimeAccess = useRuntime();

  const t = useT();
  const { clear: clearGoal, resume: resumeGoal, stop: stopGoal } = useGoalCommands();
  const composerAccess = useComposer();
  // The row retires with its goal (cleared, settled or withdrawn); focus it
  // held continues in the composer instead of falling to the document.
  const rowRef = useCallback(
    (row: HTMLDivElement | null) => {
      if (!row) return;
      return () => {
        if (row.contains(row.ownerDocument.activeElement)) focusComposer(composerAccess);
      };
    },
    [composerAccess],
  );
  const readerRef = useRef<HTMLDivElement>(null);
  const [readerOpen, setReaderOpen] = useState(false);
  const actionsTrigger = useRef<HTMLButtonElement>(null);
  const [confirmingIncarnation, setConfirmingIncarnation] = useState<string>();
  const [openEditor, setOpenEditor] = useState<(() => void) | null>(null);
  const registerEditor = useCallback((open: () => void) => {
    setOpenEditor(() => open);
    return () => setOpenEditor((current) => (current === open ? null : current));
  }, []);
  const runtimeAvailable = useRuntimeCommandsAvailable();
  const active = goalIsActive(goal);
  const canChangeStatus = goalCanChangeStatus(goal);
  const statusLabel = t(active ? "goal.action.pause" : "goal.action.resume");
  const canEdit = writable && goalCanEdit(goal);
  const clearAction = useCommandAction({
    wasRetired: wasGenerationRetired,
    fallback: t("goal.error.clear"),
  });
  const statusFallback = t(active ? "goal.error.pause" : "goal.error.resume");
  const statusAction = useCommandAction({
    wasRetired: wasGenerationRetired,
    fallback: statusFallback,
  });
  const busy = clearAction.busy || statusAction.busy;
  const controlsDisabled = busy || !runtimeAvailable;
  const confirmingCurrentGoal = confirmingIncarnation === goal.incarnationId;
  const createdAt = goalCreatedAtMillis(goal.createdAt);

  const admitted = (fallback: string) => {
    if (runtimeCommandsAvailable(runtimeAccess)) return true;
    messages.notify("error", fallback);
    return false;
  };

  const changeStatus = () => {
    if (!canChangeStatus || !admitted(statusFallback)) return;
    statusAction.run(() => (active ? stopGoal(goal) : resumeGoal(goal)));
  };

  const clear = () => {
    if (!confirmingCurrentGoal || busy || !admitted(t("goal.error.clear"))) return;
    setConfirmingIncarnation(undefined);
    clearAction.run(() => clearGoal(goal));
  };

  return (
    <>
      <div ref={rowRef} data-slot="goal-status-row" {...stylex.props(gs.bar)}>
        <div data-slot="goal-identity" {...stylex.props(vocab.line, gs.identity)}>
          <Icon
            name="target"
            size="sm"
            className={stylex.props(vocab.hold, vocab.faint).className}
          />
          <ButtonPrimitive
            type="button"
            data-goal="summary"
            disabled={busy}
            aria-haspopup="dialog"
            onClick={() => setReaderOpen(true)}
            {...stylex.props(gs.summary)}
          >
            <span
              data-slot="goal-objective"
              {...stylex.props(vocab.truncate, vocab.ink, typeStep.uiSm)}
            >
              {goal.objective}
            </span>
            {goal.status === "active" ? (
              <span className="sr-only">{t(GOAL_STATUS_I18N[goal.status].label)}</span>
            ) : (
              <span {...stylex.props(vocab.hold, vocab.muted, typeStep.uiSm)}>
                {t(GOAL_STATUS_I18N[goal.status].label)}
              </span>
            )}
          </ButtonPrimitive>
        </div>
        {writable && (
          <div data-slot="goal-actions" {...stylex.props(gs.actions)}>
            {createdAt !== null && <GoalElapsed createdAt={createdAt} />}
            {canChangeStatus && (
              <Tooltip>
                <Button
                  type="button"
                  aria-label={statusLabel}
                  disabled={clearAction.busy || !runtimeAvailable}
                  onClick={changeStatus}
                  variant="ghost"
                  size="sm"
                  isIconOnly
                  isPending={statusAction.busy}
                >
                  <Icon name={active ? "pause" : "play"} size="sm" />
                </Button>
                <Tooltip.Content>{statusLabel}</Tooltip.Content>
              </Tooltip>
            )}
            <Dropdown>
              <Button
                ref={actionsTrigger}
                aria-label={t("goal.action.more")}
                disabled={!runtimeAvailable}
                variant="ghost"
                size="sm"
                isIconOnly
              >
                <Icon name="more" />
              </Button>
              <Dropdown.Popover placement="bottom end" aria-label={t("goal.action.more")}>
                <Dropdown.Menu>
                  {canEdit && (
                    <Dropdown.Item
                      disabled={busy || !openEditor}
                      onClick={() => {
                        actionsTrigger.current?.focus();
                        openEditor?.();
                      }}
                    >
                      {t("goal.action.edit")}
                    </Dropdown.Item>
                  )}
                  <Dropdown.Item
                    variant="danger"
                    disabled={busy}
                    onClick={() => setConfirmingIncarnation(goal.incarnationId)}
                  >
                    {t("goal.action.clear")}
                  </Dropdown.Item>
                </Dropdown.Menu>
              </Dropdown.Popover>
            </Dropdown>
          </div>
        )}
      </div>
      {canEdit && goal.author && (
        // Installed editors can still render their own button; the menu uses
        // their existing opener while their portaled dialog stays visible.
        <div hidden>
          <GoalEditorTarget
            value={{ goal, disabled: controlsDisabled, registerOpen: registerEditor }}
          >
            <Slot name="goal.editor" />
          </GoalEditorTarget>
        </div>
      )}
      <GoalStopReason goal={goal} />
      <ConfirmDialog
        open={writable && confirmingCurrentGoal}
        title={t("goal.clear.title")}
        body={
          <>
            {t("goal.clear.body")}
            <span {...stylex.props(gs.clearObjective, vocab.ink)}>{goal.objective}</span>
          </>
        }
        confirmLabel={t("goal.action.clear")}
        cancelLabel={t("common.cancel")}
        destructive
        finalFocus={actionsTrigger}
        onDismiss={() => setConfirmingIncarnation(undefined)}
        onConfirm={clear}
      />
      <Modal open={readerOpen} onOpenChange={setReaderOpen}>
        <Modal.Backdrop>
          <Modal.Container initialFocus={readerRef}>
            <Modal.Dialog>
              <Modal.CloseTrigger aria-label={t("common.close")} />
              <Modal.Header>
                <Modal.Heading>{t("goal.edit.label")}</Modal.Heading>
              </Modal.Header>
              <Modal.Body ref={readerRef} {...stylex.props(gs.objectiveReader)}>
                {goal.objective}
              </Modal.Body>
            </Modal.Dialog>
          </Modal.Container>
        </Modal.Backdrop>
      </Modal>
    </>
  );
}

function GoalStopReason({ goal }: { goal: GoalReadModel }) {
  const t = useT();
  if (!goal.reason) return null;
  return (
    <div data-slot="goal-stop-reason" {...stylex.props(gs.reason, vocab.muted)}>
      {goal.reason.explanation ? (
        <Disclosure>
          <Disclosure.Heading>
            <Disclosure.Trigger>
              {t(goalReasonLabel(goal.reason))}
              <Disclosure.Indicator />
            </Disclosure.Trigger>
          </Disclosure.Heading>
          <Disclosure.Content keepMounted>
            <Disclosure.Body>
              <ScrollRegion
                label={t(goalReasonLabel(goal.reason))}
                styles={gs.reasonDetail}
                data-focus-inset=""
              >
                {goal.reason.explanation}
              </ScrollRegion>
            </Disclosure.Body>
          </Disclosure.Content>
        </Disclosure>
      ) : (
        <span>{t(goalReasonLabel(goal.reason))}</span>
      )}
    </div>
  );
}

function GoalElapsed({ createdAt }: { createdAt: number }) {
  const t = useT();
  const elapsed = useElapsedMillis(createdAt);
  const duration = durationText(t, createdAt, createdAt + elapsed);
  const label = t("goal.elapsed", { duration });
  return (
    <span
      data-slot="goal-elapsed"
      title={label}
      {...stylex.props(vocab.hold, vocab.figures, vocab.muted, typeStep.uiSm)}
    >
      <span aria-hidden="true">{duration}</span>
      <span className="sr-only">{label}</span>
    </span>
  );
}
