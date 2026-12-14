import * as stylex from "@stylexjs/stylex";
import { type ReactNode } from "react";
import { useContentVisible, vocab, Alert, Button, Disclosure, Metadata, Tooltip } from "@flame/ui";
import { color, face, space, type as typeStep, weight } from "@flame/ui/tokens.stylex";
import { workspaceLabels } from "@flame/ui/workspace-labels";
import { useRuntimeCapability } from "@/features/connection/public/capabilities";
import { useRuntime, useRuntimeGeneration } from "@/features/connection/public/runtime";
import { RuntimeLocation } from "@/features/connection/public/runtimeLocation";
import { useNotifications } from "@/features/notifications/public/notifier";
import { useWorkspaceCheckout } from "@/features/workspace/public/queries";
import { revealLocalPath, useWorkspace } from "@/features/workspace/public/workspace";
import { useT } from "@/lib/i18n/index";
import { useAsyncFeedback } from "@/lib/useAsyncFeedback";
import { Icon, iconGlyph } from "@/ui/icons/index";

const styles = stylex.create({
  folderName: { flex: 1, minInlineSize: 0 },
  summaryLocation: { maxInlineSize: "50%", minInlineSize: 0, fontWeight: weight.regular },
  details: {
    display: "grid",
    gridTemplateColumns: "fit-content(8rem) minmax(0, 1fr)",
    alignItems: "baseline",
    gap: `${space.s2} ${space.s3}`,
    margin: 0,
    paddingBlockStart: space.s2,
  },
  label: { display: "flex", alignItems: "flex-start", gap: space.s2, color: color.muted },
  value: { margin: 0, minWidth: 0, overflowWrap: "anywhere", userSelect: "text" },
  directory: {
    display: "flex",
    alignItems: "flex-start",
    justifyContent: "space-between",
    gap: space.s1,
  },
  path: { minWidth: 0 },
  inline: {
    display: "flex",
    minWidth: 0,
    flexWrap: "wrap",
    alignItems: "start",
    color: color.muted,
    columnGap: space.s3,
    rowGap: space.s0_5,
    margin: 0,
  },
  fact: {
    display: "grid",
    gridTemplateColumns: "auto minmax(0, 1fr)",
    alignItems: "start",
    gap: space.s1,
    minWidth: 0,
  },
});

function EnvironmentFact({
  icon,
  label,
  children,
}: {
  icon: "folder" | "server" | "git-branch";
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
  const { local } = useWorkspace();
  const connection = useRuntimeGeneration();
  const onThisComputer = connection !== null && local.available();
  const canReadGit = useRuntimeCapability("git");
  const visible = useContentVisible();
  const request = canReadGit && visible && path && connection ? { path, connection } : undefined;
  const git = useWorkspaceCheckout(request);
  const checkout = request && git.isSuccess ? git.data : undefined;
  const checkoutStatus =
    request && git.isPending
      ? "common.loading"
      : request && git.isError
        ? "session.environment.gitUnavailable"
        : undefined;
  const checkoutLabel = checkout?.linked
    ? "session.environment.worktree"
    : "session.environment.branch";
  return { runtime, connection, onThisComputer, checkout, checkoutStatus, checkoutLabel } as const;
}

export function ComposerEnvironment({ path }: { path?: string }) {
  const t = useT();
  const { connection, onThisComputer, checkout, checkoutStatus, checkoutLabel } =
    useSessionEnvironment(path);
  return (
    <dl {...stylex.props(styles.inline, typeStep.uiXs)}>
      <div {...stylex.props(styles.fact)}>
        <dt title={t("connection.location.label")} {...stylex.props(vocab.firstLine)}>
          <Icon name="server" size="sm" />
          <span className="sr-only">{t("connection.location.label")}</span>
        </dt>
        <dd {...stylex.props(styles.value)}>
          <RuntimeLocation endpoint={connection?.endpoint} onThisComputer={onThisComputer} />
        </dd>
      </div>
      {(checkout || checkoutStatus) && (
        <div {...stylex.props(styles.fact)}>
          <dt title={t(checkoutLabel)} {...stylex.props(vocab.firstLine)}>
            <Icon name="git-branch" size="sm" />
            <span className={checkout?.linked ? undefined : "sr-only"}>{t(checkoutLabel)}</span>
          </dt>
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
  const { runtime, connection, onThisComputer, checkout, checkoutStatus, checkoutLabel } =
    useSessionEnvironment(available ? path : undefined);
  const workspace = useWorkspace();
  const { messages } = useNotifications();
  const canOpen = available && onThisComputer;
  const { feedback, run } = useAsyncFeedback(canOpen ? path : undefined);
  const details = (
    <dl {...stylex.props(styles.details, typeStep.uiSm)}>
      <EnvironmentFact icon="folder" label={t("session.environment.directory")}>
        <div {...stylex.props(styles.directory)}>
          <code dir="ltr" {...stylex.props(face.mono, styles.path)}>
            {path}
          </code>
          {canOpen && (
            <Tooltip>
              <Button
                aria-label={t("session.environment.openFolder")}
                onClick={() => {
                  if (runtime.connection.connectionGeneration() !== connection) return;
                  void run(
                    () => revealLocalPath(messages, workspace, path),
                    t("file.revealFailed", { path }),
                  );
                }}
                variant="ghost"
                isIconOnly
                isPending={feedback.state === "busy"}
                size="sm"
              >
                <Icon name="folder-open" size="sm" />
              </Button>
              <Tooltip.Content>{t("session.environment.openFolder")}</Tooltip.Content>
            </Tooltip>
          )}
        </div>
        {feedback.state === "error" && (
          <Alert status="danger">
            <Alert.Indicator />
            <Alert.Content>
              <Alert.Description>{feedback.reason}</Alert.Description>
            </Alert.Content>
          </Alert>
        )}
      </EnvironmentFact>
      {connection && (
        <EnvironmentFact icon="server" label={t("settings.connection.url")}>
          <code dir="ltr" {...stylex.props(face.mono)}>
            {connection.endpoint}
          </code>
        </EnvironmentFact>
      )}
      {checkout && (
        <>
          <EnvironmentFact icon="git-branch" label={t(checkoutLabel)}>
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
        <EnvironmentFact icon="git-branch" label={t(checkoutLabel)}>
          <span role="status">{t(checkoutStatus)}</span>
        </EnvironmentFact>
      )}
    </dl>
  );

  return (
    <Disclosure>
      <Disclosure.Heading>
        <Disclosure.Trigger {...stylex.props(typeStep.uiSm)}>
          <Icon name="folder" size="sm" {...stylex.props(vocab.hold)} />
          <bdi {...stylex.props(styles.folderName, vocab.truncate)}>
            {workspaceLabels([path]).get(path) ?? path}
          </bdi>
          <span {...stylex.props(styles.summaryLocation, vocab.muted, vocab.truncate)}>
            <RuntimeLocation endpoint={connection?.endpoint} onThisComputer={onThisComputer} />
          </span>
          <Disclosure.Indicator />
        </Disclosure.Trigger>
      </Disclosure.Heading>
      {!available && <Metadata>{t("folder.row.missing")}</Metadata>}
      <Disclosure.Content>{details}</Disclosure.Content>
    </Disclosure>
  );
}
