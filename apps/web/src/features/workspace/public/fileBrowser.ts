import { createContext, type RefObject } from "react";
import type { WorkspaceFolderVisit } from "@/features/workspace/application/navigationState";
export type { WorkspaceFolderVisit };

export const fileBrowserCompanionAttribute = "data-file-browser-companion";

export const WorkspaceFolderContext = createContext<WorkspaceFolderVisit | null>(null);
export const FileReaderViewContext = createContext<{ viewId: string; headerTitle?: string }>({
  viewId: "file",
});

export interface FileBrowserControls {
  readonly viewId: string;
  readonly disclosure?: { readonly expanded: boolean; readonly controls: string };
  readonly trigger: RefObject<HTMLButtonElement | null>;
  activate(origin: HTMLElement): void;
}

export const FileBrowserContext = createContext<FileBrowserControls | null>(null);
