import * as stylex from "@stylexjs/stylex";
import {
  useRef,
  useState,
  useSyncExternalStore,
  useTransition,
  type ReactNode,
} from "react";
import type { WorkbenchContext, Translate } from "@flame/component-sdk";
import type { MCPServer } from "@flame/runtime-client/wire";
import { Ellipsis } from "@flame/icons/react";
import {
  Button,
  Disclosure,
  Dropdown,
  Icon,
  ListRow,
  Metadata,
  Notice,
  RecordExcerpt,
  RecordMeta,
  RecordSummary,
  Switch,
  vocab,
} from "@flame/ui";
import { CommandFeedback, ReadFailure } from "./feedback";
import { directoryTarget } from "./model";
import {
  shouldObserveAuthorization,
  toolPolicyKey,
  type AuthorizationObservation,
  type MCPSettings,
} from "./settings";
import { ToolTable } from "./toolTable";

export type ServerTask = "edit" | "delete";

interface ServerProps {
  context: WorkbenchContext;
  settings: MCPSettings;
  server: MCPServer;
  t: Translate;
}

const UNSUCCESSFUL = ["denied", "expired", "failed"];

const isWebAddress = (url: string | undefined) =>
  url !== undefined && /^https?:\/\//iu.test(url);

/** What keeps an enabled server from being used, and the way on. */
function ConnectionNotice({
  context,
  settings,
  server,
  signIn,
  isSigningIn,
  t,
}: ServerProps & {
  signIn: AuthorizationObservation | undefined;
  isSigningIn: boolean;
}) {
  const [isSending, send] = useTransition();
  // While it connects again, the reason it asked for stays until there is an answer.
  const [lastProblem, setLastProblem] = useState(server.problem);
  const isConnecting = server.state === "connecting";
  const problem = isConnecting ? lastProblem : server.problem;
  if (problem !== lastProblem) setLastProblem(problem);

  const command = (
    label: string,
    run: () => Promise<unknown>,
    isPending: boolean,
  ) => ({
    label: t(label),
    onClick: () =>
      send(async () => {
        await run();
      }),
    isPending: isSending || isPending,
    disabled: settings.unanswered(server.id),
  });

  const { attempt, authorizationUrl } = signIn?.read.data ?? {};
  if (isSigningIn && isWebAddress(authorizationUrl))
    return (
      <Notice action={{ label: t("mcp.signIn.open"), href: authorizationUrl! }}>
        {t("mcp.signIn.continue")}
      </Notice>
    );
  if (isSigningIn && signIn?.read.phase === "failed")
    return (
      <ReadFailure
        read={signIn.read}
        t={t}
        retry={() => settings.retryAuthorization(context, server.id)}
      />
    );
  if (!isSigningIn && !problem) return null;

  const target = directoryTarget(server);
  const code = problem?.code;
  const endedWithout =
    code === "mcp_authorization_failed" ||
    (signIn?.isWatched && UNSUCCESSFUL.includes(attempt?.state ?? ""));
  if (isSigningIn || endedWithout || code === "mcp_authorization_required") {
    const reason =
      !isSigningIn && endedWithout
        ? "mcp_authorization_failed"
        : "mcp_authorization_required";
    return (
      <Notice
        status={reason === "mcp_authorization_failed" ? "danger" : "warning"}
        action={
          server.editable
            ? command(
                "mcp.signIn",
                () => settings.authorize(context, target),
                isSigningIn,
              )
            : undefined
        }
      >
        {t(`mcpStatus.${reason}`)}
      </Notice>
    );
  }
  return (
    <Notice
      status="danger"
      action={command(
        "mcp.reconnect",
        () => settings.reconnect(context, target),
        isConnecting,
      )}
    >
      {t(`mcpStatus.${code}`)}
    </Notice>
  );
}

