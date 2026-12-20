import {
  type WorkspaceEventLoop,
  type WorkspaceReadTarget,
} from "@/features/workspace/application/workspaceEventLoop";
import { type RuntimeConnectionGeneration } from "@/features/connection/public/services";
interface WorkspaceEventSubscriptionPorts {
  canSubscribe: () => boolean;
  connectionGeneration: () => RuntimeConnectionGeneration | null;
  subscribeConnection: (onChange: () => void) => () => void;
  retireReadModels: () => void;
  readTargets: () => readonly WorkspaceReadTarget[];
  subscribeReadTargets: (onChange: () => void) => () => void;
  loop: WorkspaceEventLoop;
}

class RuntimeEventLoopOwner {
  #observedConnection = false;
  #connectionGeneration: RuntimeConnectionGeneration | null = null;
  #abort: AbortController | null = null;

  constructor(
    private readonly loop: WorkspaceEventLoop,
    private readonly retireReadModels: () => void,
  ) {}

  reconcile(connectionGeneration: RuntimeConnectionGeneration | null, canSubscribe: boolean): void {
    const generationChanged =
      this.#observedConnection && this.#connectionGeneration !== connectionGeneration;
    const shouldStream = connectionGeneration !== null && canSubscribe;
    if (this.#observedConnection && !generationChanged && (this.#abort !== null) === shouldStream)
      return;

    if (generationChanged) this.retireReadModels();
    this.#abort?.abort();
    this.#abort = null;
    this.#observedConnection = true;
    this.#connectionGeneration = connectionGeneration;
    if (!shouldStream) return;

    const abort = new AbortController();
    this.#abort = abort;
    void this.loop.start(abort.signal, connectionGeneration);
  }

  dispose(): void {
    this.#abort?.abort();
    this.#abort = null;
  }
}

export function startWorkspaceEventSubscription(
  ports: WorkspaceEventSubscriptionPorts,
): () => void {
  const eventLoop = new RuntimeEventLoopOwner(ports.loop, ports.retireReadModels);
  const reconcileConnection = () =>
    eventLoop.reconcile(ports.connectionGeneration(), ports.canSubscribe());
  const update = () => ports.loop.retarget(ports.readTargets());
  update();
  const unsubscribeReads = ports.subscribeReadTargets(update);
  const unsubscribeConnection = ports.subscribeConnection(reconcileConnection);
  reconcileConnection();
  return () => {
    unsubscribeConnection();
    unsubscribeReads();
    eventLoop.dispose();
  };
}
