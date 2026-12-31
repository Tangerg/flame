import * as stylex from "@stylexjs/stylex";
import { createContext, use, useState, type ReactNode } from "react";
import { PaneSplit, Retained } from "@flame/ui";
import { room } from "@flame/ui/tokens.stylex";
import { plane, seam } from "./planes";
import { shell, windowBar } from "./shell.stylex";
import { AgentCompactSidebar, AgentSidebar } from "./sidebar";
import { HeaderStart } from "./surface-header";
import { AgentSidebarToggle } from "./window-buttons";

interface AgentAppShellProps {
  sidebar?: ReactNode;
  sidebarLabel: string;
  sidebarResizeLabel: string;
  sidebarOpen: boolean;
  compactSidebar: boolean;
  sidebarCovered?: boolean;
  sidebarWidth: number | null;
  onSidebarWidthChange(width: number | null): void;
  onSidebarChange(open: boolean): void;
  sidebarExpandLabel: string;
  sidebarCollapseLabel: string;
  sidebarShortcut?: string;
  main: ReactNode;
  overlay?: ReactNode;
}

const styles = stylex.create({
  window: {
    [room.paneGrip]: `calc(${shell.gap} / -2)`,
    position: "relative",
    display: "flex",
    width: "100%",
    height: "100dvh",
    overflow: "hidden",
  },
  sidebar: { height: "100%" },
  main: {
    display: "flex",
    height: "100%",
    paddingInlineEnd: shell.gap,
    paddingBlockEnd: shell.gap,
    transitionProperty: "margin-inline-start, padding-inline-start",
    transitionDuration: "var(--dur-drawer)",
    transitionTimingFunction: "var(--ease-drawer)",
  },
  // Beside the sidebar, its own margin is the floor between the two. The line against it leaves
  // the window along with it.
  atEdge: { marginInlineStart: `calc(-1 * ${shell.line})`, paddingInlineStart: shell.gap },
  messages: { "--toast-top": windowBar.height, display: "contents" },
});

const NotificationLayer = createContext<HTMLDivElement | null>(null);

/** The element notifications render into and read their free band from. */
export function useAgentNotificationLayer() {
  return use(NotificationLayer);
}

export function AgentAppShell({
  sidebar,
  sidebarLabel,
  sidebarResizeLabel,
  sidebarOpen,
  compactSidebar,
  sidebarCovered = false,
  sidebarWidth,
  onSidebarWidthChange,
  onSidebarChange,
  sidebarExpandLabel,
  sidebarCollapseLabel,
  sidebarShortcut,
  main,
  overlay,
}: AgentAppShellProps) {
  const [notificationLayer, setNotificationLayer] = useState<HTMLDivElement | null>(null);
  const hasSidebar = sidebar !== undefined;
  const showSidebar = hasSidebar && !sidebarCovered;
  const dockedSidebar = hasSidebar && !compactSidebar;
  const beside = dockedSidebar && sidebarOpen;
  const button = compactSidebar ? "drawer" : sidebarOpen ? "free" : "sidebar";
  const corner = showSidebar ? button : "system";

  return (
    <div {...stylex.props(plane.floor, styles.window)}>
      <NotificationLayer value={notificationLayer}>
        {dockedSidebar && showSidebar && (
          <AgentSidebarToggle
            collapsed={!sidebarOpen}
            onClick={() => onSidebarChange(!sidebarOpen)}
            expandLabel={sidebarExpandLabel}
            collapseLabel={sidebarCollapseLabel}
            shortcut={sidebarShortcut}
          />
        )}
        {hasSidebar && compactSidebar && (
          <AgentCompactSidebar
            label={sidebarLabel}
            open={sidebarOpen}
            covered={sidebarCovered}
            expandLabel={sidebarExpandLabel}
            collapseLabel={sidebarCollapseLabel}
            shortcut={sidebarShortcut}
            onOpenChange={onSidebarChange}
          >
            {sidebar}
          </AgentCompactSidebar>
        )}
        <PaneSplit
          edge="start"
          shows={beside ? "both" : "main"}
          side={
            dockedSidebar ? (
              <Retained shown={!sidebarCovered} {...stylex.props(styles.sidebar)}>
                <AgentSidebar label={sidebarLabel}>{sidebar}</AgentSidebar>
              </Retained>
            ) : undefined
          }
          width={sidebarWidth}
          defaultWidth={275}
          minWidth={240}
          maxWidth={520}
          minMainWidth={440}
          onWidthCommit={onSidebarWidthChange}
          resizeLabel={sidebarCovered ? null : sidebarResizeLabel}
          slide="drawer"
        >
          <div {...stylex.props(seam.start, styles.main, !beside && styles.atEdge)}>
            <HeaderStart value={corner}>{main}</HeaderStart>
          </div>
        </PaneSplit>
        {overlay}
        {/* Band insets change with the composer; published here, they restyle only notifications. */}
        <div ref={setNotificationLayer} {...stylex.props(styles.messages)} />
      </NotificationLayer>
    </div>
  );
}
