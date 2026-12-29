import type { ProjectCommands } from "./projectCommands";
import type { ProjectHomeTarget } from "./projectHome";

export interface ProjectsAccess {
  readonly commands: ProjectCommands;
  readonly home: ProjectHomeTarget;
  openHome(projectId: string): void;
}

export const PROJECT_HOME_VIEW = "project";
