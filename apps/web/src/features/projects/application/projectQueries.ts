import { createDataQuery } from "@/extensions/dataQuery";

export interface ProjectSummary {
  id: string;
  name: string;
  instructions: string;
  archived: boolean;
  version: string;
  time: string;
}

export const PROJECTS_KEY = "projects";

export const useProjects = createDataQuery<ProjectSummary[]>(PROJECTS_KEY);
