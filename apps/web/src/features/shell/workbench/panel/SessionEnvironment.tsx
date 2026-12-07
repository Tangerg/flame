import * as stylex from "@stylexjs/stylex";
import { useSyncExternalStore, type ReactNode } from "react";
import { useContentVisible, vocab } from "@flame/ui";
import { color, face, space, type as typeStep } from "@flame/ui/tokens.stylex";
import { useRuntimeCapability } from "@/features/connection/public/capabilities";
import { useRuntime } from "@/features/connection/public/runtime";
import { useWorkspaceCheckout } from "@/features/workspace/public/queries";
import { useT } from "@/lib/i18n/index";
import { Icon } from "@/ui/index";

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
  return (
    <dl {...stylex.props(styles.details, typeStep.uiSm)}>
      <EnvironmentFact icon="folder" label={t("session.environment.directory")}>
        <code dir="ltr" {...stylex.props(face.mono)}>
          {path}
        </code>
        {!available && <div {...stylex.props(vocab.muted)}>{t("folder.row.missing")}</div>}
      </EnvironmentFact>
      <EnvironmentFact icon="server" label="Runtime">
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
      </EnvironmentFact>
      {checkout && (
        <>
          <EnvironmentFact
            icon="fork"
            label={t(
              checkout.linked ? "session.environment.worktree" : "session.environment.branch",
            )}
          >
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
      {request && (git.isPending || git.isFetching || git.isError) && (
        <EnvironmentFact icon="fork" label={t("session.environment.branch")}>
          <span role="status">
            {t(
              git.isPending || git.isFetching
                ? "common.loading"
                : "session.environment.gitUnavailable",
            )}
          </span>
        </EnvironmentFact>
      )}
    </dl>
  );
}
