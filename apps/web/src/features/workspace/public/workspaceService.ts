import { service } from "dougong/contracts";
export interface WorkspaceService {
  openView(id: string): void;
  closeView(id: string): void;
}

export const WORKSPACE = service<WorkspaceService>("flame.shell.workspace");
