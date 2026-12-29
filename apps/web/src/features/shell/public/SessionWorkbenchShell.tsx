import type { ComponentProps } from "react";
import { useActiveHistoryId } from "@/features/agent/public/sessionMaterial";
import { useActiveSessionId } from "@/features/agent/public/session";
import { useCommandShortcutLabel } from "@/features/command/public/shortcutOverrides";
import { SessionDialogHost } from "@/features/navigation/public/SessionActionsMenu";
import { isConcealed } from "@flame/ui";
import { SidebarProvider } from "@/features/sidebar/public/SidebarPanel";
import { useSidebarDrawer, useSidebarLayout } from "@/features/workspace/public/sidebarDrawer";
import { AgentAppShell } from "@/ui/agent/index";
import { TranscriptReaderProvider } from "@/ui/agent/transcript-reader";

type SessionWorkbenchShellProps = Omit<
  ComponentProps<typeof AgentAppShell>,
  | "sidebarOpen"
  | "compactSidebar"
  | "sidebarLayout"
  | "onLayoutChanged"
  | "onSidebarChange"
  | "sidebarShortcut"
>;

export function SessionWorkbenchShell(props: SessionWorkbenchShellProps) {
  const sessionId = useActiveSessionId();
  const historyId = useActiveHistoryId();
  const drawer = useSidebarDrawer();
  const sidebarShortcut = useCommandShortcutLabel("view.toggle-sidebar");
  const { layout, save } = useSidebarLayout();

  function returnToSession(origin: HTMLElement, id: string) {
    const doc = origin.ownerDocument;
    if (drawer.collapsed) {
      return doc.querySelector<HTMLButtonElement>(".agent-window-sidebar-control button") ?? false;
    }
    if (origin.isConnected && !isConcealed(origin)) return origin;
    const session = CSS.escape(id);
    const matches = doc.querySelectorAll<HTMLButtonElement>(
      `[data-work-session="${session}"], [data-group-session="${session}"]`,
    );
    const grouped = origin.hasAttribute("data-group-session");
    const visible = [...matches].filter((row) => !isConcealed(row));
    return (
      visible.find((row) => row.hasAttribute("data-group-session") === grouped) ??
      visible[0] ??
      doc.querySelector<HTMLElement>(".agent-drawer") ??
      false
    );
  }

  return (
    <TranscriptReaderProvider sessionId={sessionId} historyId={historyId}>
      <SidebarProvider>
        <SessionDialogHost covered={props.sidebarCovered} returnFocus={returnToSession}>
          <AgentAppShell
            {...props}
            sidebarShortcut={sidebarShortcut}
            sidebarOpen={!drawer.collapsed}
            compactSidebar={drawer.compact}
            sidebarLayout={layout}
            onLayoutChanged={save}
            onSidebarChange={drawer.setOpen}
          />
        </SessionDialogHost>
      </SidebarProvider>
    </TranscriptReaderProvider>
  );
}
