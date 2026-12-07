import * as stylex from "@stylexjs/stylex";
import { useSyncExternalStore } from "react";
import { Button, Popover, Tooltip, useContentVisible, vocab } from "@flame/ui";
import { color, face, space, type as typeStep } from "@flame/ui/tokens.stylex";
import { useRuntimeCapability } from "@/features/connection/public/capabilities";
import { useRuntime } from "@/features/connection/public/runtime";
import { useWorkspaceCheckout, useWorkspaceFolders } from "@/features/workspace/public/queries";
import { useT } from "@/lib/i18n/index";
import { basename } from "@/lib/path";
import { Icon } from "@/ui/index";

const styles = stylex.create({
  trigger: { flexShrink: 0, minWidth: 0, maxWidth: "160px", color: color.fgMuted },
  name: {
    display: { default: "block", "@container conversation (width < 740px)": "none" },
  },
  content: {
    width: "min(24rem, var(--available-width))",
    padding: space.s3,
  },
  details: {
    display: "grid",
    gridTemplateColumns: "fit-content(8rem) minmax(0, 1fr)",
    alignItems: "baseline",
    gap: `${space.s2} ${space.s3}`,
    margin: 0,
  },
  value: { margin: 0, minWidth: 0, overflowWrap: "anywhere", userSelect: "text" },
});

export function SessionEnvironment({ path, available }: { path: string; available: boolean }) {
  const t = useT();
  const { data: folders } = useWorkspaceFolders();
  const name = folders?.find((folder) => folder.id === path)?.name ?? (basename(path) || path);
  const label = t("session.environment.label");
  const triggerLabel = t("session.environment.open", { folder: name });

  return (
    <Popover.Root>
      <Tooltip label={triggerLabel} side="bottom">
        <Popover.Trigger
          render={<Button size="sm" aria-label={triggerLabel} styles={styles.trigger} />}
        >
          <Icon name="folder" size="sm" {...stylex.props(vocab.hold)} />
          <span dir="auto" {...stylex.props(vocab.truncate, styles.name)}>
            {name}
          </span>
        </Popover.Trigger>
      </Tooltip>
      <Popover.Content
        aria-label={label}
        side="bottom"
        align="end"
        sideOffset={4}
        className={stylex.props(styles.content).className}
      >
        <EnvironmentDetails path={path} available={available} />
      </Popover.Content>
    </Popover.Root>
  );
}

export function EnvironmentDetails({ path, available }: { path: string; available: boolean }) {
  const t = useT();
  const runtime = useRuntime();
  const connection = useSyncExternalStore(
    runtime.connection.subscribeConnection,
    runtime.connection.connectionGeneration,
  );
  const endpoint = connection?.endpoint;
  const profile = runtime.endpoint.trustedRuntime();
  const canReadGit = useRuntimeCapability("git");
  const visible = useContentVisible();
  const request = canReadGit && visible && available && connection ? { path, connection } : undefined;
  const git = useWorkspaceCheckout(request);
  const checkout = request && git.isSuccess && !git.isFetching ? git.data : undefined;
  const valueStyle = stylex.props(styles.value);
  const labelStyle = stylex.props(vocab.muted);

  return (
    <dl {...stylex.props(styles.details, typeStep.uiSm)}>
      <dt {...labelStyle}>{t("session.environment.directory")}</dt>
      <dd {...valueStyle}>
        <code dir="ltr" {...stylex.props(face.mono)}>
          {path}
        </code>
        {!available && <div {...labelStyle}>{t("folder.row.missing")}</div>}
      </dd>
      <dt {...labelStyle}>Runtime</dt>
      <dd {...valueStyle}>
        {endpoint ? (
          <>
            {profile?.endpoint === endpoint && <div dir="auto">{profile.name}</div>}
            <code dir="ltr" {...stylex.props(face.mono)}>
              {endpoint}
            </code>
          </>
        ) : (
          t("settings.connection.status.unavailable")
        )}
      </dd>
      {checkout && (
        <>
          <dt {...labelStyle}>
            {t(checkout.linked ? "session.environment.worktree" : "session.environment.branch")}
          </dt>
          <dd {...valueStyle}>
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
          </dd>
          {checkout.root !== path && (
            <>
              <dt {...labelStyle}>{t("session.environment.gitRoot")}</dt>
              <dd {...valueStyle}>
                <code dir="ltr" {...stylex.props(face.mono)}>
                  {checkout.root}
                </code>
              </dd>
            </>
          )}
        </>
      )}
      {request && (git.isPending || git.isFetching || git.isError) && (
        <>
          <dt {...labelStyle}>{t("session.environment.branch")}</dt>
          <dd {...valueStyle} role="status">
            {t(
              git.isPending || git.isFetching
                ? "common.loading"
                : "session.environment.gitUnavailable",
            )}
          </dd>
        </>
      )}
    </dl>
  );
}
