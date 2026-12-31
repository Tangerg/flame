import { Button } from "@flame/ui";
import { Slot } from "@/extensions/host/Slot";
import { AppToaster } from "@/features/notifications/toaster/index";
import { useActiveWorkspaceViewId } from "@/features/workspace/public/navigation";
import { SessionWorkbenchShell } from "@/features/shell/public/SessionWorkbenchShell";
import { ScenarioList } from "./ScenarioList";
import { AgentSurfaceHeader } from "@/ui/agent/index";
import {
  type VisualWorkspaceState,
  type VisualDirectoryState,
  VISUAL_DIRECTORY_PATH,
  VISUAL_DIRECTORY_CHANGED_EVENT,
} from "./workspaceFixtureStates";
import * as stylex from "@stylexjs/stylex";
import { fx } from "./fixtureStyles";

function WorkspaceStateSidebar({
  state,
  directoryState,
}: {
  state: VisualWorkspaceState;
  directoryState?: VisualDirectoryState;
}) {
  return (
    <div data-fixture-chrome="" {...stylex.props(fx.pane)}>
      <AgentSurfaceHeader corner="drawer" divider={false} />
      <ScenarioList fixture="workspace" state={state} />
      <div {...stylex.props(fx.footGap)} />
      {directoryState === "refresh-error" && (
        <div {...stylex.props(fx.listFoot, fx.ink)}>
          <Button
            variant="ghost"
            tone="accent"
            size="sm"
            onClick={() => window.dispatchEvent(new Event(VISUAL_DIRECTORY_CHANGED_EVENT))}
          >
            Notify {VISUAL_DIRECTORY_PATH} change
          </Button>
        </div>
      )}
    </div>
  );
}

export function VisualWorkspaceFixture({
  state,
  directoryState,
}: {
  state: VisualWorkspaceState;
  directoryState?: VisualDirectoryState;
}) {
  const settingsOpen = useActiveWorkspaceViewId() === "settings";

  return (
    <SessionWorkbenchShell
      sidebarLabel="Workspace fixture states"
      sidebarResizeLabel="Resize the workspace fixture sidebar"
      sidebarExpandLabel="Expand the workspace fixture sidebar"
      sidebarCollapseLabel="Collapse the workspace fixture sidebar"
      sidebar={
        settingsOpen ? undefined : (
          <WorkspaceStateSidebar state={state} directoryState={directoryState} />
        )
      }
      main={
        <div {...stylex.props(fx.contents)}>
          <Slot name="app.main" />
        </div>
      }
      overlay={
        <>
          <Slot name="app.overlay" />
          <AppToaster />
        </>
      }
    />
  );
}
