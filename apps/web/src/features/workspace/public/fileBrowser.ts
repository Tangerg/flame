import { createContext, type RefObject } from "react";

export const fileBrowserCompanionAttribute = "data-file-browser-companion";

export interface FileBrowserControls {
  readonly viewId: string;
  readonly disclosure?: { readonly expanded: boolean; readonly controls: string };
  readonly trigger: RefObject<HTMLButtonElement | null>;
  activate(origin: HTMLElement): void;
}

export const FileBrowserContext = createContext<FileBrowserControls | null>(null);
