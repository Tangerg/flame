import * as token from "@flame/ui/tokens.stylex";
import { useId, useState, useSyncExternalStore } from "react";
import type { ComponentContext, Translate } from "@flame/component-sdk";
import { Pencil } from "@flame/icons/react";
import {
  Button,
  Disclosure,
  Metadata,
  RecordBody,
  RecordMeta,
  RecordSummary,
  Switch,
  Tooltip,
  Icon,
  ListRow,
} from "@flame/ui";
import { directoryTarget, serverKey, type MCPServerSettings } from "./model";
import {
  shouldObserveAuthorization,
  toolPolicyKey,
  type MCPSettings,
} from "./settings";
import { ServerForm } from "./serverForm";
import { ToolControls } from "./toolControls";
import { CommandFeedback, ReadStatus } from "./feedback";
// Messages and the editor sit below the row on its text edge; empty, the column takes no space.
const below = {
  display: "grid",
  gap: token.layout.contentGap,
  minWidth: 0,
  paddingInline: token.rowInset.inline,
} as const;
interface ServerRowProps {
  context: ComponentContext;
  settings: MCPSettings;
  server: MCPServerSettings;
  t: Translate;
}

function ServerConnectionButton({
  context,
  settings,
  server,
  t,
  signingIn,
  running,
  busy,
}: ServerRowProps & { signingIn: boolean; running: boolean; busy: boolean }) {
  if (!server.enabled && !signingIn) return null;
  const needsSignIn = signingIn || server.status === "needsAuth";
  const label = needsSignIn
    ? signingIn
      ? "mcp.signingIn"
      : "mcp.signIn"
    : "mcp.reconnect";
  return (
    <Button
      disabled={busy || signingIn}
      focusableWhenDisabled
      aria-label={t(`${label}.aria`, { server: server.id.name })}
      style={{ justifySelf: "start" }}
      onClick={() =>
        void (needsSignIn
          ? settings.authorize(context, server.id)
          : settings.reconnect(context, server.id))
      }
      variant={needsSignIn ? "primary" : "tertiary"}
      size="sm"
      isPending={running || server.status === "connecting" || signingIn}
    >
      {t(label)}
    </Button>
  );
}

export function ServerRow({ context, settings, server, t }: ServerRowProps) {
  const state = useSyncExternalStore(settings.subscribe, settings.getSnapshot);
  const key = serverKey(server.id);
  const policy = toolPolicyKey(server.id);
  const target = directoryTarget(server);
  const command = state.commands.get(key);
  const busy = settings.busy(key) || state.probing.has(key);
  const [editing, setEditing] = useState<HTMLElement | null>(null);
  const panelId = useId();
  const observation = state.authorizations.get(key);
  const authorization = observation?.read.data;
  const signingIn =
    observation !== undefined && shouldObserveAuthorization(observation);
  const hasTools = (server.toolCount ?? 0) > 0;
  const name = (
    <span style={{ whiteSpace: "pre-wrap", overflowWrap: "anywhere" }}>
      {server.id.name}
    </span>
  );
  const status = (
    <RecordMeta>
      <span
        style={
          server.status === "failed"
            ? { color: token.color.dangerSoftForeground }
            : undefined
        }
      >
        {t(`mcp.status.${server.status}`)}
      </span>
      {server.toolCount !== undefined && (
        <span>{t("mcp.toolCount", { count: server.toolCount })}</span>
      )}
    </RecordMeta>
  );
  const actions = target && (
    <>
      <Switch
        checked={server.enabled}
        disabled={busy || signingIn}
        onCheckedChange={(value) =>
          void settings.setEnabled(context, target, value)
        }
      >
        <Switch.Content
          aria-label={t("mcp.enable.aria", { server: server.id.name })}
        >
          <Switch.Control>
            <Switch.Thumb />
          </Switch.Control>
        </Switch.Content>
      </Switch>
      <Tooltip>
        <Button
          aria-label={t("mcp.edit", { server: server.id.name })}
          aria-expanded={editing !== null}
          aria-controls={panelId}
          onClick={(event) => {
            if (editing) settings.discardDraft(context, key);
            setEditing(editing ? null : event.currentTarget);
          }}
          variant={editing !== null ? "tertiary" : "ghost"}
          isIconOnly
          size="sm"
        >
          <Icon glyph={Pencil} size="sm" />
        </Button>
        <Tooltip.Content>
          {t("mcp.edit", { server: server.id.name })}
        </Tooltip.Content>
      </Tooltip>
    </>
  );
  return (
    <div>
      <ListRow>
        <Disclosure>
          <Disclosure.Heading>
            <Disclosure.Trigger>
              <RecordSummary title={name} status={status} />
              <Disclosure.Indicator />
            </Disclosure.Trigger>
            {actions}
          </Disclosure.Heading>
          <Disclosure.Content>
            <Disclosure.Body>
              <ServerConnectionButton
                context={context}
                settings={settings}
                server={server}
                t={t}
                signingIn={signingIn}
                running={command?.phase === "running"}
                busy={busy}
              />
              {!server.enabled && (
                <Metadata>{t("mcp.tools.enableToView")}</Metadata>
              )}
              {state.commands.get(policy)?.phase === "running" && (
                <Metadata role="status">{t("mcp.saving")}</Metadata>
              )}
              <CommandFeedback
                context={context}
                settings={settings}
                resource={policy}
                t={t}
              />
              {hasTools && (
                <ToolControls
                  context={context}
                  settings={settings}
                  server={server.id}
                  t={t}
                />
              )}
            </Disclosure.Body>
          </Disclosure.Content>
        </Disclosure>
      </ListRow>
      <div style={below}>
        {server.status === "failed" && server.errorDetail && (
          <RecordBody>{t(`mcpStatus.${server.errorDetail}`)}</RecordBody>
        )}
        {authorization?.status.type === "unconfirmed" && (
          <div role="status">
            <RecordBody>{t("mcp.signIn.unconfirmed")}</RecordBody>
          </div>
        )}
        {authorization?.status.type === "failed" && (
          <div role="alert">
            <RecordBody>{t("mcpStatus.mcp_authorization_failed")}</RecordBody>
          </div>
        )}
        {observation && (
          <ReadStatus
            read={observation.read}
            t={t}
            retry={() => settings.retryAuthorization(context, server.id)}
          />
        )}
        {!editing && (
          <CommandFeedback
            context={context}
            settings={settings}
            resource={key}
            t={t}
          />
        )}
        {editing && (
          <div id={panelId}>
            <ServerForm
              returnFocus={editing}
              context={context}
              settings={settings}
              t={t}
              server={server}
              onDone={() => setEditing(null)}
              onCancel={() => setEditing(null)}
            />
          </div>
        )}
      </div>
    </div>
  );
}
