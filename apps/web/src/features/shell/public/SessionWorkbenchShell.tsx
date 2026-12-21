import { type ComponentProps } from "react";
import { useActiveHistoryId } from "@/features/agent/public/sessionMaterial";
import { useActiveSessionId } from "@/features/agent/public/session";
import { useCommandShortcutLabel } from "@/features/command/public/shortcutOverrides";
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
  return (
    <TranscriptReaderProvider sessionId={sessionId} historyId={historyId}>
      <SidebarProvider>
        <AgentAppShell
          {...props}
          sidebarShortcut={sidebarShortcut}
          sidebarOpen={!drawer.collapsed}
          compactSidebar={drawer.compact}
          sidebarLayout={layout}
          onLayoutChanged={save}
          onSidebarChange={drawer.setOpen}
        />
      </SidebarProvider>
    </TranscriptReaderProvider>
  );
}
