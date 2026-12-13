import type { OpenBrowserPreview } from "@flame/component-sdk";

export interface LocalWorkspace {
  openBrowserPreview?: OpenBrowserPreview;
  available(): boolean;
  open(cwd: string, path: string): Promise<boolean>;
  reveal(cwd: string, path?: string): Promise<boolean>;
  openTerminal?(cwd: string): Promise<void>;
}
