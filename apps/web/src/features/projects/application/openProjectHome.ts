import { useActiveWorkspaceViewId } from "@/features/workspace/public/navigation";
import { useProjectsAccess } from "./projectsContext";
import { useProjectHomeTarget } from "./projectHome";
import { PROJECT_HOME_VIEW } from "./projectsAccess";

export function useShownProjectHome(): string | undefined {
  const access = useProjectsAccess();
  const target = useProjectHomeTarget(access.home);
  return useActiveWorkspaceViewId() === PROJECT_HOME_VIEW ? target : undefined;
}
