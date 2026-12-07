import * as stylex from "@stylexjs/stylex";
import { useState } from "react";
import { ContentVisibility, Segmented } from "@flame/ui";
import { AgentSurfaceHeader } from "@/ui/agent/index";
import { AgentWorkIndexBody, AgentWorkIndexSection } from "@/ui/agent/index";
import { SessionActivity } from "@/features/sidebar/activity";
import { useWorkIndexItems } from "@/features/navigation/public/workIndex";
import { PluginBoundary } from "@/extensions/host/PluginBoundary";
import { Slot } from "@/extensions/host/Slot";
import { useT } from "@/lib/i18n/index";
import { space } from "@flame/ui/tokens.stylex";
const sp = stylex.create({
  panel: { display: "flex", minHeight: 0, minWidth: 0, flex: 1, flexDirection: "column" },
  spacer: { minWidth: space.s2, flex: 1 },
  actions: {
    flexShrink: 0,
    paddingInline: "var(--density-navigation-gutter)",
    paddingBlock: space.s2,
  },
  views: { flexShrink: 0, paddingInline: "var(--density-navigation-gutter)" },
  grouped: {
    display: { default: "flex", ":is([hidden])": "none" },
    flex: 1,
    minHeight: 0,
    minWidth: 0,
  },
  foot: { marginTop: "auto", flexShrink: 0 },
});

export function SidebarPanel() {
  const t = useT();
  const items = useWorkIndexItems();
  const [view, setView] = useState<"grouped" | "recent" | "pinned">("grouped");
  const grouped = view === "grouped";

  return (
    <div {...stylex.props(sp.panel)}>
      <AgentSurfaceHeader divider={false} corner="drawer">
        <span {...stylex.props(sp.spacer)} />
      </AgentSurfaceHeader>

      <Slot name="sidebar.actions" className={stylex.props(sp.actions).className} />

      <div {...stylex.props(sp.views)}>
        <Segmented
          ariaLabel={t("workIndex.view.label")}
          value={view}
          onChange={setView}
          options={[
            { value: "grouped", label: t("workIndex.view.grouped") },
            { value: "recent", label: t("workIndex.section.recent") },
            { value: "pinned", label: t("session.status.pinned") },
          ]}
        />
      </div>
      <div hidden={!grouped} {...stylex.props(sp.grouped)}>
        <ContentVisibility visible={grouped}>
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
        </ContentVisibility>
      </div>
      {!grouped && (
        <AgentWorkIndexBody key={view}>
          <SessionActivity pinned={view === "pinned"} />
        </AgentWorkIndexBody>
      )}

      <div {...stylex.props(sp.foot)}>
        <Slot name="sidebar.footer" />
      </div>
    </div>
  );
}
