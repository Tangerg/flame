import { type RuntimeAccess } from "@/features/connection/public/runtime";
import { RUNTIME_WATCH_METHOD, type FlameClient } from "@flame/runtime-client";
import { WIRE_ENUMS } from "@flame/runtime-client/wire";
import {
  runtimeCapability,
  runtimeSupportsStreamingMethod,
  runtimeSupportsTopic,
} from "@/features/connection/public/capabilities";
import {
  type WorkspaceFileWatch,
  type WorkspaceWatchTarget,
} from "@/features/workspace/application/workspaceEventLoop";
import { type WorkspaceInvalidationEvent } from "@/features/workspace/domain/eventInvalidation";
export function canSubscribeWorkspaceEvents(runtimeAccess: RuntimeAccess): boolean {
  return runtimeSupportsStreamingMethod(runtimeAccess, RUNTIME_WATCH_METHOD);
}

export async function subscribeRuntimeWorkspaceEvents(
  runtimeAccess: RuntimeAccess,
  runtimeClient: () => FlameClient,
  signal: AbortSignal,
): Promise<AsyncIterable<WorkspaceInvalidationEvent>> {
  // The Hooks and Skills views own the authored watchers even without file paths.
  const topics = WIRE_ENUMS.RuntimeTopic.filter(
    (topic) =>
      topic !== "hooks.changed" &&
      topic !== "skills.changed" &&
      runtimeSupportsTopic(runtimeAccess, topic),
  );
  const { events } = await runtimeClient().runtimeEvents.subscribe({ topics }, signal);
  return events;
}

export async function resolveRuntimeWorkspaceWatch(
  runtimeAccess: RuntimeAccess,
  runtimeClient: () => FlameClient,
  target: WorkspaceWatchTarget,
  signal: AbortSignal,
): Promise<WorkspaceFileWatch | undefined> {
  if (
    !runtimeCapability(runtimeAccess, "fileWatch") ||
    !runtimeSupportsTopic(runtimeAccess, "files.changed")
  )
    return;
  const requested = new Map<
    string | undefined,
    { watchId: string; cwd?: string; paths: Set<string> }
  >();
  if (target.type === "workspace") {
    requested.set(target.cwd, { watchId: "active-session", cwd: target.cwd, paths: new Set() });
  }
  for (const read of target.reads ?? []) {
    const scope = requested.get(read.cwd) ?? {
      watchId: `open-reads-${requested.size}`,
      cwd: read.cwd,
      paths: new Set<string>(),
    };
    for (const path of read.paths) scope.paths.add(path);
    requested.set(read.cwd, scope);
  }
  if (!requested.size) return;

  const client = runtimeClient();
  const resolved = (
    await Promise.all(
      [...requested.values()].map(async ({ cwd, watchId, paths }) => {
        const workspace = await client.workspaces.resolve(
          cwd ? { kind: "hostPath", path: cwd } : { kind: "default" },
          signal,
        );
        if (workspace.state !== "ready" || !workspace.root.hostPath) return undefined;
        const ref = { path: workspace.root.hostPath };
        const relativePaths = [...paths].map((path) => {
          for (const root of [cwd, ref.path]) {
            if (root && path === root) return ".";
            if (root && path.startsWith(`${root}/`)) return path.slice(root.length + 1);
          }
          return path;
        });
        const scope = { watchId, workspace: ref, cwd };
        return {
          scope,
          watch: {
            watchId,
            workspace: ref,
            ...(relativePaths.length ? { paths: relativePaths } : {}),
          },
        };
      }),
    )
  ).filter((entry) => entry !== undefined);
  if (!resolved.length) return;
  const watches = resolved.map(({ watch }) => watch);
  return {
    scopes: resolved.map(({ scope }) => scope),
    async subscribe(signal) {
      const { events } = await client.runtimeEvents.subscribe(
        { topics: ["files.changed"], watches },
        signal,
      );
      return events;
    },
  };
}
