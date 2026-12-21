import { createRuntimeCatalogQuery } from "@/features/connection/public/catalogQuery";
import { replaceCachedRead } from "@/lib/queryClient";

export interface ProjectSummary {
  id: string;
  name: string;
  instructions: string;
  archived: boolean;
  version: string;
  time: string;
}

export const PROJECTS_KEY = "projects";

export const useProjects = createRuntimeCatalogQuery<ProjectSummary[]>(PROJECTS_KEY);

export function invalidateProjects(): Promise<void> {
  return replaceCachedRead({ queryKey: [PROJECTS_KEY] });
}
