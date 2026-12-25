import { useEffect, useEffectEvent, useSyncExternalStore } from "react";
import type { WorkbenchContext, Translate } from "@flame/component-sdk";
import type { MCPServer, MCPTool, ToolID } from "@flame/runtime-client/wire";
import {
  Metadata,
  RecordExcerpt,
  RecordMeta,
  RecordSummary,
  Switch,
  Table,
  SkeletonList,
} from "@flame/ui";
import { ReadFailure } from "./feedback";
import type { MCPSettings } from "./settings";

const toolSource = (tool: ToolID) =>
  `${tool.origin === "mcp" ? tool.serverId : tool.origin}/${tool.name}`;

const words = (text: string) => text.toLowerCase().replace(/[\s_-]+/g, " ");

function ToolSummary({ tool, t }: { tool: MCPTool; t: Translate }) {
  const { name, title = name, description, exposure, conflicts } = tool;
  return (
    <RecordSummary
      title={title}
      status={
        <RecordMeta>
          {words(title) !== words(name) && <span>{name}</span>}
          {!exposure.available && <span>{t("mcp.tools.unavailable")}</span>}
        </RecordMeta>
      }
      description={
        <>
          {description && <RecordExcerpt>{description}</RecordExcerpt>}
          {conflicts.length > 0 && (
            <span style={{ display: "block" }}>
              {t("mcp.tools.nameConflict", {
                name: tool.modelName,
                sources: conflicts.map(toolSource).join(", "),
              })}
            </span>
          )}
        </>
      }
    />
  );
}

/** What a connected server offers, and what the agent may do with it. */
export function ToolTable({
  context,
  settings,
  server,
  t,
}: {
  context: WorkbenchContext;
  settings: MCPSettings;
  server: MCPServer;
  t: Translate;
}) {
  const { tools, identities, rules } = useSyncExternalStore(
    settings.subscribe,
    settings.getSnapshot,
  );
  const read = tools.get(server.id);
  const load = useEffectEvent(() => settings.readTools(context, server.id));
  useEffect(() => load(), [settings, context.signal, server.id]);
  const isHeld = settings.unanswered(server.id);

  return (
    <>
      <ReadFailure
        read={read}
        title={t("mcp.error.loadTools")}
        t={t}
        retry={() => settings.readTools(context, server.id)}
      />
      <ReadFailure
        read={identities.phase === "failed" ? identities : rules}
        title={t("mcp.error.loadAutoApproveRules")}
        t={t}
        retry={() => settings.readRules(context)}
      />
      {read?.phase !== "failed" && !read?.data && (
        <SkeletonList variant="label" label={t("common.loading")} />
      )}
      {read?.data?.length === 0 && <Metadata>{t("mcp.tools.empty")}</Metadata>}
      {!!read?.data?.length && (
        <Table label={t("mcp.tools.label", { server: server.name })}>
          <Table.Header>
            <Table.Column isRowHeader>{t("mcp.tools.name")}</Table.Column>
            <Table.Column>{t("mcp.tools.enabled")}</Table.Column>
            <Table.Column>{t("mcp.tools.autoApprove")}</Table.Column>
          </Table.Header>
          <Table.Body>
            {read.data.map((tool) => (
              <Table.Row key={tool.id}>
                <Table.RowHeader fluid>
                  <ToolSummary tool={tool} t={t} />
                </Table.RowHeader>
                <Table.Cell control>
                  <Switch
                    aria-label={t("mcp.tools.enable.aria", { tool: tool.name })}
                    disabled={isHeld}
                    checked={tool.exposure.enabled}
                    onCheckedChange={(enabled) =>
                      settings.setExposure(context, tool, enabled)
                    }
                  />
                </Table.Cell>
                <Table.Cell control>
                  <Switch
                    aria-label={t("mcp.tools.autoApprove.aria", {
                      tool: tool.name,
                    })}
                    disabled={
                      isHeld ||
                      !rules.data ||
                      !settings.identity(server.id, tool.name)
                    }
                    checked={
                      settings.autoApproveRule(server.id, tool.name)?.stale ===
                      false
                    }
                    onCheckedChange={(allowed) =>
                      settings.setAutoApprove(
                        context,
                        server.id,
                        tool.name,
                        allowed,
                      )
                    }
                  />
                </Table.Cell>
              </Table.Row>
            ))}
          </Table.Body>
        </Table>
      )}
    </>
  );
}
