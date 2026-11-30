import { useNotifications } from "@/features/notifications/public/notifier";
import { useGoalAuthorAvailable } from "@/features/plugins/public/workflows";
import { useRuntime } from "@/features/connection/public/runtime";
import { useRuntimeCapability } from "@/features/connection/public/capabilities";
import { useAgentSessionSharedMaterial } from "@/features/agent/public/sessionMaterial";
import { tupleKey } from "@/lib/tupleKey";
import { iconGlyph } from "@/ui/icons/index";
import * as stylex from "@stylexjs/stylex";
import { wasGenerationRetired } from "@/lib/asyncOwnership";
import { useCallback, useRef, useState } from "react";
import { Icon } from "@/ui/index";
import { Slot } from "@/extensions/host/Slot";
import { Button, Disclosure, IconButton, ModalDialog, ScrollRegion, vocab } from "@flame/ui";
import { AgentComposerTopTraySurface } from "@/ui/agent/index";
import { color, edge, leading, space, type as typeStep } from "@flame/ui/tokens.stylex";
import { useT } from "@/lib/i18n/index";
import { durationText } from "@/lib/format";
import { useElapsedMillis } from "@/lib/useElapsedMillis";
import { useCommandAction } from "@/features/command/public/commandAction";
import { useComposer } from "@/features/composer/public/composer";
import { focusComposer } from "@/features/composer/public/focus";
import { useGoalCommands } from "@/features/goal/public/goals";
import { GoalEditorTarget } from "@/features/goal/public/editorTarget";
import {
  GOAL_STATUS_I18N,
  goalReasonLabel,
  goalCanChangeStatus,
  goalCanEdit,
  goalCreatedAtMillis,
  goalIsActive,
} from "@/features/goal/application/goalStatusPresentation";
import {
  GOAL_MATERIAL,
  type GoalMaterial,
  type GoalReadModel,
} from "@/features/goal/application/goalReadModel";
import { GOAL_RUNTIME_FEATURE } from "@/features/goal/application/goalCommands";
import {
  runtimeCommandsAvailable,
  useRuntimeCommandsAvailable,
} from "@/features/connection/public/serviceStatus";
const goalTray = stylex.create({
  material: {
    alignSelf: "stretch",
    marginInline: space.s3,
    marginBottom: `calc(-1 * ${space.s3})`,
    paddingBottom: space.s3,
    borderTopWidth: edge.control,
    borderLeftWidth: edge.control,
    borderRightWidth: edge.control,
    borderBottomWidth: 0,
    borderStyle: "solid",
    borderColor: "var(--composer-tray-edge-color)",
    backgroundColor: "var(--app-composer-tray-surface)",
    color: color.fg,
    WebkitBackdropFilter: "var(--composer-tray-backdrop)",
    backdropFilter: "var(--composer-tray-backdrop)",
  },
});

