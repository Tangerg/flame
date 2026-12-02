import { useEffect, useLayoutEffect, useRef, useState } from "react";
import { selectCurrentRootAttention } from "@/features/agent/application/view/runTree";
import { type AgentSessionView } from "@/features/agent/public/sessionView";
import { useSidebarDrawer, useSidebarLayout } from "@/features/workspace/public/sidebarDrawer";
import { Slot } from "@/extensions/host/Slot";
import { AgentAppShell } from "@/ui/agent/index";
import { AgentRow } from "@/ui/agent/index";
import { AgentSurfaceHeader } from "@/ui/agent/index";
import { type VisualAgentState } from "./agentSessionSnapshots";
import * as stylex from "@stylexjs/stylex";
import { fx } from "./fixtureStyles";
import { type as typeStep } from "@flame/ui/tokens.stylex";
import { Button } from "@flame/ui";
const STATE_LABELS: Record<VisualAgentState, string> = {
  empty: "Empty",
  "runtime-down": "Runtime down",
  idle: "Idle",
  running: "Running",
  "answer-opening": "Answer opening",
  steer: "Steer",
  waiting: "Waiting",
  question: "Question",
  terminal: "Terminal",
  canceled: "Canceled",
  error: "Error",
  "provider-error": "Provider error",
  recovery: "Recovery",
  "cwd-missing": "Folder gone",
  delegated: "Delegated tree",
  "long-content": "Long content",
  "long-conversation": "Long conversation",
  "history-paged": "Earlier messages",
  "prose-blocks": "Reading blocks",
  "code-reading": "Code reading",
  "code-history": "Code history",
  "table-reading": "Table reading",
  "reference-notes": "Reference notes",
  "math-content": "Mathematics",
  callouts: "Callouts",
  narrative: "Narrative",
  "tool-shells": "Tool shells",
  "tool-search": "Tool search",
  "tool-remote": "Tool remote",
  "tool-agentic": "Tool agentic",
  "tool-tail": "Tool tail",
  "tool-skill-pages": "Skill pages",
  "genui-report": "Generated report",
  "question-multi": "Question · multi",
  waves: "Waves",
};

function StateSidebar({
  state,
  deliverQuestion,
}: {
  state: VisualAgentState;
  deliverQuestion?: () => void;
}) {
  const listRef = useRef<HTMLDivElement>(null);
  const [queued, setQueued] = useState(false);
  useEffect(() => {
    if (!queued || !deliverQuestion) return;
    const timer = window.setTimeout(deliverQuestion, 3000);
    return () => window.clearTimeout(timer);
  }, [queued, deliverQuestion]);
  useLayoutEffect(() => {
    const list = listRef.current;
    if (!list) return;
    const land = () => {
      const active = list.querySelector<HTMLElement>("[data-active]");
      if (!active) return;
      list.scrollTop = 0;
      const bottom = active.offsetTop + active.offsetHeight;
      if (bottom > list.clientHeight) list.scrollTop = Math.floor(bottom - list.clientHeight);
    };
    land();
    const observer = new ResizeObserver(land);
    observer.observe(list);
    return () => observer.disconnect();
  }, [state]);
  return (
    <div data-fixture-chrome="" {...stylex.props(fx.pane)}>
      <AgentSurfaceHeader corner="drawer" divider={false} />
      {deliverQuestion && (
        <Button variant="soft" size="sm" disabled={queued} onClick={() => setQueued(true)}>
          Deliver question in 3 seconds
        </Button>
      )}
      <div ref={listRef} {...stylex.props(fx.scroller)}>
        <span {...stylex.props(fx.listHead, typeStep.uiMd)}>Agent states</span>
        {(Object.keys(STATE_LABELS) as VisualAgentState[]).map((candidate) => (
          <AgentRow
            key={candidate}
            icon={candidate === "error" ? "alert" : candidate === "delegated" ? "bot" : "chat"}
            active={candidate === state}
          >
            {STATE_LABELS[candidate]}
          </AgentRow>
        ))}
      </div>
      <div {...stylex.props(fx.footGap)} />
      <div {...stylex.props(fx.listFoot, typeStep.uiXs)}>
        Canonical snapshot → production projection
      </div>
    </div>
  );
}

export function VisualAgentStateFixture({
  state,
  view,
  deliverQuestion,
}: {
  state: VisualAgentState;
  view: AgentSessionView;
  deliverQuestion?: () => void;
}) {
  const attention = selectCurrentRootAttention(view);
  const drawer = useSidebarDrawer();
  const { layout, save } = useSidebarLayout();

  return (
    <AgentAppShell
      sidebarLabel="Agent fixture states"
      sidebarResizeLabel="Resize the agent fixture sidebar"
      sidebarOpen={!drawer.collapsed}
      sidebarLayout={layout}
      onLayoutChanged={save}
      onSidebarToggle={drawer.toggle}
      sidebarExpandLabel="Expand the agent fixture sidebar"
      sidebarCollapseLabel="Collapse the agent fixture sidebar"
      sidebar={<StateSidebar state={state} deliverQuestion={deliverQuestion} />}
      main={
        <div
          {...stylex.props(fx.contents)}
          data-testid="agent-state"
          data-state={state}
          data-attention={attention.status}
        >
          <Slot name="app.main" />
        </div>
      }
      overlay={<Slot name="app.overlay" />}
    />
  );
}
