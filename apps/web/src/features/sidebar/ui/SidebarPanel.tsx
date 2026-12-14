import * as stylex from "@stylexjs/stylex";
import { AgentSurfaceHeader } from "@/ui/agent/index";
import { AgentWorkIndexBody, AgentWorkIndexSection } from "@/ui/agent/index";
import { useWorkIndexItems } from "@/features/navigation/public/workIndex";
import { PluginBoundary } from "@/extensions/host/PluginBoundary";
import { Slot } from "@/extensions/host/Slot";
import { space } from "@flame/ui/tokens.stylex";
const sp = stylex.create({
  panel: { display: "flex", minHeight: 0, minWidth: 0, flex: 1, flexDirection: "column" },
  spacer: { minWidth: space.s2, flex: 1 },
  actions: {
    flexShrink: 0,
    paddingInline: "var(--density-navigation-gutter)",
    paddingBlock: space.s2,
  },
  foot: { marginTop: "auto", flexShrink: 0 },
});

export function SidebarPanel() {
  const items = useWorkIndexItems();

  return (
    <div data-slot="work-index" {...stylex.props(sp.panel)}>
      <AgentSurfaceHeader divider={false} corner="drawer">
        <span {...stylex.props(sp.spacer)} />
      </AgentSurfaceHeader>

      <Slot name="sidebar.actions" className={stylex.props(sp.actions).className} />

      <AgentWorkIndexBody>
        {items.map((item) => {
          const Body = item.component;
          return (
            <AgentWorkIndexSection key={item.id}>
              <PluginBoundary
                plugin={`work-index:${item.id}`}
                label={`${item.id} work index item`}
              >
                <Body />
              </PluginBoundary>
            </AgentWorkIndexSection>
          );
        })}
      </AgentWorkIndexBody>

      <div {...stylex.props(sp.foot)}>
        <Slot name="sidebar.footer" />
      </div>
    </div>
  );
}
