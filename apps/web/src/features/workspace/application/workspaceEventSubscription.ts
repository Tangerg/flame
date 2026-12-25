import {
  type WorkspaceEventLoop,
  type WorkspaceReadTarget,
} from "@/features/workspace/application/workspaceEventLoop";
import {
  followRuntime,
  type RuntimeConnectionGeneration,
  type RuntimeStream,
} from "@/features/connection/public/services";

interface WorkspaceEventSubscriptionPorts {
  stream: RuntimeStream;
  retireReadModels: () => void;
  readTargets: () => readonly WorkspaceReadTarget[];
  subscribeReadTargets: (onChange: () => void) => () => void;
  loop: WorkspaceEventLoop;
}

export function startWorkspaceEventSubscription(
  ports: WorkspaceEventSubscriptionPorts,
): () => void {
  let current: AbortController | undefined;
  const start = (generation: RuntimeConnectionGeneration | null) => {
    current?.abort();
    current = undefined;
    if (!generation) return;
    current = new AbortController();
    void ports.loop.start(current.signal, generation);
  };
  const update = () => ports.loop.retarget(ports.readTargets());
  update();
  const unsubscribeReads = ports.subscribeReadTargets(update);
  const { connectionGeneration } = ports.stream;
  const unsubscribeConnection = followRuntime(ports.stream, connectionGeneration, (generation) => {
    ports.retireReadModels();
    start(generation);
  });
  start(connectionGeneration());
  return () => {
    unsubscribeConnection();
    unsubscribeReads();
    current?.abort();
  };
}
