import { useWorkspace } from "@/features/workspace/public/workspace";
import * as stylex from "@stylexjs/stylex";
import { type ToolDetail } from "@/features/agent/public/messagePresentation";
import { ToolText } from "@/ui/agent/index";
import { type AgentRunView } from "@/features/agent/public/sessionView";
import { type TurnFacts } from "@/features/agent/public/conversation";
import { Icon } from "@/ui/index";

import { reveal } from "@/ui/index";
import { StatusDot } from "@/ui/index";
import { RecordSummary, toneInk, vocab, ButtonPrimitive, isConcealed } from "@flame/ui";
import { useT } from "@/lib/i18n/index";
import {
  openWorkspaceSubagentRun,
  useWorkspaceSubagentRunId,
} from "@/features/workspace/public/navigation";
import { motion, radius, space, surface, type as typeStep } from "@flame/ui/tokens.stylex";
import { delegatedRunSummary } from "@/features/chat/message/application/delegatedRunSummary";
import { SubagentStopButton } from "@/features/chat/message/ui/SubagentStopButton";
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
});

// The Run a link inside `element` opens, with the control that opens it.
export function closestDelegatedRun(
  element: Element,
): { runId: string; opener: HTMLButtonElement | null } | undefined {
  const row = element.closest<HTMLElement>('[data-slot="delegated-run-link"]');
  const runId = row?.dataset.runId;
  return row && runId ? { runId, opener: row.querySelector("button") } : undefined;
}

export function delegatedRunOpener(container: ParentNode, runId: string): HTMLButtonElement | null {
  const row = [...container.querySelectorAll<HTMLElement>('[data-slot="delegated-run-link"]')].find(
    (node) => node.dataset.runId === runId && !isConcealed(node),
  );
  return row?.querySelector("button") ?? null;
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
        aria-current={current ? "true" : undefined}
        onClick={(event) =>
          onOpen ? onOpen() : openWorkspaceSubagentRun(workspaceAccess, run.id, event.currentTarget)
        }
        className={stylex.props(styles.link, current && styles.current).className}
      >
        <span {...stylex.props(styles.detail)}>
          <RecordSummary
            size={size}
            title={subject ? <ToolText value={subject} /> : <span title={title}>{title}</span>}
            status={
              <span {...stylex.props(vocab.line, vocab.hold, toneInk[model.ink])}>
                <StatusDot tone={model.dotTone} />
                {model.statusLabel}
              </span>
            }
          />
          {taskLabelInParent && taskLabel && !subject && <span className="sr-only">{taskLabel}</span>}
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
          <Icon name="open" size="sm" />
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