const gs = stylex.create({
  bar: {
    display: "flex",
    flexWrap: "wrap",
    width: "100%",
    alignItems: "center",
    justifyContent: "space-between",
    gap: space.s2,
    paddingInline: space.s3,
    paddingBlock: space.s1,
  },
  identity: { minWidth: 0, flex: "1 1 13rem" },
  summary: {
    flexWrap: "wrap",
    justifyContent: "flex-start",
    gap: `0 ${space.s2}`,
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
});

export function GoalStatusSurface() {
  const material = useAgentSessionSharedMaterial<GoalMaterial>(GOAL_MATERIAL);
  const goal = material.value;
  const authorAvailable = useGoalAuthorAvailable(goal?.author);
  const capability = useRuntimeCapability(GOAL_RUNTIME_FEATURE);

  if (!goal) return null;
  const writable = authorAvailable && capability;
  return (
    <AgentComposerTopTraySurface
      key={tupleKey(goal.sessionId, material.generation.toString())}
      className={stylex.props(goalTray.material).className}
    >
      <GoalRow key={writable ? "writable" : "read-only"} goal={goal} writable={writable} />
    </AgentComposerTopTraySurface>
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
  const openEditor = useRef<(() => void) | null>(null);
  const registerEditor = useCallback((open: () => void) => {
    openEditor.current = open;
    return () => {
      if (openEditor.current === open) openEditor.current = null;
    };
  }, []);
  const runtimeAvailable = useRuntimeCommandsAvailable();
  const active = goalIsActive(goal);
  const canChangeStatus = goalCanChangeStatus(goal);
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
    if (!admitted(t("goal.error.clear"))) return;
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
          <Button
            type="button"
            data-goal="summary"
            variant="bare"
            size="xs"
            pending={busy}
            flex="fill"
            title={goal.objective}
            styles={gs.summary}
            onClick={() => {
              if (openEditor.current) openEditor.current();
              else setReaderOpen(true);
            }}
          >
            <span {...stylex.props(vocab.min, vocab.truncate, vocab.ink, typeStep.uiSm)}>
              {goal.objective}
            </span>
            {goal.status === "active" ? (
              <span className="sr-only">{t(GOAL_STATUS_I18N[goal.status].label)}</span>
            ) : (
              <span {...stylex.props(vocab.muted, typeStep.uiSm)}>
                {t(GOAL_STATUS_I18N[goal.status].label)}
              </span>
            )}
          </Button>
        </div>
        {writable && (
          <div data-slot="goal-actions" {...stylex.props(gs.actions)}>
            <GoalActions
              createdAt={goalCreatedAtMillis(goal.createdAt)}
              disabled={controlsDisabled}
              clearBusy={clearAction.busy}
              onClear={clear}
              status={
                canChangeStatus
                  ? { active, busy: statusAction.busy, onChange: changeStatus }
                  : undefined
              }
            />
            {canEdit && goal.author && (
              <GoalEditorTarget
                value={{ goal, disabled: controlsDisabled, registerOpen: registerEditor }}
              >
                <Slot name="goal.editor" />
              </GoalEditorTarget>
            )}
          </div>
        )}
      </div>
      <GoalStopReason goal={goal} />
      <ModalDialog
        open={readerOpen}
        onOpenChange={setReaderOpen}
        title={t("goal.edit.label")}
        closeLabel={t("common.close")}
        initialFocus={readerRef}
        bodyRef={readerRef}
        bodyStyles={gs.objectiveReader}
      >
        {goal.objective}
      </ModalDialog>
    </>
  );
}

function GoalActions({
  createdAt,
  disabled,
  clearBusy,
  onClear,
  status,
}: {
  createdAt: number | null;
  disabled: boolean;
  clearBusy: boolean;
  onClear: () => void;
  status: { active: boolean; busy: boolean; onChange: () => void } | undefined;
}) {
  const t = useT();
  return (
    <>
      {createdAt !== null && <GoalElapsed createdAt={createdAt} />}
      <IconButton
        type="button"
        size="xs"
        icon={iconGlyph("trash")}
        quiet
        aria-label={t("goal.action.clear")}
        disabled={disabled}
        aria-busy={clearBusy}
        onClick={onClear}
      />
      {status && (
        <IconButton
          type="button"
          size="xs"
          icon={iconGlyph(status.active ? "circle-pause" : "circle-play")}
          quiet
          aria-label={t(status.active ? "goal.action.pause" : "goal.action.resume")}
          disabled={disabled}
          aria-busy={status.busy}
          onClick={status.onChange}
        />
      )}
    </>
  );
}

function GoalStopReason({ goal }: { goal: GoalReadModel }) {
  const t = useT();
  if (!goal.reason) return null;
  return (
    <div data-slot="goal-stop-reason" {...stylex.props(gs.reason, vocab.muted)}>
      {goal.reason.explanation ? (
        <Disclosure title={t(goalReasonLabel(goal.reason))} keepMounted>
          <ScrollRegion
            label={t(goalReasonLabel(goal.reason))}
            styles={gs.reasonDetail}
            data-focus-inset=""
          >
            {goal.reason.explanation}
          </ScrollRegion>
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
