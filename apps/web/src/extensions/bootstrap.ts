import {
  disposeSymbol,
  isRestoredCancellation,
  createHost,
  type AnyPlugin,
  type CancellationSignal,
  type Host,
} from "dougong";
import { reportPluginError } from "@/extensions/errors";
import { logKernelRecord } from "@/extensions/hostLog";
import { publishKernel, retainPoint, retractKernel } from "@/extensions/kernel";
import { READY_HANDLER } from "@/extensions/lifecycle";
export async function startKernel(
  plugins: ReadonlyArray<AnyPlugin>,
  signal?: CancellationSignal,
): Promise<Host> {
  const host = createHost({
    name: "flame",
    log: logKernelRecord,
    onError: (error) => reportPluginError("kernel", "setup", error),
  });
  try {
    signal?.throwIfAborted();
    const change = host.change();
    for (const plugin of plugins) change.install(plugin.name, { plugin });
    await host.apply(await host.plan(change, signal), signal);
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
    for (const row of ready.get()) {
      try {
        row.value();
      } catch (error) {
        reportPluginError(row.entry.installation, "setup", error);
      }
    }
  } finally {
    ready[disposeSymbol]();
  }
}
