type DirectoryTarget =
  | { kind: "create"; projectId?: string }
  | { kind: "send"; projectId?: never; submit(workspaceId: string): Promise<void> }
  | { kind: "inspect"; projectId: string; browserId: string; origin: HTMLElement }
  | { kind: "relocate"; projectId?: string; sessionId: string; version: string };

export interface DirectorySelection {
  readonly owner: object;
  readonly endpoint: string;
  readonly canBrowse: boolean;
  readonly path: string;
  readonly busy: boolean;
  readonly error: { kind: "path" | "request"; message: string } | null;
  readonly target: DirectoryTarget;
}
export type DirectorySelectionUpdate = Partial<Pick<DirectorySelection, "path" | "busy" | "error">>;

export interface WorkingDirectoryAccess {
  open(target?: DirectoryTarget): void;
  resolve(path: string): Promise<{ workspaceId: string; cwd: string }>;
  browse(expectedOwner: object): Promise<void>;
  useSelection(): DirectorySelection | null;
  selection(): DirectorySelection | null;
  update(expected: DirectorySelection, update: DirectorySelectionUpdate | null): boolean;
}
