import { lookupExtensionByKey } from "@/extensions/selectors/extensions";
import type { WorkspaceFolderVisit } from "@/features/workspace/application/navigationState";
import { isFileBrowser, WORKSPACE_VIEW } from "@/features/workspace/public/views";
import type { AppLocation } from "@/lib/navigation";

const FOLDER_VISIT_PREFIX = "workspace-folder:";

export const newFolderVisitId = () => FOLDER_VISIT_PREFIX + crypto.randomUUID();

export function folderVisitId(target: string | null): string | undefined {
  return target?.startsWith(FOLDER_VISIT_PREFIX) ? target : undefined;
}

export function shownFolderVisit(
  { view, target }: Pick<AppLocation, "view" | "target">,
  current: WorkspaceFolderVisit | undefined,
): WorkspaceFolderVisit | "expired" | null {
  if (
    view === null ||
    !folderVisitId(target) ||
    (view !== "file" &&
      view !== current?.browserId &&
      !isFileBrowser(lookupExtensionByKey(WORKSPACE_VIEW, view)))
  ) {
    return null;
  }
  return current?.id === target ? current : "expired";
}

/** The Dock's own tab in the main pane. The Dock keeps its tabs and only takes more room. */
export function dockFills({ view, dock, target }: AppLocation): boolean {
  return view !== null && view === dock && folderVisitId(target) === undefined;
}

export function shownTarget(id: string, location: AppLocation) {
  return (location.view ?? location.dock) === id ? location.target : null;
}
