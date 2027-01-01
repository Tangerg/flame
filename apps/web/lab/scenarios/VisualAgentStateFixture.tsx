import { useEffect, useState } from "react";
import { useComposer } from "@/features/composer/public/composer";
import { SessionWorkbenchShell } from "@/features/shell/public/SessionWorkbenchShell";
import { Slot } from "@/extensions/host/Slot";
import { ScenarioList } from "./ScenarioList";
import { AgentSurfaceHeader } from "@/ui/agent/index";
import type { VisualAgentState } from "./agentFixtureStates";
import * as stylex from "@stylexjs/stylex";
import { fx } from "./fixtureStyles";
import { Button } from "@flame/ui";

interface FixtureDelivery {
  label: string;
  cadenceMs: number;
  updates: readonly (() => void)[];
}

export function VisualAgentStateFixture({
  state,
  delivery,
  isWriting = false,
}: {
  state: VisualAgentState;
  delivery?: FixtureDelivery;
  /** Puts the caret in the draft, as the suggestions of a mention need it. */
  isWriting?: boolean;
}) {
  const composer = useComposer();
  const isDraftLoading = composer.useDraftLoading();
  useEffect(() => {
    if (isWriting && !isDraftLoading) composer.focus();
  }, [composer, isWriting, isDraftLoading]);
  // A Dock layout change can remount the sidebar during a delivery.
  const [queued, setQueued] = useState(false);
  useEffect(() => {
    if (!queued || !delivery) return;
    const timers = delivery.updates.map((update, index) =>
      window.setTimeout(update, 3000 + delivery.cadenceMs * index),
    );
    return () => timers.forEach((timer) => window.clearTimeout(timer));
  }, [queued, delivery]);
  const sidebar = (
    <div data-fixture-chrome="" {...stylex.props(fx.pane)}>
      <AgentSurfaceHeader />
      {delivery && (
        <Button disabled={queued} onClick={() => setQueued(true)} variant="tertiary" size="sm">
          {delivery.label}
        </Button>
      )}
      <ScenarioList fixture="agent" state={state} />
    </div>
  );

  return (
    <SessionWorkbenchShell
      sidebarLabel="Agent fixture states"
      sidebarResizeLabel="Resize the agent fixture sidebar"
      sidebarExpandLabel="Expand the agent fixture sidebar"
      sidebarCollapseLabel="Collapse the agent fixture sidebar"
      sidebar={sidebar}
      main={
        <div {...stylex.props(fx.contents)}>
          <Slot name="app.main" />
        </div>
      }
      overlay={<Slot name="app.overlay" />}
    />
  );
}
