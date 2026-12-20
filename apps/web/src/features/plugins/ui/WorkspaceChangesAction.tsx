import { useLayoutEffect, useMemo, useRef } from "react";
import type { WorkspaceChangesActionInput } from "@flame/component-sdk";
import { PanelSection, RecordGroup } from "@flame/ui";
import { useWorkspaceFileChanges } from "@/features/workspace/public/queries";
import { useWorkspace } from "@/features/workspace/public/workspace";
import { useActiveSessionWorkspace, resolvedWorkspaceId } from "@/features/agent/public/session";
import { openWorkspaceViewAtPath } from "@/features/workspace/public/navigation";
import { useT } from "@/lib/i18n/index";
import { InstalledComponent } from "./InstalledComponent";
import type { ComponentProps } from "react";

export function WorkspaceChangesAction({
  targetView,
  ...props
}: Omit<ComponentProps<typeof InstalledComponent>, "scope" | "placement"> & {
  targetView: string;
}) {
  const t = useT();
  const workspace = useWorkspace();
  const workspaceId = resolvedWorkspaceId(useActiveSessionWorkspace());
  const changes = useWorkspaceFileChanges(workspaceId);
  const target = useMemo(() => ({ workspaceId, targetView }), [workspaceId, targetView]);
  const active = useRef<typeof target | null>(null);
  useLayoutEffect(() => {
    active.current = target;
    return () => {
      active.current = null;
    };
  }, [target]);
  const input = useMemo<WorkspaceChangesActionInput>(
    () => ({
      changes: changes ?? [],
      openView(origin) {
        props.resources.throwIfAborted();
        props.lifetime.lifetime.signal.throwIfAborted();
        if (active.current !== target) return;
        openWorkspaceViewAtPath(workspace, targetView, "", origin);
      },
    }),
    [changes, target, props.lifetime, props.resources, targetView, workspace],
  );
  if (!workspaceId || !changes?.length) return null;
  return (
    <PanelSection title={t("taskOverview.changes")}>
      <RecordGroup variant="list">
        <InstalledComponent
          {...props}
          scope="workspace"
          placement="workspaceChangesAction"
          input={input}
        />
      </RecordGroup>
    </PanelSection>
  );
}
