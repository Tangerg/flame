import type { FlameClient } from "@flame/runtime-client";

import { create } from "zustand";
import type {
  DirectorySelection,
  DirectorySelectionUpdate,
  WorkingDirectoryAccess,
} from "@/features/navigation/application/workingDirectoryPicker";
export function createWorkingDirectoryPicker(
  chooseDirectory: () => Promise<string | null>,
  canBrowse: () => boolean,
  currentRuntimeEndpoint: () => string,
  runtimeClient: () => FlameClient,
) {
  const useWorkingDirectorySelection = create<{ selection: DirectorySelection | null }>(() => ({
    selection: null,
  }));

  function updateWorkingDirectorySelection(
    expected: DirectorySelection,
    update: DirectorySelectionUpdate | null,
  ): boolean {
    const current = useWorkingDirectorySelection.getState().selection;
    if (current?.owner !== expected.owner) return false;
    useWorkingDirectorySelection.setState({ selection: update ? { ...current, ...update } : null });
    return true;
  }

  let currentOwner: object | undefined;
  const cancel = () => {
    const selection = useWorkingDirectorySelection.getState().selection;
    if (selection?.owner === currentOwner)
      useWorkingDirectorySelection.setState({ selection: null });
    currentOwner = undefined;
  };
  const access: WorkingDirectoryAccess = {
    useSelection: () => useWorkingDirectorySelection((state) => state.selection),
    selection: () => useWorkingDirectorySelection.getState().selection,
    update: updateWorkingDirectorySelection,
    async resolve(path) {
      const workspace = await runtimeClient().workspaces.resolve({ kind: "hostPath", path });
      if (workspace.state !== "ready" || !workspace.root.hostPath)
        throw new Error("Workspace is unavailable");
      return { workspaceId: workspace.id, cwd: workspace.root.hostPath };
    },
    async browse(expectedOwner) {
      const current = useWorkingDirectorySelection.getState().selection;
      if (
        !current ||
        current.owner !== expectedOwner ||
        current.owner !== currentOwner ||
        !current.canBrowse ||
        !canBrowse()
      )
        return;
      const path = await chooseDirectory();
      if (path) updateWorkingDirectorySelection(current, { path });
    },
    open(target = { kind: "create" }) {
      const current = useWorkingDirectorySelection.getState().selection;
      if (current && current.owner === currentOwner) return;
      currentOwner = {};
      useWorkingDirectorySelection.setState({
        selection: {
          owner: currentOwner,
          endpoint: currentRuntimeEndpoint(),
          canBrowse: canBrowse(),
          path: "",
          busy: false,
          error: null,
          target,
        },
      });
    },
  };
  return {
    access,
    store: useWorkingDirectorySelection,
    cancel,
    dispose() {
      cancel();
    },
  };
}
