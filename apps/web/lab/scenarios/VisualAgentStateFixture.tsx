import { useEffect, useState } from "react";
import { selectCurrentRootAttention } from "@/features/agent/application/view/runTree";
import { type AgentSessionView } from "@/features/agent/public/sessionView";
import { SessionWorkbenchShell } from "@/features/shell/public/SessionWorkbenchShell";
import { Slot } from "@/extensions/host/Slot";
import { ScenarioList } from "./ScenarioList";
import { AgentSurfaceHeader } from "@/ui/agent/index";
import { type VisualAgentState } from "./agentFixtureStates";
import * as stylex from "@stylexjs/stylex";
import { fx } from "./fixtureStyles";
import { type as typeStep } from "@flame/ui/tokens.stylex";
import { Button } from "@flame/ui";

interface FixtureDelivery {
  label: string;
  cadenceMs: number;
  updates: readonly (() => void)[];
}

function StateSidebar({
  state,
  delivery,
}: {
  state: VisualAgentState;
  delivery?: FixtureDelivery;
}) {
  const [queued, setQueued] = useState(false);
  useEffect(() => {
    if (!queued || !delivery) return;
    const timers = delivery.updates.map((update, index) =>
      window.setTimeout(update, 3000 + delivery.cadenceMs * index),
    );
    return () => timers.forEach((timer) => window.clearTimeout(timer));
  }, [queued, delivery]);
  return (
    <div data-fixture-chrome="" {...stylex.props(fx.pane)}>
      <AgentSurfaceHeader corner="drawer" divider={false} />
      {delivery && (
        <Button disabled={queued} onClick={() => setQueued(true)} variant="tertiary" size="sm">
          {delivery.label}
        </Button>
      )}
      <ScenarioList fixture="agent" state={state} />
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
  delivery,
}: {
  state: VisualAgentState;
  view: AgentSessionView;
  delivery?: FixtureDelivery;
}) {
  const attention = selectCurrentRootAttention(view);

  return (
    <SessionWorkbenchShell
      sidebarLabel="Agent fixture states"
      sidebarResizeLabel="Resize the agent fixture sidebar"
      sidebarExpandLabel="Expand the agent fixture sidebar"
      sidebarCollapseLabel="Collapse the agent fixture sidebar"
      sidebar={<StateSidebar state={state} delivery={delivery} />}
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
