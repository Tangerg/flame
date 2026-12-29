import { Group, Panel, Separator } from "react-resizable-panels";
import * as stylex from "@stylexjs/stylex";
import { clsx } from "clsx";
import { type ReactNode } from "react";
import { createContext, useContext, useMemo, useRef, useState } from "react";
import { ContentVisibility } from "@flame/ui";
import { AgentCompactSidebar, AgentSidebar } from "@/ui/agent/sidebar";
import { AgentDrawerToggle } from "@/ui/agent/surface-header";
interface AgentAppShellProps {
  sidebar?: ReactNode;
  sidebarLabel: string;
  sidebarResizeLabel: string;
  sidebarOpen: boolean;
  compactSidebar: boolean;
  sidebarCovered?: boolean;
  sidebarLayout: Readonly<Record<string, number>> | null;
  onLayoutChanged(layout: Record<string, number>): void;
  onSidebarChange(open: boolean): void;
  sidebarExpandLabel: string;
  sidebarCollapseLabel: string;
  sidebarShortcut?: string;
  main: ReactNode;
  overlay?: ReactNode;
}

const styles = stylex.create({
  content: {
    position: "relative",
    display: "flex",
    height: "100%",
    minHeight: 0,
    minWidth: 0,
    flex: 1,
    zIndex: "var(--layer-card)",
  },
  drawer: {
    height: "100%",
    flexShrink: 0,
    width: "var(--sidebar-open-width, 100%)",
  },
  hidden: { visibility: "hidden" },
});

const AgentShellContext = createContext<{
  shell: HTMLDivElement | null;
  notificationLayer: HTMLDivElement | null;
}>({ shell: null, notificationLayer: null });

export function useAgentShellElement() {
  return useContext(AgentShellContext).shell;
}

/** The element notifications render into and read their free band from. */
export function useAgentNotificationLayer() {
  return useContext(AgentShellContext).notificationLayer;
}

export function AgentAppShell({
  sidebar,
  sidebarLabel,
  sidebarResizeLabel,
  sidebarOpen,
  compactSidebar,
  sidebarCovered = false,
  sidebarLayout,
  onLayoutChanged,
  onSidebarChange,
  sidebarExpandLabel,
  sidebarCollapseLabel,
  sidebarShortcut,
  main,
  overlay,
}: AgentAppShellProps) {
  const [shell, setShell] = useState<HTMLDivElement | null>(null);
  const [notificationLayer, setNotificationLayer] = useState<HTMLDivElement | null>(null);
  const elements = useMemo(() => ({ shell, notificationLayer }), [shell, notificationLayer]);
  const drawerRef = useRef<HTMLDivElement>(null);
  const hasSidebar = sidebar !== undefined;
  const showSidebar = hasSidebar && !sidebarCovered;
  const sidebarInactive = sidebarCovered || !sidebarOpen;
  const dockedSidebar = hasSidebar && !compactSidebar;

  const [initial] = useState(() => sidebarLayout ?? undefined);

  return (
    <div
      ref={setShell}
      className="agent-shell"
      data-sidebar={
        showSidebar
          ? compactSidebar
            ? "compact"
            : sidebarOpen
              ? "expanded"
              : "collapsed"
          : "absent"
      }
    >
      <AgentShellContext.Provider value={elements}>
        {dockedSidebar && showSidebar && (
          <div className="agent-window-sidebar-control">
            <AgentDrawerToggle
              collapsed={!sidebarOpen}
              onToggle={() => onSidebarChange(!sidebarOpen)}
              expandLabel={sidebarExpandLabel}
              collapseLabel={sidebarCollapseLabel}
              shortcut={sidebarShortcut}
            />
          </div>
        )}
        {hasSidebar && compactSidebar && (
          <AgentCompactSidebar
            label={sidebarLabel}
            open={sidebarOpen}
            covered={sidebarCovered}
            expandLabel={sidebarExpandLabel}
            collapseLabel={sidebarCollapseLabel}
            onOpenChange={onSidebarChange}
          >
            {sidebar}
          </AgentCompactSidebar>
        )}
        <Group
          defaultLayout={initial}
          onLayoutChange={({ sidebar = 0 }) => {
            // Slide a full-width sidebar behind the window edge without wrapping its rows.
            if (sidebar > 0)
              drawerRef.current?.style.setProperty("--sidebar-open-width", `${sidebar}cqi`);
          }}
          onLayoutChanged={(layout, meta) => {
            if (meta.isUserInteraction) onLayoutChanged(meta.requestedLayout ?? layout);
          }}
          style={{ flex: 1, minWidth: 0, minHeight: 0, containerType: "inline-size" }}
        >
          {dockedSidebar && (
            <Panel
              id="sidebar"
              defaultSize={275}
              minSize={sidebarOpen ? 240 : 0}
              maxSize={sidebarOpen ? 520 : 0}
              style={{ display: "flex", justifyContent: "flex-end", overflow: "clip" }}
            >
              <div
                ref={drawerRef}
                inert={sidebarInactive}
                aria-hidden={sidebarInactive || undefined}
                {...stylex.props(styles.drawer, sidebarCovered && styles.hidden)}
              >
                <ContentVisibility visible={!sidebarCovered}>
                  <AgentSidebar label={sidebarLabel}>{sidebar}</AgentSidebar>
                </ContentVisibility>
              </div>
            </Panel>
          )}
          {dockedSidebar && sidebarOpen && (
            <Separator
              aria-label={sidebarResizeLabel}
              aria-hidden={sidebarCovered || undefined}
              disabled={sidebarCovered}
              inert={sidebarCovered}
              className={clsx(
                "agent-seam-rail",
                stylex.props(sidebarCovered && styles.hidden).className,
              )}
            />
          )}
          <Panel id="main" minSize={compactSidebar ? 0 : 440}>
            <div {...stylex.props(styles.content)}>{main}</div>
          </Panel>
        </Group>
        {overlay}
        {/* Band insets change with the composer; published here, they restyle only notifications. */}
        <div ref={setNotificationLayer} className="agent-notification-layer" />
      </AgentShellContext.Provider>
    </div>
  );
}
