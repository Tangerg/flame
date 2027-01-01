import { snapshotWithdrawn, type WorkbenchContext } from "@flame/component-sdk";

export interface ProjectChecks<T> {
  values: Map<string, T>;
  failures: Map<string, unknown>;
  stale: boolean;
}

export async function checkProjects<T>(
  projects: readonly { id: string }[],
  signal: AbortSignal,
  previous: ProjectChecks<T> | undefined,
  read: (projectId: string) => Promise<T>,
): Promise<ProjectChecks<T>> {
  const values = new Map<string, T>();
  const failures = new Map<string, unknown>();
  let stale = false;
  for (const { id } of projects) {
    signal.throwIfAborted();
    try {
      values.set(id, await read(id));
    } catch (error) {
      signal.throwIfAborted();
      failures.set(id, error);
      if (snapshotWithdrawn(error)) continue;
      const last = previous?.values.get(id);
      if (last !== undefined) {
        values.set(id, last);
        stale = true;
      }
    }
  }
  return { values, failures, stale };
}

export function readInboxBackground(
  runtime: Pick<WorkbenchContext["runtime"], "projects">,
  projects: readonly { id: string }[],
  signal: AbortSignal,
  previous?: ProjectChecks<boolean>,
) {
  return checkProjects(projects, signal, previous, async (projectId) => {
    const { policy } = await runtime.projects.background(
      { projectId, limit: 1 },
      signal,
    );
    return policy.paused;
  });
}
