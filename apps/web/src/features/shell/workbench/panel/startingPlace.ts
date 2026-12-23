import { workspaceLabels } from "@flame/ui/workspace-labels";
import {
  useActivePlace,
  useActiveSessionId,
  type SessionFolder,
  type SessionPlace,
} from "@/features/agent/public/session";
import { useWorkspaceFolders } from "@/features/workspace/public/queries";

export interface StartingPlace extends SessionPlace {
  /** A Session was given its place when it was created. A draft can still choose. */
  readonly fixed: boolean;
}

/** Where the empty page will work. Undefined while it is still being read. */
export function useStartingPlace(): StartingPlace | undefined {
  const fixed = useActiveSessionId() !== "";
  const place = useActivePlace();
  return place && { ...place, fixed };
}

/** The shortest name that tells the folder apart from the other known ones. */
export function useFolderName(folder: SessionFolder | undefined): string | undefined {
  const { data: folders } = useWorkspaceFolders();
  if (!folder) return undefined;
  const { workspaceId, path } = folder;
  return (
    folders?.find(({ id }) => id === workspaceId)?.name ?? workspaceLabels([path]).get(path) ?? path
  );
}
