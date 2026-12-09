import { type RuntimeAccess, useRuntime, useRuntimeGeneration } from "./runtime";
import { type RuntimeConnectionGeneration } from "./services";
import { type Translate, useT } from "@/lib/i18n/index";

function runtimeLocationName(
  runtime: RuntimeAccess,
  generation: RuntimeConnectionGeneration | undefined,
  onThisComputer: boolean,
  t: Translate,
): string | undefined {
  if (onThisComputer) return t("connection.location.local");
  if (!generation) return undefined;
  const profile = runtime.endpoint.trustedRuntime();
  if (profile?.endpoint === generation.endpoint && profile.store === generation.storeNamespace) {
    return t("connection.location.remote", { name: profile.name });
  }
  return undefined;
}

function addressLabel(endpoint: string): string {
  return endpoint.replace(/^https?:\/\//, "");
}

export function runtimeLocationLabel(
  runtime: RuntimeAccess,
  generation: RuntimeConnectionGeneration,
  t: Translate,
): string {
  const onThisComputer =
    runtime.connection.connectionGeneration() === generation && runtime.localWorkspaceAvailable();
  return runtimeLocationName(runtime, generation, onThisComputer, t) ?? addressLabel(generation.endpoint);
}

export function RuntimeLocation({
  endpoint,
  onThisComputer,
}: {
  endpoint: string | undefined;
  onThisComputer: boolean;
}) {
  const runtime = useRuntime();
  const generation = useRuntimeGeneration();
  const t = useT();
  if (!endpoint) return t("settings.connection.status.unavailable");

  const active = generation?.endpoint === endpoint ? generation : undefined;
  const label = runtimeLocationName(runtime, active, onThisComputer, t);
  return label ? <bdi>{label}</bdi> : <bdi dir="ltr">{addressLabel(endpoint)}</bdi>;
}
