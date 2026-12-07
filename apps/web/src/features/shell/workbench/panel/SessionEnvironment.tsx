import * as stylex from "@stylexjs/stylex";
import { useSyncExternalStore, type ReactNode } from "react";
import { IconButton, SystemMessage, useContentVisible, vocab } from "@flame/ui";
import { color, face, space, type as typeStep } from "@flame/ui/tokens.stylex";
import { useRuntimeCapability } from "@/features/connection/public/capabilities";
import { useRuntime } from "@/features/connection/public/runtime";
import { useNotifications } from "@/features/notifications/public/notifier";
import { useWorkspaceCheckout } from "@/features/workspace/public/queries";
import { revealLocalPath, useWorkspace } from "@/features/workspace/public/workspace";
import { useT } from "@/lib/i18n/index";
import { useAsyncFeedback } from "@/lib/useAsyncFeedback";
import { Icon, iconGlyph } from "@/ui/icons/index";

const styles = stylex.create({
  details: {
    display: "grid",
    gridTemplateColumns: "fit-content(8rem) minmax(0, 1fr)",
    alignItems: "baseline",
    gap: `${space.s2} ${space.s3}`,
    margin: 0,
  },
  label: { display: "flex", alignItems: "flex-start", gap: space.s2, color: color.fgMuted },
  value: { margin: 0, minWidth: 0, overflowWrap: "anywhere", userSelect: "text" },
  directory: {
    display: "flex",
    alignItems: "center",
    justifyContent: "space-between",
    gap: space.s1,
  },
  path: { minWidth: 0 },
  inline: {
    display: "flex",
    flexWrap: "wrap",
    alignItems: "baseline",
    columnGap: space.s3,
    rowGap: space.s0_5,
    margin: 0,
  },
  fact: { display: "flex", flexWrap: "wrap", alignItems: "baseline", gap: space.s1, minWidth: 0 },
});

function EnvironmentFact({
  icon,
  label,
  children,
}: {
  icon: "folder" | "server" | "fork";
  label: string;
  children: ReactNode;
}) {
  return (
    <>
      <dt {...stylex.props(styles.label)}>
        <Icon name={icon} size="sm" {...stylex.props(vocab.hold, vocab.firstLine)} />
        <span>{label}</span>
      </dt>
      <dd {...stylex.props(styles.value)}>{children}</dd>
    </>
  );
}

function useSessionEnvironment(path?: string) {
  const runtime = useRuntime();
  const connection = useSyncExternalStore(
    runtime.connection.subscribeConnection,
    runtime.connection.connectionGeneration,
  );
  const endpoint = connection?.endpoint;
  const profile = runtime.endpoint.trustedRuntime();
  const name = profile?.endpoint === endpoint ? profile?.name : undefined;
  const canReadGit = useRuntimeCapability("git");
  const visible = useContentVisible();
  const request = canReadGit && visible && path && connection ? { path, connection } : undefined;
  const git = useWorkspaceCheckout(request);
  const reading = request && (git.isPending || git.isFetching);
  const checkout = request && git.isSuccess && !reading ? git.data : undefined;
  const checkoutStatus = reading
    ? "common.loading"
    : request && git.isError
      ? "session.environment.gitUnavailable"
      : undefined;
  const checkoutLabel = checkout?.linked
    ? "session.environment.worktree"
    : "session.environment.branch";
  return { runtime, connection, endpoint, name, checkout, checkoutStatus, checkoutLabel } as const;
}

