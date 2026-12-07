import { type ComponentProps } from "react";
import { useActiveSessionId } from "@/features/agent/public/session";
import { useSidebarDrawer, useSidebarLayout } from "@/features/workspace/public/sidebarDrawer";
import { AgentAppShell } from "@/ui/agent/index";
import { TranscriptReaderProvider } from "@/ui/agent/transcript-reader";

type SessionWorkbenchShellProps = Omit<
  ComponentProps<typeof AgentAppShell>,
  "sidebarOpen" | "compactSidebar" | "sidebarLayout" | "onLayoutChanged" | "onSidebarChange"
>;

export function SessionWorkbenchShell(props: SessionWorkbenchShellProps) {
  const sessionId = useActiveSessionId();
  const drawer = useSidebarDrawer();
  const { layout, save } = useSidebarLayout();
  return (
    <TranscriptReaderProvider sessionId={sessionId}>
      <AgentAppShell
        {...props}
        sidebarOpen={!drawer.collapsed}
        compactSidebar={drawer.compact}
        sidebarLayout={layout}
        onLayoutChanged={save}
        onSidebarChange={drawer.setOpen}
      />
    </TranscriptReaderProvider>
  );
}
