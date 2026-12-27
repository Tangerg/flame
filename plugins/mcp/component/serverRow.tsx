import * as stylex from "@stylexjs/stylex";
import {
  useRef,
  useState,
  useSyncExternalStore,
  useTransition,
  type RefObject,
  type MouseEvent,
} from "react";
import type { WorkbenchContext, Translate } from "@flame/component-sdk";
import type { MCPServer } from "@flame/runtime-client/wire";
import {
  ListRow,
  MoreMenu,
  Notice,
  RecordExcerpt,
  RecordHeading,
  RecordMeta,
  Switch,
  vocab,
} from "@flame/ui";
import { CommandFeedback, ReadFailure } from "./feedback";
import { directoryTarget, serverAddress } from "./model";
import {
  serverKey,
  shouldObserveAuthorization,
  type AuthorizationObservation,
  type MCPSettings,
} from "./settings";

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
  trigger,
  t,
}: ServerProps & {
  signIn: AuthorizationObservation | undefined;
  isSigningIn: boolean;
  trigger: RefObject<HTMLElement | null>;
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
    onClick: (event: MouseEvent<HTMLButtonElement>) => {
      trigger.current = event.currentTarget;
      send(async () => {
        await run();
      });
    },
    isPending: isSending || isPending,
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
        retry={() => settings.retryAuthorization(context, server.name)}
      />
    );
  if (settings.unanswered(server.name) || (!isSigningIn && !problem))
    return null;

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
        action={command(
          "mcp.signIn",
          () => settings.authorize(context, target),
          isSigningIn,
        )}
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
  const trigger = useRef<HTMLElement>(null);
  const toggle = useRef<HTMLElement>(null);
  const { authorizations } = useSyncExternalStore(
    settings.subscribe,
    settings.getSnapshot,
  );
  const { name, state, enabled, toolCount } = server;
  const isHeld = settings.unanswered(name);
  const more = t("mcp.actions", { server: name });
  const signIn = authorizations.get(name);
  const isSigningIn =
    signIn !== undefined && shouldObserveAuthorization(signIn);
  const standing =
    state === "disconnected" || (state === "connecting" && !isSigningIn)
      ? t(`mcp.status.${state}`)
      : toolCount !== undefined && t("mcp.toolCount", { count: toolCount });
  return (
    <ListRow tabIndex={-1}>
      <RecordHeading
        title={name}
        status={standing && <RecordMeta>{standing}</RecordMeta>}
        description={
          <>
            {server.description && (
              <RecordExcerpt lines={1}>{server.description}</RecordExcerpt>
            )}
            <span data-copyable="" {...stylex.props(vocab.mono)}>
              {serverAddress(server)}
            </span>
          </>
        }
        actions={
          <>
            <Switch
              ref={toggle}
              aria-label={t("mcp.enable.aria", { server: name })}
              disabled={isHeld}
              checked={enabled}
              onCheckedChange={(value) => {
                trigger.current = toggle.current;
                return settings.setEnabled(
                  context,
                  directoryTarget(server),
                  value,
                );
              }}
            />
            <MoreMenu label={more}>
              {enabled && (
                <MoreMenu.Item
                  label={t("mcp.reconnect")}
                  disabled={isHeld}
                  onAfterClose={(opener) => {
                    trigger.current = opener;
                    opener.focus({ preventScroll: true });
                    void settings.reconnect(context, directoryTarget(server));
                  }}
                />
              )}
              <MoreMenu.Item
                label={t("common.edit")}
                disabled={isHeld}
                onAfterClose={(opener) => open("edit", opener)}
              />
              <MoreMenu.Item
                label={t("common.delete")}
                variant="danger"
                disabled={isHeld}
                onAfterClose={(opener) => open("delete", opener)}
              />
            </MoreMenu>
          </>
        }
      />
      {!isOpen && (
        <CommandFeedback
          context={context}
          settings={settings}
          resource={serverKey(name)}
          finalFocus={trigger}
          t={t}
        />
      )}
      <ConnectionNotice
        {...props}
        trigger={trigger}
        signIn={signIn}
        isSigningIn={isSigningIn}
      />
    </ListRow>
  );
}
