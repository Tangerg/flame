import { useWorkspace } from "@/features/workspace/public/workspace";
import * as stylex from "@stylexjs/stylex";
import { type KeyboardEvent, type ReactNode, type Ref, type RefObject } from "react";
import { clsx } from "clsx";
import { ContentVisibility } from "@/ui/index";
import { AgentSurfaceHeader } from "@/ui/agent/index";
import { sessionDisplayTitle, useActiveSession } from "@/features/agent/public/session";
import {
  closeWorkspaceView,
  openWorkspaceViewInDock,
} from "@/features/workspace/public/navigation";
import { Slot } from "@/extensions/host/Slot";
import { ChatStream } from "@/features/shell/workbench/panel/ChatStream";
import { RuntimeConnectionNotice } from "@/features/shell/workbench/panel/RuntimeConnectionNotice";
import { readingColumn as rc } from "@/features/chat/public/message/rendering";
import { space } from "@flame/ui/tokens.stylex";
import { RunAnnouncer } from "@/features/shell/workbench/panel/RunAnnouncer";
import { RunStatus } from "@/features/shell/workbench/panel/RunStatus";
import { SessionEnvironment } from "@/features/shell/workbench/panel/SessionEnvironment";
import { SessionIdentity } from "@/features/shell/workbench/panel/SessionIdentity";
import { WorkspaceWindowHeader } from "@/features/shell/workbench/panel/WorkspaceWindowHeader";
import { useT } from "@/lib/i18n/index";
import { shellStyles as sh } from "@/features/shell/workbench/shellStyles";
import { TaskOverviewAction } from "./TaskOverview";

function ConversationContent({ ready, sessionId }: { ready: boolean; sessionId: string }) {
  const t = useT();
  const activeSession = useActiveSession();
  const session = activeSession?.id === sessionId ? activeSession : undefined;
  return (
    <>
      <AgentSurfaceHeader corner="window" className="agent-conversation-header">
        {ready && (
          <>
            <SessionIdentity
              session={session}
              title={sessionId ? sessionDisplayTitle(t, session?.title) : t("session.draft")}
            />
            <div className="agent-conversation-actions">
              {session && <RunStatus sessionId={session.id} />}
              {session?.workspace.path && (
                <SessionEnvironment
                  path={session.workspace.path}
                  available={session.workspace.availability === "available"}
                />
              )}
              {sessionId && <TaskOverviewAction />}
              <Slot name="chat.header.meta" />
            </div>
          </>
        )}
      </AgentSurfaceHeader>
      <div className={clsx("agent-workspace-surface", stylex.props(sh.paneNarrow).className)}>
        {ready ? (
          <>
            <Slot name="chat.search" className={stylex.props(rc.box, rc.gutter).className} />
            <ChatStream />
            <RunAnnouncer />
          </>
        ) : (
          <div {...stylex.props(rc.box, rc.gutter, paneStyles.pendingConnection)}>
            <RuntimeConnectionNotice />
          </div>
        )}
      </div>
    </>
  );
}

export function ConversationPane({
  ref,
  hidden,
  fallbackFocus,
  ready,
  sessionId,
}: {
  ref: Ref<HTMLDivElement>;
  hidden: boolean;
  fallbackFocus: RefObject<HTMLElement | null>;
  ready: boolean;
  sessionId: string;
}) {
  const t = useT();
  return (
    <div
      ref={ref}
      inert={hidden}
      aria-hidden={hidden || undefined}
      tabIndex={-1}
      role="region"
      aria-label={t("shell.region.conversation")}
      data-focus-inset=""
      className={clsx(
        "agent-conversation-pane",
        stylex.props(sh.paneNarrow, paneStyles.conversation, hidden && paneStyles.inactiveView)
          .className,
      )}
    >
      <ContentVisibility visible={!hidden} fallbackFocus={fallbackFocus}>
        <ConversationContent ready={ready} sessionId={sessionId} />
      </ContentVisibility>
    </div>
  );
}

// An inspected full-pane view returns to its source and owns material keys;
// any other full-pane view closes.
export function FullPaneHeader({
  viewId,
  title,
  titleSlotRef,
  returnAction,
  onKeyDown,
  dockAvailable,
  picker,
}: {
  viewId: string;
  title: string;
  titleSlotRef?: Ref<HTMLDivElement>;
  returnAction?: { label: string; onReturn: () => void };
  onKeyDown?: (event: KeyboardEvent<HTMLElement>) => void;
  dockAvailable: boolean;
  picker: ReactNode;
}) {
  const workspaceAccess = useWorkspace();
  return (
    <WorkspaceWindowHeader
      title={title}
      titleSlotRef={titleSlotRef}
      exit={
        returnAction
          ? { kind: "return", ...returnAction }
          : { kind: "close", onClose: () => closeWorkspaceView(workspaceAccess, viewId) }
      }
      onOpenInDock={
        dockAvailable ? () => openWorkspaceViewInDock(workspaceAccess, viewId) : undefined
      }
      onKeyDown={onKeyDown}
    >
      {picker}
    </WorkspaceWindowHeader>
  );
}

export const paneStyles = stylex.create({
  conversation: {
    height: "100%",
    containerType: "inline-size",
    containerName: "conversation",
  },
  pendingConnection: { paddingBlock: space.s4 },
  // Removing layout makes WebKit reset the retained scrollport's reading position.
  inactiveView: { visibility: "hidden" },
});
