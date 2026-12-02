import {
  disposeSymbol,
  isRestoredCancellation,
  createResourceAuthority,
  createHost,
  type AnyPlugin,
  type Host,
} from "dougong";
import { reportPluginError } from "@/extensions/errors";
import { logKernelRecord } from "@/extensions/hostLog";
import { publishKernel, retainPoint, retractKernel } from "@/extensions/kernel";
import { READY_HANDLER } from "@/extensions/lifecycle";
const resourceAuthority = createResourceAuthority();

function createKernel(plugins: ReadonlyArray<AnyPlugin>): Host {
  const host = createHost({
    resourceAuthority,
    name: "flame",
    log: logKernelRecord,
    onError: (error) => reportPluginError("kernel", "setup", error),
    installations: plugins.map((plugin) => ({ id: plugin.name, plugin })),
  });
  return host;
}

export async function startKernel(
  plugins: ReadonlyArray<AnyPlugin>,
  signal?: AbortSignal,
): Promise<Host> {
  const host = createKernel(plugins);
  try {
    signal?.throwIfAborted();
    await host.start(signal);
    signal?.throwIfAborted();
    publishKernel(host);
    fireReadyHandlers(host);
    return host;
  } catch (error) {
    try {
      await host.stop();
    } catch (stopError) {
      throw new AggregateError([error, stopError], "Kernel startup and rollback both failed");
    }
    if (signal && isRestoredCancellation(signal, error)) {
      throw signal.reason;
    }
    throw error;
  }
}

export async function stopKernel(host: Host): Promise<void> {
  retractKernel(host);
  await host.stop();
}

function fireReadyHandlers(host: Host): void {
  const ready = retainPoint(host, READY_HANDLER, () => {});
  try {
    for (const entry of ready.get()) {
      try {
        entry.item();
      } catch (error) {
        reportPluginError(entry.plugin, "setup", error);
      }
    }
  } finally {
    ready[disposeSymbol]();
  }
}
