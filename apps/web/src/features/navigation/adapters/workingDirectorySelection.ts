import { isErrorType, type FlameClient } from "@flame/runtime-client";
import { create } from "zustand";
import type { SessionFolder } from "@/features/agent/public/session";
import type {
  DirectoryError,
  DirectorySelection,
  WorkingDirectoryAccess,
} from "@/features/navigation/application/workingDirectoryPicker";

export function createWorkingDirectoryPicker(
  chooseDirectory: () => Promise<string | null>,
  canBrowse: () => boolean,
  currentRuntimeEndpoint: () => string,
  runtimeClient: () => FlameClient,
) {
  // The dialog follows the choice only once the system panel alone cannot settle it.
  const useDialog = create<{ selection: DirectorySelection | null }>(() => ({ selection: null }));
  let current: DirectorySelection | null = null;

  function publish(next: DirectorySelection): DirectorySelection {
    current = next;
    useDialog.setState({ selection: next });
    return next;
  }
  function cancel(): void {
    current = null;
    useDialog.setState({ selection: null });
  }

  async function resolve(
    path: string,
  ): Promise<{ folder: SessionFolder } | { error: DirectoryError }> {
    try {
      const { id, kind, state, root } = await runtimeClient().workspaces.resolve({
        kind: "hostPath",
        path,
      });
      return state === "ready" && root.hostPath
        ? { folder: { workspaceId: id, path: root.hostPath, kind } }
        : { error: { kind: "folder" } };
    } catch (cause) {
      return isErrorType(cause, "workspace_unavailable")
        ? { error: { kind: "folder" } }
        : { error: { kind: "request", cause } };
    }
  }

  async function settle(choice: DirectorySelection, path: string): Promise<void> {
    const resolved = await resolve(path);
    if (current !== choice) return;
    if ("error" in resolved) {
      publish({ ...choice, path, busy: false, error: resolved.error });
      return;
    }
    cancel();
    if (choice.endpoint === currentRuntimeEndpoint()) choice.request.chosen(resolved.folder);
  }

  async function browse(choice: DirectorySelection): Promise<void> {
    let path: string | null;
    try {
      path = await chooseDirectory();
    } catch (error) {
      console.error("[desktop] folder panel failed:", error);
      if (current === choice) publish({ ...choice, busy: false, error: { kind: "browser" } });
      return;
    }
    if (current !== choice) return;
    if (path) {
      await settle(choice, path);
    } else if (useDialog.getState().selection) {
      publish({ ...choice, busy: false });
    } else {
      cancel();
    }
  }

  const access: WorkingDirectoryAccess = {
    useSelection: () => useDialog((state) => state.selection),
    choose(request) {
      if (current) return;
      const browsing = canBrowse();
      const choice: DirectorySelection = {
        request,
        endpoint: currentRuntimeEndpoint(),
        canBrowse: browsing,
        path: "",
        busy: false,
        error: null,
      };
      if (!browsing) {
        publish(choice);
        return;
      }
      current = choice;
      void browse(choice);
    },
    edit(path) {
      if (current && !current.busy) publish({ ...current, path, error: null });
    },
    browse() {
      if (current?.canBrowse && !current.busy) {
        void browse(publish({ ...current, busy: true, error: null }));
      }
    },
    confirm() {
      if (current?.path.trim() && !current.busy) {
        void settle(publish({ ...current, busy: true, error: null }), current.path);
      }
    },
    cancel,
  };
  return { access, cancel };
}
