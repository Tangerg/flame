import { distinctPathSuffixes } from "@flame/ui/distinct-names";
import {
  useActivePlace,
  useActiveSessionId,
  type SessionFolder,
  type SessionPlace,
} from "@/features/agent/public/session";
import { useWorkspaceFolders, worktreeLabels } from "@/features/workspace/public/queries";
import { useT } from "@/lib/i18n/index";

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
export function useFolderName(
  workspaceId?: string,
  path?: string,
  kind?: SessionFolder["kind"],
): string | undefined {
  const t = useT();
  const { data: folders } = useWorkspaceFolders();
  if (!path) return undefined;
  const known = folders?.find((folder) => folder.id === workspaceId && folder.path === path);
  if (known) return known.name;
  const name = distinctPathSuffixes([path]).get(path) ?? path;
  return kind === "task" ? worktreeLabels([name], t).get(name) : name;
}
