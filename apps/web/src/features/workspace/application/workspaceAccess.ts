import type { WorkspaceNavigationPort } from "./navigationState";
import type { LocalWorkspace } from "./localWorkspace";
import type { WorkspaceErrorClassifier } from "./fileRead";
export interface WorkspaceAccess {
  readonly navigation: WorkspaceNavigationPort;
  readonly local: LocalWorkspace;
  readonly errors: WorkspaceErrorClassifier;
}
