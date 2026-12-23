import * as token from "@flame/ui/tokens.stylex";
import { useId, useState, useSyncExternalStore } from "react";
import type { WorkbenchContext, Translate } from "@flame/component-sdk";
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
import { directoryTarget } from "./model";
import type { MCPServer } from "@flame/runtime-client/wire";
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
  context: WorkbenchContext;
  settings: MCPSettings;
  server: MCPServer;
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
  const needsSignIn =
    signingIn || (server.state === "authorizationRequired" && server.editable);
  const label = needsSignIn
    ? signingIn
      ? "mcp.signingIn"
      : "mcp.signIn"
    : "mcp.reconnect";
  return (
    <Button
      disabled={busy || signingIn}
      focusableWhenDisabled
      aria-label={t(`${label}.aria`, { server: server.name })}
      style={{ justifySelf: "start" }}
      onClick={() =>
        void (needsSignIn
          ? settings.authorize(context, directoryTarget(server))
          : settings.reconnect(context, directoryTarget(server)))
      }
      variant={needsSignIn ? "primary" : "tertiary"}
      size="sm"
      isPending={running || server.state === "connecting" || signingIn}
    >
      {t(label)}
    </Button>
  );
}

export function ServerRow({ context, settings, server, t }: ServerRowProps) {
  const state = useSyncExternalStore(settings.subscribe, settings.getSnapshot);
  const key = server.id;
  const policy = toolPolicyKey(server.id);
  const target = directoryTarget(server);
  const command = state.commands.get(key);
  const busy = settings.busy(key) || state.probing.has(key);
  const [editing, setEditing] = useState<HTMLElement | null>(null);
  const panelId = useId();
  const observation = state.authorizations.get(key);
  const detail =
    observation?.read.phase === "ready" ? observation.read.data : undefined;
  const authorization = detail?.attempt;
  const authorizationURL =
    authorization?.state === "authorizing" &&
    detail?.authorizationUrl &&
    /^https?:\/\//iu.test(detail.authorizationUrl)
      ? detail.authorizationUrl
      : undefined;
  const signingIn =
    observation !== undefined && shouldObserveAuthorization(observation);
  const name = (
    <span style={{ whiteSpace: "pre-wrap", overflowWrap: "anywhere" }}>
      {server.name}
    </span>
  );
  const status = (
    <RecordMeta>
      <span
        style={
          server.state === "failed"
            ? { color: token.color.dangerSoftForeground }
            : undefined
        }
      >
        {t(`mcp.status.${server.state}`)}
      </span>
      {server.toolCount !== undefined && (
        <span>{t("mcp.toolCount", { count: server.toolCount })}</span>
      )}
    </RecordMeta>
  );
  const actions = server.editable && (
    <>
      <Switch
        checked={server.enabled}
        disabled={busy || signingIn}
        onCheckedChange={(value) =>
          void settings.setEnabled(context, target, value)
        }
      >
        <Switch.Content
          aria-label={t("mcp.enable.aria", { server: server.name })}
        >
          <Switch.Control>
            <Switch.Thumb />
          </Switch.Control>
        </Switch.Content>
      </Switch>
      <Tooltip>
        <Button
          aria-label={t("mcp.edit", { server: server.name })}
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
          {t("mcp.edit", { server: server.name })}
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
              {
                <ToolControls
                  context={context}
                  settings={settings}
                  server={server.id}
                  t={t}
                />
              }
            </Disclosure.Body>
          </Disclosure.Content>
        </Disclosure>
      </ListRow>
      <div style={below}>
        {server.state === "failed" && server.problem?.code && (
          <RecordBody>{t(`mcpStatus.${server.problem?.code}`)}</RecordBody>
        )}
        {authorizationURL && (
          <a href={authorizationURL} target="_blank" rel="noopener noreferrer">
            {t("mcp.signIn")}
          </a>
        )}
        {authorization?.problem?.code === "effect_unresolved" && (
          <div role="status">
            <RecordBody>{t("mcp.signIn.unconfirmed")}</RecordBody>
          </div>
        )}
        {authorization?.finishedAt &&
          authorization.state !== "connected" &&
          authorization.problem?.code !== "effect_unresolved" && (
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
