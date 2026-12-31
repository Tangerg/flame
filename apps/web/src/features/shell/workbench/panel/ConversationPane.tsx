import { useWorkspace } from "@/features/workspace/public/workspace";
import * as stylex from "@stylexjs/stylex";
import { use, type KeyboardEvent, type ReactNode, type Ref, type RefObject } from "react";
import { ContentVisibility, focusBar, Tooltip } from "@flame/ui";
import { motion, room } from "@flame/ui/tokens.stylex";
import { AgentSurfaceHeader, HeaderEnd } from "@/ui/agent/index";
import { plane } from "@/ui/agent/planes";
import { windowBar } from "@/ui/agent/shell.stylex";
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
      <AgentSurfaceHeader place="conversation">
        {runtime === "reached" && (
          <>
            {!unnamed && (
              <SessionIdentity session={session} title={sessionDisplayTitle(t, session?.title)} />
            )}
            <Slot name="chat.search" className={stylex.props(paneStyles.find).className} />
          </>
        )}
      </AgentSurfaceHeader>
      <div {...stylex.props(sh.paneNarrow, plane.work, focusBar.surface)}>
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
  const corner = use(HeaderEnd);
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
      {...stylex.props(
        sh.paneNarrow,
        focusBar.pane,
        paneStyles.conversation,
        hidden && [
          paneStyles.inactiveView,
          paneStyles.coveredConversation,
          belowHeader && paneStyles.belowHeader,
        ],
      )}
    >
      <ContentVisibility visible={!hidden} fallbackFocus={fallbackFocus}>
        <Tooltip.Provider>
          <HeaderEnd value={content.fullWidth ? corner : "free"}>
            <ConversationContent {...content} />
          </HeaderEnd>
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
  returnAction,
  onKeyDown,
  dockAvailable,
  children,
}: {
  viewId: string;
  title: string;
  titleHint?: string;
  returnAction?: { label: string; onReturn: () => void };
  onKeyDown?: (event: KeyboardEvent<HTMLElement>) => void;
  dockAvailable: boolean;
  children?: ReactNode;
}) {
  const workspaceAccess = useWorkspace();
  return (
    <WorkspaceWindowHeader
      place="page"
      title={title}
      titleHint={titleHint}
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
    transitionProperty: "opacity",
    transitionDuration: motion.fast,
    transitionTimingFunction: motion.easeOut,
  },
  coveredConversation: { opacity: 0, transitionProperty: "opacity, visibility" },
  belowHeader: {
    marginBlockStart: `calc(-1 * ${windowBar.height})`,
    height: `calc(100% + ${windowBar.height})`,
    transitionProperty: "none",
  },
  find: { minWidth: 0, maxWidth: "100%", [room.barShadow]: "var(--field-shadow)" },
  // Removing layout makes WebKit reset the retained scrollport's reading position.
  inactiveView: { visibility: "hidden" },
});
