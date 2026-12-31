import { useWorkspace } from "@/features/workspace/public/workspace";
import * as stylex from "@stylexjs/stylex";
import { type KeyboardEvent, type ReactNode, type Ref, type RefObject } from "react";
import { clsx } from "clsx";
import { ContentVisibility, focusBar, Tooltip } from "@flame/ui";
import { room } from "@flame/ui/tokens.stylex";
import { AgentSurfaceHeader } from "@/ui/agent/index";
import {
  sessionDisplayTitle,
  useAgentSessions,
  useAgentSessionSummary,
} from "@/features/agent/public/session";
import {
  closeWorkspaceView,
  openWorkspaceViewInDock,
} from "@/features/workspace/public/navigation";
import { Slot } from "@/extensions/host/Slot";
import { ChatStream } from "@/features/shell/workbench/panel/ChatStream";
import { ConnectionPage } from "@/features/shell/workbench/panel/ConnectionPage";
import { type RuntimePresence } from "@/features/connection/public/serviceStatus";
import { RunAnnouncer } from "@/features/shell/workbench/panel/RunAnnouncer";
import { SessionIdentity } from "@/features/shell/workbench/panel/SessionIdentity";
import { WorkspaceWindowHeader } from "@/features/shell/workbench/panel/WorkspaceWindowHeader";
import { useT } from "@/lib/i18n/index";
import { useStartupHold } from "@/lib/startup";
import { shellStyles as sh } from "@/features/shell/workbench/shellStyles";

interface ConversationContentProps {
  runtime: RuntimePresence;
  sessionId: string;
  fullWidth: boolean;
}

function ConversationContent({ runtime, sessionId, fullWidth }: ConversationContentProps) {
  const t = useT();
  const summary = useAgentSessionSummary(sessionId || undefined);
  const { data: sessions } = useAgentSessions();
  const session =
    sessionId && summary.isPending
      ? sessions?.find((entry) => entry.id === sessionId)
      : (summary.data ?? undefined);
  const unnamed = sessionId !== "" && summary.isPending && !session;
  useStartupHold(runtime === "reached" && unnamed);
  return (
    <>
      <AgentSurfaceHeader corner="window" className="agent-conversation-header">
        {runtime === "reached" && (
          <>
            {!unnamed && (
              <SessionIdentity session={session} title={sessionDisplayTitle(t, session?.title)} />
            )}
            <Slot name="chat.search" className={stylex.props(paneStyles.find).className} />
          </>
        )}
      </AgentSurfaceHeader>
      <div
        className={clsx(
          "agent-workspace-surface",
          stylex.props(sh.paneNarrow, focusBar.surface).className,
        )}
      >
        {runtime === "reached" && (
          <>
            <ChatStream fullWidth={fullWidth} />
            <RunAnnouncer />
          </>
        )}
        {runtime === "missing" && <ConnectionPage />}
      </div>
    </>
  );
}

export function ConversationPane({
  ref,
  hidden,
  belowHeader,
  fallbackFocus,
  ...content
}: ConversationContentProps & {
  ref: Ref<HTMLDivElement>;
  hidden: boolean;
  /** Another view's header stands above the panes and takes over this one's room. */
  belowHeader: boolean;
  fallbackFocus: RefObject<HTMLElement | null>;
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
      data-workbench-close="conversation"
      data-focus-inset=""
      className={clsx(
        "agent-conversation-pane",
        stylex.props(
          sh.paneNarrow,
          focusBar.pane,
          paneStyles.conversation,
          hidden && [
            paneStyles.inactiveView,
            paneStyles.coveredConversation,
            belowHeader && paneStyles.belowHeader,
          ],
        ).className,
      )}
    >
      <ContentVisibility visible={!hidden} fallbackFocus={fallbackFocus}>
        <Tooltip.Provider>
          <ConversationContent {...content} />
        </Tooltip.Provider>
      </ContentVisibility>
    </div>
  );
}

// An inspected full-pane view returns to its source and owns material keys;
// any other full-pane view closes.
export function FullPaneHeader({
  viewId,
  title,
  titleHint,
  titleSlotRef,
  returnAction,
  onKeyDown,
  dockAvailable,
  children,
}: {
  viewId: string;
  title: string;
  titleHint?: string;
  titleSlotRef?: Ref<HTMLDivElement>;
  returnAction?: { label: string; onReturn: () => void };
  onKeyDown?: (event: KeyboardEvent<HTMLElement>) => void;
  dockAvailable: boolean;
  children?: ReactNode;
}) {
  const workspaceAccess = useWorkspace();
  return (
    <WorkspaceWindowHeader
      title={title}
      titleHint={titleHint}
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
      {children}
    </WorkspaceWindowHeader>
  );
}

export const paneStyles = stylex.create({
  conversation: {
    height: "100%",
    containerType: "inline-size",
    containerName: "conversation",
  },
  coveredConversation: { opacity: 0 },
  belowHeader: {
    marginBlockStart: "calc(-1 * var(--window-header-height))",
    height: "calc(100% + var(--window-header-height))",
  },
  find: { minWidth: 0, maxWidth: "100%", [room.barShadow]: "var(--field-shadow)" },
  // Removing layout makes WebKit reset the retained scrollport's reading position.
  inactiveView: { visibility: "hidden" },
});
