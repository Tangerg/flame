import { type ClientHost } from "@/platform/host";
import { type LocalWorkspace } from "@/features/workspace/application/localWorkspace";
function absoluteWorkspacePath(cwd: string, path: string): string {
  return path.startsWith("/") ? path : `${cwd.replace(/\/+$/, "")}/${path}`;
}

export function createLocalWorkspaceActions(
  host: Pick<ClientHost, "openPath" | "revealPath" | "openTerminal" | "openBrowserPreview">,
  canAccessLocalWorkspace: () => boolean,
): LocalWorkspace {
  const openBrowserPreview = host.openBrowserPreview;
  const openTerminal = host.openTerminal?.bind(host);
  return {
    available: canAccessLocalWorkspace,
    open(cwd, path) {
      if (!canAccessLocalWorkspace()) return Promise.resolve(false);
      return host.openPath(absoluteWorkspacePath(cwd, path));
    },
    reveal(cwd, path) {
      if (!canAccessLocalWorkspace()) return Promise.resolve(false);
      return host.revealPath(path === undefined ? cwd : absoluteWorkspacePath(cwd, path));
    },
    openBrowserPreview: openBrowserPreview
      ? async (...args) => {
          if (!canAccessLocalWorkspace())
            throw new Error("The current workspace is no longer local.");
          return openBrowserPreview(...args);
        }
      : undefined,
    openTerminal: openTerminal
      ? async (cwd) => {
          if (!canAccessLocalWorkspace())
            throw new Error("The current workspace is no longer local.");
          await openTerminal(cwd);
        }
      : undefined,
  };
}
