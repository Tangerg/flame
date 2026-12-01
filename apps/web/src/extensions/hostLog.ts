import { type HostLogRecord } from "dougong";
import { emitLog as emitOtelLog } from "@/lib/observability/logBridge";

export function logKernelRecord({ level, message, instance, details }: HostLogRecord): void {
  const plugin = instance?.pluginName ?? "kernel";
  console[level === "debug" ? "log" : level](`[plugin:${plugin}]`, message, ...details);
  emitOtelLog(plugin, level, [message, ...details]);
}
