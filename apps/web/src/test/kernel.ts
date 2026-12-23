import { shellServices } from "@/app/shellServices";
import { install, type AnyPlugin, type Host } from "dougong";
import { startKernel, stopKernel } from "@/extensions/bootstrap";
let running: Host | undefined;

export async function loadPluginsForTest(...plugins: AnyPlugin[]): Promise<Host> {
  if (running) {
    await addPluginsForTest(running, plugins);
    return running;
  }
  running = await startKernel([shellServices, ...plugins]);
  return running;
}

async function addPluginsForTest(host: Host, plugins: ReadonlyArray<AnyPlugin>): Promise<void> {
  if (!plugins.length) return;
  await host.apply(
    await host.plan(plugins.map((plugin) => install(crypto.randomUUID(), { plugin }))),
  );
}

export async function resetKernelForTest(): Promise<void> {
  if (!running) return;
  const host = running;
  running = undefined;
  await stopKernel(host);
}
