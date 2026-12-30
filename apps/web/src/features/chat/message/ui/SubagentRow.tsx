import * as stylex from "@stylexjs/stylex";
import { useRef, type RefObject } from "react";
import { StatusDot, ActivityLink, actionVisibility, isConcealed, toneInk } from "@flame/ui";
import {
  isAgentRunFailure,
  useCurrentRootMaterial,
  useRunCancellationPending,
} from "@/features/agent/public/run";
import { agentRunIsFinished, agentRunIsRunning } from "@/features/agent/public/runPresentation";
import { useMarkChildFailureRead } from "@/features/agent/public/session";
import type { AgentRunView } from "@/features/agent/public/sessionView";
import {
  subagentName,
  subagentNote,
  subagentStanding,
  type Subagent,
} from "@/features/chat/message/application/subagents";
import { useToolPathRoot } from "@/features/chat/public/tools/rendering";
import { useRuntimeAway } from "@/features/connection/public/serviceStatus";
import {
  openWorkspaceSubagentRun,
  useShownSubagentRunId,
} from "@/features/workspace/public/navigation";
import { useWorkspace } from "@/features/workspace/public/workspace";
import { useT } from "@/lib/i18n/index";
import { iconGlyph } from "@/ui/icons/index";
import { TRANSCRIPT_TOOL_ITEM } from "@/ui/agent/transcript-source";
import { useSeen } from "@/ui/atoms/use-seen";
import { useContentVisible } from "@/ui/index";
import { SubagentStopButton } from "./SubagentStopButton";

export const SUBAGENT_RUN = "data-subagent-run";

/** What leads to the page of a subagent, in a conversation or in the list of them. */
export function subagentOpener(container: ParentNode, runId: string): HTMLElement | undefined {
  const places = container.querySelectorAll<HTMLElement>(
    `[${SUBAGENT_RUN}="${CSS.escape(runId)}"]`,
  );
  return [...places]
    .map((place) => (place.matches("button") ? place : place.querySelector("button")))
    .find((button) => button && !isConcealed(button)) as HTMLElement | undefined;
}

/** Its failure is news until it has been on screen, or another turn has begun. */
export function useFailureSeen(
  place: RefObject<HTMLElement | null>,
  run: AgentRunView,
  shown: boolean,
): void {
  const { id: runId, sessionId, rootRunId } = run;
  const news = useCurrentRootMaterial().runId === rootRunId && isAgentRunFailure(run.outcome);
  const markRead = useMarkChildFailureRead();
  useSeen(place, shown && news ? runId : undefined, () =>
    markRead(sessionId, { runId, rootRunId }),
  );
}

/** How a subagent stands: at work, held up, or what came of it. */
export function SubagentStanding({ subagent }: { subagent: Subagent }) {
  const { state, label, tone } = subagentStanding(useT(), subagent);
  const place = useRef<HTMLSpanElement>(null);
  useFailureSeen(place, subagent.run, useContentVisible());
  if (state === "running") return <StatusDot state="running" label={label} />;
  return label ? (
    <span ref={place} data-tone={tone} {...stylex.props(tone !== "default" && toneInk[tone])}>
      {label}
    </span>
  ) : null;
}

/** The step that handed a task to a subagent. Its page has the work and the answer. */
export function SubagentRow({ subagent }: { subagent: Subagent }) {
  const t = useT();
  const workspace = useWorkspace();
  const { run, call } = subagent;
  const current = useShownSubagentRunId() === run.id;
  const stopping = useRunCancellationPending(run.id);
  // Out of reach, nobody can tell whether it goes on.
  const away = useRuntimeAway();
  const atWork = agentRunIsRunning(run);
  const name = subagentName(t, call);
  const note = subagentNote(t, subagent, useToolPathRoot());
  return (
    <ActivityLink
      id={call.id}
      {...{ [TRANSCRIPT_TOOL_ITEM]: call.id, [SUBAGENT_RUN]: run.id }}
      icon={iconGlyph("bot")}
      label={name}
      active={atWork && !away}
      status={!atWork && <SubagentStanding subagent={subagent} />}
      note={note}
      current={current}
      onOpen={(origin) => openWorkspaceSubagentRun(workspace, run.id, origin)}
      actions={
        agentRunIsFinished(run) ? undefined : (
          <span
            data-reveal={stopping || current ? undefined : "hover"}
            {...stylex.props(!stopping && !current && actionVisibility.shown)}
          >
            <SubagentStopButton run={run} runLabel={name} />
          </span>
        )
      }
    />
  );
}
