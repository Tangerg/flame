import { createHost, install, type AnyPlugin, type Host } from "dougong";
import { reportPluginError } from "@/extensions/errors";
import { logKernelRecord } from "@/extensions/hostLog";
import { contributionsTo, publishKernel, retractKernel } from "@/extensions/kernel";
import { READY_HANDLER } from "@/extensions/lifecycle";
export async function startKernel(
  plugins: ReadonlyArray<AnyPlugin>,
  signal?: AbortSignal,
): Promise<Host> {
  const host = createHost({
    name: "flame",
    log: logKernelRecord,
    onError: ({ installation, error }) => reportPluginError(installation, "setup", error),
  });
  try {
    const installations = plugins.map((plugin) => install(plugin.name, { plugin }));
    await host.apply(await host.plan(installations, signal), signal);
    await host.start(signal);
    signal?.throwIfAborted();
    publishKernel(host);
    fireReadyHandlers();
    return host;
  } catch (error) {
    try {
      await host.stop();
    } catch (stopError) {
      throw new AggregateError([error, stopError], "Kernel startup and rollback both failed");
    }
    throw error;
  }
}

export async function stopKernel(host: Host): Promise<void> {
  retractKernel(host);
  await host.stop();
}

function fireReadyHandlers(): void {
  for (const { installation, value } of contributionsTo(READY_HANDLER).get()) {
    try {
      value();
    } catch (error) {
      reportPluginError(installation, "setup", error);
    }
  }
}
