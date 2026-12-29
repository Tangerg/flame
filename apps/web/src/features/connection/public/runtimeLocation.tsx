import { type RuntimeAccess, useRuntime, useRuntimeProcess } from "./runtime";
import { type RuntimeProcess } from "./services";
import { type Translate, useT } from "@/lib/i18n/index";

function runtimeLocationName(
  runtime: RuntimeAccess,
  process: RuntimeProcess | undefined,
  onThisComputer: boolean,
  t: Translate,
): string | undefined {
  if (onThisComputer) return t("connection.location.local");
  if (!process) return undefined;
  const profile = runtime.endpoint.trustedRuntime();
  if (profile?.endpoint === process.endpoint && profile.store === process.storeNamespace) {
    return t("connection.location.remote", { name: profile.name });
  }
  return undefined;
}

export function runtimeAddressLabel(endpoint: string): string {
  return endpoint.replace(/^https?:\/\//, "");
}

export function runtimeLocationLabel(
  runtime: RuntimeAccess,
  process: RuntimeProcess,
  t: Translate,
): string {
  const onThisComputer =
    runtime.connection.process() === process && runtime.localWorkspaceAvailable();
  return (
    runtimeLocationName(runtime, process, onThisComputer, t) ??
    runtimeAddressLabel(process.endpoint)
  );
}

export function RuntimeLocation({
  endpoint,
  onThisComputer,
}: {
  endpoint: string | undefined;
  onThisComputer: boolean;
}) {
  const runtime = useRuntime();
  const process = useRuntimeProcess();
  const t = useT();
  if (!endpoint) return t("settings.connection.status.unavailable");

  const active = process?.endpoint === endpoint ? process : undefined;
  const label = runtimeLocationName(runtime, active, onThisComputer, t);
  return label ? <bdi>{label}</bdi> : <bdi dir="ltr">{runtimeAddressLabel(endpoint)}</bdi>;
}
