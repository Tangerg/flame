export interface DirectorySelection {
  readonly owner: object;
  readonly endpoint: string;
  readonly canBrowse: boolean;
  readonly path: string;
  readonly busy: boolean;
  readonly error: { kind: "path" | "request"; message: string } | null;
  // The Project the created Session joins, captured when the picker opened.
  readonly projectId?: string;
}
export type DirectorySelectionUpdate = Partial<Pick<DirectorySelection, "path" | "busy" | "error">>;

export interface WorkingDirectoryAccess {
  open(projectId?: string): void;
  browse(expectedOwner: object): Promise<void>;
  useSelection(): DirectorySelection | null;
  selection(): DirectorySelection | null;
  update(expected: DirectorySelection, update: DirectorySelectionUpdate | null): boolean;
}
