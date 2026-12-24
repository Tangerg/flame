import { useWorkspace } from "@/features/workspace/public/workspace";
import * as stylex from "@stylexjs/stylex";
import { type ToolDetail } from "@/features/agent/public/messagePresentation";
import { ToolText } from "@/ui/agent/index";
import { type AgentRunView } from "@/features/agent/public/sessionView";
import { type TurnFacts } from "@/features/agent/public/conversation";
import { Icon } from "@/ui/index";

import { reveal } from "@/ui/index";
import { StatusDot } from "@/ui/index";
import {
  Button,
  ButtonPrimitive,
  Icon as GlyphIcon,
  isConcealed,
  RecordSummary,
  toneInk,
  Tooltip,
  vocab,
} from "@flame/ui";
import { useT } from "@/lib/i18n/index";
import {
  openWorkspaceSubagentRun,
  useWorkspaceSubagentRunId,
} from "@/features/workspace/public/navigation";
import { motion, radius, space, surface, type as typeStep } from "@flame/ui/tokens.stylex";
import { delegatedRunSummary } from "@/features/chat/message/application/delegatedRunSummary";
import { SubagentStopButton } from "@/features/chat/message/ui/SubagentStopButton";
import {
  agentRunIsFinished,
  agentRunPresentationState,
} from "@/features/agent/public/runPresentation";
import { ToolStatusMarks } from "@/features/chat/public/tools/rendering";
import { iconGlyph } from "@/ui/icons/index";
const styles = stylex.create({
  row: {
    display: "flex",
    alignItems: "center",
    gap: space.s1,
    minWidth: 0,
    marginInlineStart: "calc(var(--spacing) * -2)",
  },
  openHint: {
    transitionProperty: "opacity",
    transitionDuration: motion.fast,
    transitionTimingFunction: motion.easeState,
  },
  currentHint: { opacity: 1 },
  current: { backgroundColor: { default: surface.navCurrent, ":hover": surface.navCurrentHover } },
  link: {
    display: "flex",
    alignItems: "flex-start",
    gap: space.s2,
    minWidth: 0,
    flex: 1,
    textAlign: "start",
    paddingBlock: space.s2,
    paddingInline: space.s2,
    borderRadius: radius.row,
    backgroundColor: { default: null, ":hover": surface.navHover },
    transitionProperty: "background-color",
    transitionDuration: motion.color,
    transitionTimingFunction: motion.easeState,
  },
  detail: { display: "flex", flexDirection: "column", gap: space.s0_5, minWidth: 0, flex: 1 },
  cancel: { alignSelf: "flex-start", marginBlockStart: space.s2 },
  controls: { display: "flex", alignItems: "center", gap: space.s0_5 },
});

// The Run a link inside `element` opens, with the control that opens it.
export function closestDelegatedRun(
  element: Element,
): { runId: string; opener: HTMLButtonElement | null } | undefined {
  const row = element.closest<HTMLElement>('[data-slot="delegated-run-link"]');
  const runId = row?.dataset.runId;
  return row && runId ? { runId, opener: row.querySelector("[data-run-opener]") } : undefined;
}

export function delegatedRunOpener(container: ParentNode, runId: string): HTMLButtonElement | null {
  const row = [...container.querySelectorAll<HTMLElement>('[data-slot="delegated-run-link"]')].find(
    (node) => node.dataset.runId === runId && !isConcealed(node),
  );
  return row?.querySelector("[data-run-opener]") ?? null;
}

/** What a delegating call's own row says while its subagent has something to tell. */
export function DelegatedRunStatus({ run, facts }: { run: AgentRunView; facts: TurnFacts }) {
  const t = useT();
  const state = agentRunPresentationState(run);
  if (state === "finished") return null;
  if (state === "error") return <ToolStatusMarks status="err" />;
  const { statusLabel, dotTone, ink, detail } = delegatedRunSummary(t, run, 1, 1, undefined, facts);
  return (
    <span {...stylex.props(vocab.line, vocab.hold, state !== "running" && toneInk[ink])}>
      <StatusDot tone={dotTone} />
      {state === "running" ? detail : statusLabel}
    </span>
  );
}