export function ComposerEnvironment({ path }: { path?: string }) {
  const t = useT();
  const { endpoint, name, checkout, checkoutStatus, checkoutLabel } = useSessionEnvironment(path);
  return (
    <dl {...stylex.props(styles.inline, typeStep.uiXs)}>
      <div {...stylex.props(styles.fact)}>
        <dt {...stylex.props(vocab.muted)}>Runtime</dt>
        <dd {...stylex.props(styles.value)}>
          {endpoint ? (
            <>
              {name && (
                <>
                  <bdi>{name}</bdi>
                  {" · "}
                </>
              )}
              <bdi dir="ltr">{endpoint}</bdi>
            </>
          ) : (
            t("settings.connection.status.unavailable")
          )}
        </dd>
      </div>
      {(checkout || checkoutStatus) && (
        <div {...stylex.props(styles.fact)}>
          <dt {...stylex.props(vocab.muted)}>{t(checkoutLabel)}</dt>
          <dd {...stylex.props(styles.value)}>
            {checkout ? (
              checkout.branch ? (
                <bdi>{checkout.branch}</bdi>
              ) : (
                <>
                  {t("session.environment.detached")}
                  {checkout.head && (
                    <>
                      {" "}
                      <bdi dir="ltr">{checkout.head}</bdi>
                    </>
                  )}
                </>
              )
            ) : checkoutStatus ? (
              <span role="status">{t(checkoutStatus)}</span>
            ) : null}
          </dd>
        </div>
      )}
    </dl>
  );
}

export function EnvironmentDetails({ path, available }: { path: string; available: boolean }) {
  const t = useT();
  const { runtime, connection, endpoint, name, checkout, checkoutStatus, checkoutLabel } =
    useSessionEnvironment(available ? path : undefined);
  const workspace = useWorkspace();
  const { messages } = useNotifications();
  const canOpen = available && connection !== null && workspace.local.available();
  const { feedback, run } = useAsyncFeedback(canOpen ? path : undefined);
  return (
    <dl {...stylex.props(styles.details, typeStep.uiSm)}>
      <EnvironmentFact icon="folder" label={t("session.environment.directory")}>
        <div {...stylex.props(styles.directory)}>
          <code dir="ltr" {...stylex.props(face.mono, styles.path)}>
            {path}
          </code>
          {canOpen && (
            <IconButton
              icon={iconGlyph("folder-open")}
              size="sm"
              aria-label={t("session.environment.openFolder")}
              pending={feedback.state === "busy"}
              onClick={() => {
                if (runtime.connection.connectionGeneration() !== connection) return;
                void run(
                  () => revealLocalPath(messages, workspace, path),
                  t("file.revealFailed", { path }),
                );
              }}
            />
          )}
        </div>
        {!available && <div {...stylex.props(vocab.muted)}>{t("folder.row.missing")}</div>}
        {feedback.state === "error" && (
          <SystemMessage variant="error">{feedback.reason}</SystemMessage>
        )}
      </EnvironmentFact>
      <EnvironmentFact icon="server" label="Runtime">
        {endpoint ? (
          <>
            {name && <div dir="auto">{name}</div>}
            <code dir="ltr" {...stylex.props(face.mono)}>
              {endpoint}
            </code>
          </>
        ) : (
          t("settings.connection.status.unavailable")
        )}
      </EnvironmentFact>
      {checkout && (
        <>
          <EnvironmentFact icon="fork" label={t(checkoutLabel)}>
            {checkout.branch ? (
              <code dir="ltr" {...stylex.props(face.mono)}>
                {checkout.branch}
              </code>
            ) : (
              <>
                {t("session.environment.detached")}
                {checkout.head && (
                  <div>
                    <code dir="ltr" {...stylex.props(face.mono)}>
                      {checkout.head}
                    </code>
                  </div>
                )}
              </>
            )}
          </EnvironmentFact>
          {checkout.root !== path && (
            <EnvironmentFact icon="folder" label={t("session.environment.gitRoot")}>
              <code dir="ltr" {...stylex.props(face.mono)}>
                {checkout.root}
              </code>
            </EnvironmentFact>
          )}
        </>
      )}
      {checkoutStatus && (
        <EnvironmentFact icon="fork" label={t(checkoutLabel)}>
          <span role="status">{t(checkoutStatus)}</span>
        </EnvironmentFact>
      )}
    </dl>
  );
}
