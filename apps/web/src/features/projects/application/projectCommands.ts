import { type ProjectSummary } from "@/features/projects/application/projectQueries";

export interface ProjectPatch {
  name?: string;
  instructions?: string;
  archived?: boolean;
}

export type ProjectCommandTarget = Pick<ProjectSummary, "id" | "revision">;

export type ProjectCreationResult =
  | { kind: "created"; id: string }
  | { kind: "unconfirmed"; retry(): Promise<ProjectCreationResult> };

export interface ProjectCommands {
  create(name: string): Promise<ProjectCreationResult>;
  update(project: ProjectCommandTarget, patch: ProjectPatch): Promise<void>;
}
