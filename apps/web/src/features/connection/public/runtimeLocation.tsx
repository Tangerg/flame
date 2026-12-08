import * as stylex from "@stylexjs/stylex";
import { face } from "@flame/ui/tokens.stylex";
import { runtimeName, useRuntime, useRuntimeGeneration } from "./runtime";
import { useT } from "@/lib/i18n/index";

export function RuntimeLocation({
  endpoint,
  onThisComputer,
  showAddress = false,
}: {
  endpoint: string | undefined;
  onThisComputer: boolean;
  showAddress?: boolean;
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

  if (showAddress) {
    return (
      <>
        {label && <div dir="auto">{label}</div>}
        <code dir="ltr" {...stylex.props(face.mono)}>
          {endpoint}
        </code>
      </>
    );
  }

  return label ? <bdi>{label}</bdi> : <bdi dir="ltr">{endpoint.replace(/^https?:\/\//, "")}</bdi>;
}