export function DelegatedRunControls({ run, taskLabel }: { run: AgentRunView; taskLabel: string }) {
  const t = useT();
  const workspaceAccess = useWorkspace();
  const current = useWorkspaceSubagentRunId() === run.id;
  return (
    <span data-slot="delegated-run-link" data-run-id={run.id} {...stylex.props(styles.controls)}>
      <Tooltip>
        <Button
          data-run-opener=""
          data-reveal={current ? undefined : "hover"}
          aria-current={current ? "true" : undefined}
          aria-label={`${t("tool.open.subagent")} · ${taskLabel}`}
          onClick={({ currentTarget }) =>
            openWorkspaceSubagentRun(workspaceAccess, run.id, currentTarget)
          }
          className={stylex.props(reveal.shown, current && styles.currentHint).className}
          variant="ghost"
          isIconOnly
          size="sm"
        >
          <GlyphIcon glyph={iconGlyph("panel-r")} />
        </Button>
        <Tooltip.Content>{t("tool.open.subagent")}</Tooltip.Content>
      </Tooltip>
      {!agentRunIsFinished(run) && <SubagentStopButton run={run} runLabel={taskLabel} />}
    </span>
  );
}

export function DelegatedRunLink({
  run,
  facts,
  ordinal,
  siblingCount,
  taskLabel,
  taskLabelInParent = false,
  subject,
  onOpen,
  size = "md",
}: {
  run: AgentRunView;
  facts: TurnFacts;
  ordinal: number;
  siblingCount: number;
  taskLabel?: string;
  taskLabelInParent?: boolean;
  subject?: ToolDetail;
  onOpen?: () => void;
  size?: "sm" | "md";
}) {
  const workspaceAccess = useWorkspace();

  const t = useT();
  const current = useWorkspaceSubagentRunId() === run.id;
  const model = delegatedRunSummary(t, run, ordinal, siblingCount, taskLabel, facts);
  const title = taskLabelInParent ? model.identity : model.label;
  const firstLine = size === "sm" ? typeStep.uiSm : typeStep.uiMd;
  return (
    <div
      data-slot="delegated-run-link"
      data-run-id={run.id}
      {...stylex.props(styles.row, reveal.host)}
    >
      <ButtonPrimitive
        data-run-opener=""
        aria-current={current ? "true" : undefined}
        onClick={(event) =>
          onOpen ? onOpen() : openWorkspaceSubagentRun(workspaceAccess, run.id, event.currentTarget)
        }
        className={stylex.props(styles.link, current && styles.current).className}
      >
        <span {...stylex.props(styles.detail)}>
          <RecordSummary
            size={size}
            title={
              <span title={subject?.value ?? title}>
                {subject ? <ToolText value={subject} /> : title}
              </span>
            }
            status={
              <span {...stylex.props(vocab.line, vocab.hold, toneInk[model.ink])}>
                <StatusDot tone={model.dotTone} />
                {model.statusLabel}
              </span>
            }
          />
          {taskLabelInParent && taskLabel && !subject && (
            <span className="sr-only">{taskLabel}</span>
          )}
          {model.detail && (
            <span {...stylex.props(vocab.muted, vocab.truncate, typeStep.uiXs)}>
              {model.detail}
            </span>
          )}
        </span>
        <span
          data-reveal={current ? undefined : "hover"}
          {...stylex.props(
            vocab.firstLine,
            firstLine,
            reveal.shown,
            styles.openHint,
            current && styles.currentHint,
          )}
        >
          <Icon name="panel-r" size="sm" />
        </span>
      </ButtonPrimitive>
      {model.cancelable && (
        <span {...stylex.props(styles.cancel, vocab.firstLine, firstLine)}>
          <SubagentStopButton run={run} runLabel={subject?.value ?? model.label} />
        </span>
      )}
    </div>
  );
}
