import { useComposer } from "@/features/composer/public/composer";
import { useRuntime } from "@/features/connection/public/runtime";
import { RuntimeLocation } from "@/features/connection/public/runtimeLocation";
import { useWorkingDirectory } from "@/features/navigation/public/workingDirectory";
import { useProjects } from "@/features/projects/public/projects";
import * as stylex from "@stylexjs/stylex";
import { ScrollRegion } from "@flame/ui";
import { isErrorType } from "@flame/runtime-client";
import { type } from "@flame/ui/tokens.stylex";

import { useT } from "@/lib/i18n/index";
import { describeRpcError } from "@/lib/rpcErrors";
import { InputDialog } from "@/ui/index";
import { useCreateSession, useRelocateSession } from "@/features/agent/public/session";
import { focusComposer } from "@/features/composer/public/focus";
import { runtimeCommandsAvailable } from "@/features/connection/public/serviceStatus";
import { useWorkspace } from "@/features/workspace/public/workspace";

const styles = stylex.create({
  context: {
    display: "block",
    maxHeight: "3lh",
    paddingBlock: 0,
    overflowWrap: "anywhere",
    textWrap: "wrap",
    userSelect: "text",
  },
});

export function WorkingDirectoryDialog() {
  const composerAccess = useComposer();
  const runtimeAccess = useRuntime();
  const directoryAccess = useWorkingDirectory();
  const { navigation } = useWorkspace();

  const t = useT();
  const create = useCreateSession();
  const relocate = useRelocateSession();
  const projects = useProjects();
  const selection = directoryAccess.useSelection();
  if (!selection) return null;
  const { target } = selection;
  const inspecting = target.kind === "inspect";
  const project = projects.data?.find(({ id }) => id === target.projectId);
  const projectName =
    target.projectId &&
    (project?.name ?? t(projects.isPending ? "common.loading" : "projects.unknown"));
  const browse = async () => {
    const current = directoryAccess.selection();
    if (current?.owner !== selection.owner || current.busy) return;
    directoryAccess.update(selection, { busy: true, error: null });
    try {
      await directoryAccess.browse(selection.owner);
    } catch (error) {
      const title = t("session.error.chooseWorkingDirectory");
      const detail = error instanceof Error ? error.message : "";
      directoryAccess.update(selection, {
        error: { kind: "request", message: detail ? `${title}\n${detail}` : title },
      });
    } finally {
      directoryAccess.update(selection, { busy: false });
    }
  };
  const submit = async () => {
    const current = directoryAccess.selection();
    if (
      !runtimeCommandsAvailable(runtimeAccess) ||
      current?.owner !== selection.owner ||
      current.busy
    )
      return;
    directoryAccess.update(selection, { busy: true, error: null });
    try {
      if (target.kind === "send") {
        const { workspaceId } = await directoryAccess.resolve(current.path);
        if (directoryAccess.selection()?.owner !== selection.owner) return;
        if (current.endpoint !== runtimeAccess.endpoint.currentRuntimeEndpoint()) {
          directoryAccess.update(selection, null);
          return;
        }
        await target.submit(workspaceId);
        if (directoryAccess.update(selection, null)) focusComposer(composerAccess);
        return;
      }
      if (target.kind === "inspect") {
        const location = await directoryAccess.resolve(current.path);
        if (directoryAccess.selection()?.owner !== selection.owner) return;
        if (
          current.endpoint === runtimeAccess.endpoint.currentRuntimeEndpoint() &&
          navigation.openFolder(target.browserId, location, target.projectId, target.origin)
        ) {
          directoryAccess.update(selection, null);
        } else {
          directoryAccess.update(selection, {
            busy: false,
            error: { kind: "request", message: t("workspace.view.unavailable.title") },
          });
        }
        return;
      }
      const completed =
        target.kind === "relocate"
          ? await relocate(target.sessionId, target.version, { cwd: current.path }, "caller")
          : await create({
              cwd: current.path,
              projectId: target.projectId,
              beforeSelect: composerAccess.captureUnassignedDraftAdoption(),
              failureTarget: "caller",
            });
      // Unconfirmed requests can be recovered from the notification after the picker closes.
      if (directoryAccess.update(selection, null) && completed) focusComposer(composerAccess);
    } catch (error) {
      directoryAccess.update(selection, {
        busy: false,
        error: {
          kind: isErrorType(error, "workspace_unavailable") ? "path" : "request",
          message:
            describeRpcError(error) ??
            t(
              inspecting
                ? "workspace.view.unavailable.title"
                : target.kind === "relocate"
                  ? "session.error.relocate"
                  : "session.error.create",
            ),
        },
      });
    }
  };
  return (
    <InputDialog
      title={t("session.directory.title")}
      description={
        <ScrollRegion
          as="span"
          label={t("session.environment.label")}
          styles={[styles.context, type.uiSm]}
        >
          {projectName && <bdi>{projectName}</bdi>}
          {projectName && " · "}
          <RuntimeLocation endpoint={selection.endpoint} onThisComputer={selection.canBrowse} />
        </ScrollRegion>
      }
      label={t("session.directory.path")}
      kind="path"
      value={selection.path}
      busy={selection.busy}
      dismissible={!selection.busy}
      finalFocus={
        inspecting
          ? () => (navigation.activeViewId() === target.browserId ? false : target.origin)
          : undefined
      }
      error={selection.error?.kind === "request" ? selection.error.message : undefined}
      fieldError={selection.error?.kind === "path" ? selection.error.message : undefined}
      onChange={(path) => directoryAccess.update(selection, { path, error: null })}
      onConfirm={() => void submit()}
      onClose={() => directoryAccess.update(selection, null)}
      confirmLabel={t(
        inspecting
          ? "projects.home.browseFiles"
          : target.kind === "relocate"
            ? "session.directory.use"
            : target.kind === "send"
              ? "composer.action.send"
              : "session.directory.create",
      )}
      cancelLabel={t("common.cancel")}
      browse={
        selection.canBrowse
          ? { label: t("session.directory.browse"), run: () => void browse() }
          : undefined
      }
    />
  );
}
