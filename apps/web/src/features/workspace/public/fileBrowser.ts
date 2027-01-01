import { createContext, type RefObject } from "react";
import type { WorkspaceFolderVisit } from "@/features/workspace/application/navigationState";
export type { WorkspaceFolderVisit };

const COMPANION = "data-file-browser-companion";

/** Marks the file tree that stands beside the file it opens. */
export const fileBrowserCompanion = { [COMPANION]: "" };

export function isInFileBrowserCompanion(element: Element): boolean {
  return element.closest(`[${COMPANION}]`) !== null;
}

export const WorkspaceFolderContext = createContext<WorkspaceFolderVisit | null>(null);
/** The view a file reader is shown in. */
export const FileReaderViewContext = createContext("file");

export interface FileBrowserControls {
  readonly viewId: string;
  readonly disclosure?: { readonly expanded: boolean; readonly controls: string };
  readonly trigger: RefObject<HTMLButtonElement | null>;
  activate(origin: HTMLElement): void;
}

export const FileBrowserContext = createContext<FileBrowserControls | null>(null);