function ServerDetails({
  server,
  children,
  t,
}: {
  server: MCPServer;
  children: ReactNode;
  t: Translate;
}) {
  const { connection } = server;
  const address =
    connection.transport === "http"
      ? connection.url
      : connection.executable.label;
  return (
    <>
      <Metadata data-copyable="" {...stylex.props(vocab.mono)}>
        {address}
      </Metadata>
      {server.state === "ready" ? (
        children
      ) : (
        <Metadata>{t("mcp.tools.afterConnect")}</Metadata>
      )}
    </>
  );
}

export function ServerRow({
  isOpen,
  open,
  ...props
}: ServerProps & {
  /** Its dialog tells what became of its commands. */
  isOpen: boolean;
  open(task: ServerTask, opener: HTMLElement): void;
}) {
  const { context, settings, server, t } = props;
  const { authorizations } = useSyncExternalStore(
    settings.subscribe,
    settings.getSnapshot,
  );
  const menu = useRef<HTMLButtonElement>(null);
  const { id, name, state, enabled, editable, toolCount } = server;
  const isHeld = settings.unanswered(id);
  const more = t("mcp.actions", { server: name });
  const signIn = authorizations.get(id);
  const isSigningIn =
    signIn !== undefined && shouldObserveAuthorization(signIn);
  const standing =
    state === "disconnected" || (state === "connecting" && !isSigningIn)
      ? t(`mcp.status.${state}`)
      : toolCount !== undefined && t("mcp.toolCount", { count: toolCount });
  return (
    <ListRow>
      <Disclosure>
        <Disclosure.Heading>
          <Disclosure.Trigger>
            <RecordSummary
              title={name}
              status={standing && <RecordMeta>{standing}</RecordMeta>}
              description={
                server.description && (
                  <RecordExcerpt lines={1}>{server.description}</RecordExcerpt>
                )
              }
            />
            <Disclosure.Indicator />
          </Disclosure.Trigger>
          {editable && (
            <Switch
              aria-label={t("mcp.enable.aria", { server: name })}
              disabled={isHeld}
              checked={enabled}
              onCheckedChange={(value) =>
                settings.setEnabled(context, directoryTarget(server), value)
              }
            />
          )}
          {(editable || enabled) && (
            <Dropdown>
              <Button ref={menu} aria-label={more} variant="ghost" isIconOnly>
                <Icon glyph={Ellipsis} />
              </Button>
              <Dropdown.Popover placement="bottom end" aria-label={more}>
                <Dropdown.Menu>
                  {enabled && (
                    <Dropdown.Item
                      disabled={isHeld}
                      onClick={() =>
                        void settings.reconnect(
                          context,
                          directoryTarget(server),
                        )
                      }
                    >
                      {t("mcp.reconnect")}
                    </Dropdown.Item>
                  )}
                  {editable && (
                    <>
                      <Dropdown.Item
                        disabled={isHeld}
                        onAfterClose={() => open("edit", menu.current!)}
                      >
                        {t("common.edit")}
                      </Dropdown.Item>
                      <Dropdown.Item
                        variant="danger"
                        disabled={isHeld}
                        onAfterClose={() => open("delete", menu.current!)}
                      >
                        {t("common.delete")}
                      </Dropdown.Item>
                    </>
                  )}
                </Dropdown.Menu>
              </Dropdown.Popover>
            </Dropdown>
          )}
        </Disclosure.Heading>
        {!isOpen &&
          [id, toolPolicyKey(id)].map((resource) => (
            <CommandFeedback
              key={resource}
              context={context}
              settings={settings}
              resource={resource}
              t={t}
            />
          ))}
        <ConnectionNotice
          {...props}
          signIn={signIn}
          isSigningIn={isSigningIn}
        />
        <Disclosure.Content>
          <Disclosure.Body>
            <ServerDetails server={server} t={t}>
              <ToolTable {...props} />
            </ServerDetails>
          </Disclosure.Body>
        </Disclosure.Content>
      </Disclosure>
    </ListRow>
  );
}
