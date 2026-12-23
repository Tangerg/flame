import { type SessionFolder } from "@/features/agent/public/session";

export interface DirectoryRequest {
  readonly confirmLabel: string;
  /** Runs as the chooser leaves, so focus can move on. */
  chosen(folder: SessionFolder): void;
}

export type DirectoryError =
  { readonly kind: "browser" | "folder" } | { readonly kind: "request"; readonly cause: unknown };

export interface DirectorySelection {
  readonly request: DirectoryRequest;
  readonly endpoint: string;
  readonly canBrowse: boolean;
  readonly path: string;
  readonly busy: boolean;
  readonly error: DirectoryError | null;
}

export interface WorkingDirectoryAccess {
  /** Asks for a folder with the system's own panel, or by path when that cannot be used. */
  choose(request: DirectoryRequest): void;
  /** The choice being typed, or null while no dialog is needed. */
  useSelection(): DirectorySelection | null;
  edit(path: string): void;
  browse(): void;
  confirm(): void;
  cancel(): void;
}
