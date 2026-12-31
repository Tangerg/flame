import { useOnThisComputer, useRuntimeEndpoint, useRuntimeProcess } from "./runtime";
import type { RuntimeProcess } from "./services";
import { useT } from "@/lib/i18n/index";

export function runtimeAddressLabel(endpoint: string): string {
  return endpoint.replace(/^https?:\/\//, "");
}

function useSavedName(process: RuntimeProcess | null | undefined): string | undefined {
  const t = useT();
  const saved = useRuntimeEndpoint((endpoint) => endpoint.trustedRuntime());
  return process && saved?.endpoint === process.endpoint && saved.store === process.storeNamespace
    ? t("connection.location.remote", { name: saved.name })
    : undefined;
}

/** Where a Runtime runs: on this computer, under the name it was saved with, or at its address. */
export function useRuntimeLocationLabel(
  process: RuntimeProcess | null | undefined,
): string | undefined {
  const t = useT();
  const current = useRuntimeProcess();
  const onThisComputer = useOnThisComputer();
  const savedName = useSavedName(process);
  if (!process) return undefined;
  if (process === current && onThisComputer) return t("connection.location.local");
  return savedName ?? runtimeAddressLabel(process.endpoint);
}

export function RuntimeLocation({ endpoint }: { endpoint: string }) {
  const process = useRuntimeProcess();
  const name = useSavedName(process?.endpoint === endpoint ? process : undefined);
  return name ? <bdi>{name}</bdi> : <bdi dir="ltr">{runtimeAddressLabel(endpoint)}</bdi>;
}
