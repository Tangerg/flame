import { isLoopbackEndpoint } from "@flame/runtime-client";
import { Button, CopyButton, GlanceRow, SkeletonList, Tooltip, useContentVisible } from "@flame/ui";
import { workspaceLabels } from "@flame/ui/workspace-labels";
import { useExtensionPoint } from "@/extensions/selectors/extensions";
import type { AgentSessionSummary } from "@/features/agent/public/session";
import { useCommandAction } from "@/features/command/public/commandAction";
import { useRuntimeCapability } from "@/features/connection/public/capabilities";
import { useRuntimeProcess } from "@/features/connection/public/runtime";
import { RuntimeLocation } from "@/features/connection/public/runtimeLocation";
import { openWorkspaceViewInDock } from "@/features/workspace/public/navigation";
import { useWorkspaceCheckout } from "@/features/workspace/public/queries";
import { isFileBrowser, WORKSPACE_VIEW } from "@/features/workspace/public/views";
import { useWorkspace } from "@/features/workspace/public/workspace";
import { useT } from "@/lib/i18n/index";
import { Icon, iconGlyph } from "@/ui/icons/index";

export function useSessionEnvironment(workspaceId?: string) {
  const { local } = useWorkspace();
  const process = useRuntimeProcess();
  const onThisComputer = process !== null && local.available();
  const elsewhere =
    process && !onThisComputer && !isLoopbackEndpoint(process.endpoint) ? process : undefined;
  const canReadGit = useRuntimeCapability("git");
  const visible = useContentVisible();
  const request = canReadGit && visible && workspaceId ? { workspaceId } : undefined;
  const git = useWorkspaceCheckout(request);
  const checkout = request && git.isSuccess ? git.data : undefined;
  const checkoutState = !request
    ? undefined
    : git.isPending
      ? "reading"
      : git.isError
        ? "failed"
        : undefined;
  const checkoutLabel = checkout?.linked
    ? "session.environment.worktree"
    : "session.environment.branch";
  return { onThisComputer, elsewhere, checkout, checkoutState, checkoutLabel } as const;
}

/** The folder a session works in, and the branch that is checked out there. */
export function EnvironmentRows({
  folder: { id, path, availability },
}: {
  folder: AgentSessionSummary["workspace"];
}) {
  const t = useT();
  const workspace = useWorkspace();
  const available = availability === "available";
  const { onThisComputer, elsewhere, checkout, checkoutState, checkoutLabel } =
    useSessionEnvironment(available ? id : undefined);
  const browser = useExtensionPoint(WORKSPACE_VIEW).find(isFileBrowser);
  const { busy, run } = useCommandAction({
    fallback: t("file.revealFailed", { path: path ?? "" }),
  });
  if (!path) return null;
  const branch = checkout?.branch ?? checkout?.head;
  const revealLabel = t("file.reveal");
  return (
    <>
      <GlanceRow
        icon={iconGlyph("folder")}
        tone={available ? undefined : "warning"}
        label={<bdi>{workspaceLabels([path]).get(path) ?? path}</bdi>}
        title={path}
        meta={
          !available
            ? t("folder.row.missing")
            : elsewhere && <RuntimeLocation endpoint={elsewhere.endpoint} onThisComputer={false} />
        }
        actions={
          available &&
          onThisComputer && (
            <Tooltip>
              <Button
                aria-label={revealLabel}
                onClick={() =>
                  run(async () => {
                    if (!(await workspace.local.reveal(path))) throw new Error("no file manager");
                  })
                }
                variant="ghost"
                isIconOnly
                isPending={busy}
                size="sm"
              >
                <Icon name="folder-open" />
              </Button>
              <Tooltip.Content>{revealLabel}</Tooltip.Content>
            </Tooltip>
          )
        }
        onPress={
          available && browser
            ? (origin) => openWorkspaceViewInDock(workspace, browser.id, origin)
            : undefined
        }
      />
      {checkoutState === "reading" && (
        <SkeletonList variant="compact" count={1} label={t("common.loading")} />
      )}
      {checkoutState === "failed" && (
        <GlanceRow
          icon={iconGlyph("git-branch")}
          tone="warning"
          label={t("session.environment.gitUnavailable")}
        />
      )}
      {branch && (
        <GlanceRow
          icon={iconGlyph("git-branch")}
          label={
            <>
              <span className="sr-only">{t(checkoutLabel)} </span>
              <bdi dir="ltr">{checkout?.branch ?? branch.slice(0, 7)}</bdi>
            </>
          }
          title={branch}
          meta={checkout?.branch ? undefined : t("session.environment.detached")}
          actions={
            <CopyButton
              material={branch}
              label={t("common.copy")}
              copiedLabel={t("common.copied")}
            />
          }
        />
      )}
    </>
  );
}
