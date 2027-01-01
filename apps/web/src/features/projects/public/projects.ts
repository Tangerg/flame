export {
  PROJECT_HOME_VIEW,
  type ProjectsAccess,
} from "@/features/projects/application/projectsAccess";
export {
  ProjectsProvider,
  useProjectsAccess,
} from "@/features/projects/application/projectsContext";
export {
  PROJECTS_KEY,
  useProjects,
  type ProjectSummary,
} from "@/features/projects/application/projectQueries";
export { useShownProjectHome } from "@/features/projects/application/openProjectHome";
export { useActiveSessionProject } from "@/features/projects/application/activeSessionProject";
