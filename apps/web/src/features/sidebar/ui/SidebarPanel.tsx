import * as stylex from "@stylexjs/stylex";
import { AgentSurfaceHeader } from "@/ui/agent/index";
import { AgentWorkIndexBody, AgentWorkIndexSection } from "@/ui/agent/index";
import { useWorkIndexItems } from "@/features/navigation/public/workIndex";
import { PluginBoundary } from "@/extensions/host/PluginBoundary";
import { Slot } from "@/extensions/host/Slot";
import { space, radius, type } from "@flame/ui/tokens.stylex";
import { ToggleButton, ToggleButtonGroup, vocab } from "@flame/ui";
import { useT } from "@/lib/i18n/index";
import { useSidebar, type SessionView } from "./SidebarProvider";
const sp = stylex.create({
  panel: { display: "flex", minHeight: 0, minWidth: 0, flex: 1, flexDirection: "column" },
  spacer: { minWidth: space.s2, flex: 1 },
  actions: {
    flexShrink: 0,
    paddingInline: "var(--density-navigation-gutter)",
    paddingBlock: space.s2,
  },
  mode: {
    minWidth: 0,
    paddingInline: space.s2,
    borderRadius: radius.row,
    "--toggle-bg": "transparent",
    "--toggle-hover": "var(--wash-nav-hover)",
    "--toggle-ink": "var(--muted)",
  },
  currentMode: {
    "--toggle-bg": "var(--segment)",
    "--toggle-hover": "var(--segment)",
    "--toggle-ink": "var(--segment-foreground)",
    boxShadow: "var(--shadow-control)",
  },
  foot: { marginTop: "auto", flexShrink: 0 },
});

function SessionViewPicker() {
  const { view, setView } = useSidebar();
  const t = useT();
  return (
    <ToggleButtonGroup<SessionView>
      fullWidth
      size="sm"
      isDetached
      disallowEmptySelection
      aria-label={t("workbenchSearch.sessions")}
      value={[view]}
      onValueChange={([next]) => next && setView(next)}
    >
      {(["recent", "grouped"] as const).map((mode) => (
        <ToggleButton
          key={mode}
          value={mode}
          {...stylex.props(sp.mode, type.uiSm, view === mode && sp.currentMode)}
        >
          <span {...stylex.props(vocab.truncate)}>{t(`workIndex.view.${mode}`)}</span>
        </ToggleButton>
      ))}
    </ToggleButtonGroup>
  );
}

export function SidebarPanel() {
  const items = useWorkIndexItems();

  return (
    <div data-slot="work-index" {...stylex.props(sp.panel)}>
      <AgentSurfaceHeader divider={false} corner="drawer">
        <span {...stylex.props(sp.spacer)} />
        <Slot name="sidebar.header" />
      </AgentSurfaceHeader>

      <div {...stylex.props(sp.actions)}>
        <SessionViewPicker />
      </div>

      <AgentWorkIndexBody>
        {items.map((item) => {
          const Body = item.component;
          return (
            <AgentWorkIndexSection key={item.id}>
              <PluginBoundary plugin={`work-index:${item.id}`} label={`${item.id} work index item`}>
                <Body />
              </PluginBoundary>
            </AgentWorkIndexSection>
          );
        })}
      </AgentWorkIndexBody>

      <div {...stylex.props(sp.foot)}>
        <Slot name="sidebar.actions" className={stylex.props(sp.actions).className} />
        <Slot name="sidebar.footer" />
      </div>
    </div>
  );
}
