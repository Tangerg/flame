import { iconGlyph } from "@/ui/icons/index";
import { NavRow } from "@flame/ui";
import { useLayoutEffect, useRef } from "react";
import * as stylex from "@stylexjs/stylex";
import { type as typeStep } from "@flame/ui/tokens.stylex";
import { useLocale } from "@/lib/i18n";
import { LAB_INSTANCE_QUERY, scenarioSearch, SCENARIO_REQUEST } from "../selection";
import { localize } from "../story";
import { VISUAL_AGENT_SCENARIOS, type VisualAgentState } from "./agentFixtureStates";
import { VISUAL_WORKSPACE_SCENARIOS, type VisualWorkspaceState } from "./workspaceFixtureStates";
import { fx } from "./fixtureStyles";

type Scenario =
  | { fixture: "agent"; state: VisualAgentState }
  | { fixture: "workspace"; state: VisualWorkspaceState };

function iconFor(fixture: Scenario["fixture"], id: Scenario["state"]) {
  if (id === "settings") return "settings";
  if (id.includes("error")) return "alert";
  if (id === "delegated") return "bot";
  return fixture === "agent" ? "chat" : "panel-r";
}

export function ScenarioList({ fixture, state }: Scenario) {
  const locale = useLocale() === "zh" ? "zh-CN" : "en";
  const scenarios = fixture === "agent" ? VISUAL_AGENT_SCENARIOS : VISUAL_WORKSPACE_SCENARIOS;
  const title =
    fixture === "agent"
      ? { en: "Agent states", "zh-CN": "智能体状态" }
      : { en: "Workspace states", "zh-CN": "工作区状态" };
  const query = new URLSearchParams(window.location.search);
  const instanceId = query.get(LAB_INSTANCE_QUERY);
  const search = scenarioSearch(query, fixture);
  const listRef = useRef<HTMLElement>(null);
  useLayoutEffect(() => {
    const list = listRef.current;
    if (!list) return;
    const reveal = () => {
      const item =
        list.querySelector<HTMLElement>(":focus") ??
        list.querySelector<HTMLElement>("[aria-current]");
      if (!item) return;
      const bounds = item.getBoundingClientRect();
      const top = list.getBoundingClientRect().top + list.clientTop;
      const bottom = top + list.clientHeight;
      if (bounds.top < top) {
        list.scrollTop += bounds.top - top;
      } else if (bounds.bottom > bottom) {
        list.scrollTop += bounds.bottom - bottom;
      }
    };
    reveal();
    const observer = new ResizeObserver(reveal);
    observer.observe(list);
    return () => observer.disconnect();
  }, [state]);
  return (
    <nav ref={listRef} aria-label={title[locale]} {...stylex.props(fx.scroller)}>
      <span {...stylex.props(fx.listHead, typeStep.uiMd)}>{title[locale]}</span>
      {scenarios.map(({ id, title }) => (
        <NavRow
          key={id}
          icon={iconGlyph(iconFor(fixture, id))}
          active={id === state}
          aria-current={id === state ? "page" : undefined}
          nativeButton={false}
          render={<a role="link" href={`?${search}&state=${id}`} />}
          onClick={(event) => {
            if (
              !instanceId ||
              window.parent === window ||
              event.button !== 0 ||
              event.metaKey ||
              event.ctrlKey ||
              event.shiftKey ||
              event.altKey
            ) {
              return;
            }
            event.preventDefault();
            window.parent.postMessage(
              { type: SCENARIO_REQUEST, instanceId, fixture, state: id },
              window.location.origin,
            );
          }}
        >
          {localize(title, locale)}
        </NavRow>
      ))}
    </nav>
  );
}
