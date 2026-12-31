import type { ComponentProps } from "react";
import { useActiveHistoryId } from "@/features/agent/public/sessionMaterial";
import { useActiveSessionId } from "@/features/agent/public/session";
import { useCommandShortcutLabel } from "@/features/command/public/shortcutOverrides";
import { SessionDialogHost } from "@/features/navigation/public/SessionActionsMenu";
import { isConcealed } from "@flame/ui";
import { SidebarProvider } from "@/features/sidebar/public/SidebarPanel";
import { useSidebarDrawer, useSidebarWidth } from "@/features/workspace/public/sidebarDrawer";
import { AgentAppShell, shownSidebar, sidebarToggle } from "@/ui/agent/index";
import { TranscriptReaderProvider } from "@/ui/agent/transcript-reader";

type SessionWorkbenchShellProps = Omit<
  ComponentProps<typeof AgentAppShell>,
  | "sidebarOpen"
  | "compactSidebar"
  | "sidebarWidth"
  | "onSidebarWidthChange"
  | "onSidebarChange"
  | "sidebarShortcut"
>;

export function SessionWorkbenchShell(props: SessionWorkbenchShellProps) {
  const sessionId = useActiveSessionId();
  const historyId = useActiveHistoryId();
  const drawer = useSidebarDrawer();
  const sidebarShortcut = useCommandShortcutLabel("view.toggle-sidebar");
  const { width, save } = useSidebarWidth();

  function returnToSession(origin: HTMLElement, id: string) {
    const doc = origin.ownerDocument;
    if (drawer.collapsed) return sidebarToggle(doc) ?? false;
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
      shownSidebar(doc) ??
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
            sidebarWidth={width}
            onSidebarWidthChange={save}
            onSidebarChange={drawer.setOpen}
          />
        </SessionDialogHost>
      </SidebarProvider>
    </TranscriptReaderProvider>
  );
}
