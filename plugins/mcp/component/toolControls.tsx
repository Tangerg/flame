import * as token from "@flame/ui/tokens.stylex";
import { useEffect, useEffectEvent, useSyncExternalStore } from "react";
import type { ComponentContext, Translate } from "@flame/component-sdk";
import type { ToolID } from "@flame/runtime-client/wire";
import { Wrench } from "@flame/icons/react";
import {
  EmptyState,
  ListRow,
  RecordExcerpt,
  RecordGroup,
  RecordHeading,
  Switch,
} from "@flame/ui";

import type { MCPSettings } from "./settings";
import { ReadStatus } from "./feedback";
const column = {
  display: "grid",
  minWidth: 0,
  gap: token.layout.contentGap,
} as const;
const controls = {
  display: "flex",
  flexWrap: "wrap",
  alignItems: "center",
  justifyContent: "flex-end",
  gap: token.layout.contentGap,
  minWidth: 0,
} as const;
const choice = {
  display: "inline-flex",
  alignItems: "center",
  gap: token.layout.controlGap,
  minWidth: 0,
  maxWidth: "100%",
} as const;
function toolSource(ref: ToolID) {
  switch (ref.origin) {
    case "builtin":
      return `builtin/${ref.name}`;
    case "plugin":
      return `${ref.source.installationId}/${ref.source.contributionId}/${ref.name}`;
    case "mcp":
      return `${ref.serverId}/${ref.name}`;
  }
}
export function ToolControls({
  context,
  settings,
  server,
  t,
}: {
  context: ComponentContext;
  settings: MCPSettings;
  server: string;
  t: Translate;
}) {
  const state = useSyncExternalStore(settings.subscribe, settings.getSnapshot);
  const key = server;
  const load = useEffectEvent(() => settings.readTools(context, server));
  useEffect(() => load(), [settings, context.signal, key]);
  const tools = state.tools.get(key);

  const rules = state.rules;

  const busy = settings.busy(key) || state.probing.has(key);
  return (
    <div style={column}>
      <ReadStatus
        read={state.identities}
        title={t("mcp.error.loadAutoApproveRules")}
        t={t}
        retry={() => settings.readRules(context)}
      />
      <ReadStatus
        read={rules}
        title={t("mcp.error.loadAutoApproveRules")}
        t={t}
        retry={() => settings.readRules(context)}
      />
      <ReadStatus
        read={tools}
        title={t("mcp.error.loadTools")}
        t={t}
        retry={() => settings.readTools(context, server)}
      />
      {tools?.data !== undefined &&
        (tools.data.length ? (
          <RecordGroup variant="list">
            {tools.data.map((tool) => (
              <ListRow key={tool.id} data-focus-unit="">
                <RecordHeading
                  title={
                    tool.title ? `${tool.title} · ${tool.name}` : tool.name
                  }
                  description={
                    <>
                      {!tool.available && (
                        <RecordExcerpt>
                          {t("mcp.tools.unavailable")}
                        </RecordExcerpt>
                      )}
                      {tool.description && (
                        <RecordExcerpt>{tool.description}</RecordExcerpt>
                      )}
                      {tool.conflicts.length > 0 && (
                        <span style={{ display: "block" }}>
                          {t("mcp.tools.nameConflict", {
                            name: tool.modelName,
                            sources: tool.conflicts.map(toolSource).join(", "),
                          })}
                        </span>
                      )}
                    </>
                  }
                  actions={
                    <div style={controls}>
                      <div style={choice}>
                        <span>{t("mcp.tools.enabled")}</span>
                        <Switch
                          checked={tool.exposure.enabled}
                          disabled={busy || tools.phase !== "ready"}
                          onCheckedChange={(on) =>
                            void settings.setExposure(context, tool, on)
                          }
                        >
                          <Switch.Content
                            aria-label={t("mcp.tools.enable.aria", {
                              tool: tool.name,
                            })}
                          >
                            <Switch.Control>
                              <Switch.Thumb />
                            </Switch.Control>
                          </Switch.Content>
                        </Switch>
                      </div>
                      <div style={choice}>
                        <span>{t("mcp.tools.autoApprove")}</span>
                        <Switch
                          checked={
                            settings.autoApproveRule(server, tool.name)
                              ?.stale === false
                          }
                          disabled={
                            busy ||
                            rules.phase !== "ready" ||
                            state.identities.phase !== "ready" ||
                            !settings.identity(server, tool.name)
                          }
                          onCheckedChange={(on) =>
                            void settings.setAutoApprove(
                              context,
                              server,
                              tool.name,
                              on,
                            )
                          }
                        >
                          <Switch.Content
                            aria-label={t("mcp.tools.autoApprove.aria", {
                              tool: tool.name,
                            })}
                          >
                            <Switch.Control>
                              <Switch.Thumb />
                            </Switch.Control>
                          </Switch.Content>
                        </Switch>
                      </div>
                    </div>
                  }
                />
              </ListRow>
            ))}
          </RecordGroup>
        ) : (
          <EmptyState icon={Wrench} title={t("mcp.tools.empty")} />
        ))}
    </div>
  );
}
