import { useMemo, useSyncExternalStore, type ComponentProps } from "react";
import type { SessionSummaryInput } from "@flame/component-sdk";
import { useContentVisible } from "@flame/ui";
import {
  resolvedWorkspaceId,
  useActiveSessionId,
  useActiveSessionWorkspace,
} from "@/features/agent/public/session";
import { useRuntimeCapability } from "@/features/connection/public/capabilities";
import { useRuntime } from "@/features/connection/public/runtime";
import { useWorkspaceCheckout } from "@/features/workspace/public/queries";
import { InstalledComponent } from "./InstalledComponent";

export function SessionSummaryContribution(
  props: Omit<ComponentProps<typeof InstalledComponent>, "scope">,
) {
  const sessionId = useActiveSessionId();
  const workspaceId = resolvedWorkspaceId(useActiveSessionWorkspace());
  const visible = useContentVisible();
  const runtime = useRuntime();
  const connection = useSyncExternalStore(
    runtime.connection.subscribeConnection,
    runtime.connection.connectionGeneration,
  );
  const gitAvailable = useRuntimeCapability("git");
  const request =
    sessionId && workspaceId && visible && connection && gitAvailable
      ? { workspaceId, connection }
      : undefined;
  const query = useWorkspaceCheckout(request);
  const checkout = request && query.isSuccess && !query.isFetching ? query.data : undefined;
  const input = useMemo<SessionSummaryInput>(
    () => Object.freeze({ checkout: checkout ? Object.freeze({ ...checkout }) : undefined }),
    [checkout],
  );
  if (!sessionId || !visible) return null;
  return <InstalledComponent {...props} scope="client" input={input} fallback={false} />;
}
