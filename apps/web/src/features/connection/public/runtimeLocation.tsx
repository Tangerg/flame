import { runtimeName, useRuntime, useRuntimeGeneration } from "./runtime";
import { useT } from "@/lib/i18n/index";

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

  const name = generation?.endpoint === endpoint ? runtimeName(runtime, generation) : undefined;
  const label = onThisComputer
    ? t("connection.location.local")
    : name
      ? t("connection.location.remote", { name })
      : undefined;

  return label ? <bdi>{label}</bdi> : <bdi dir="ltr">{endpoint.replace(/^https?:\/\//, "")}</bdi>;
}
