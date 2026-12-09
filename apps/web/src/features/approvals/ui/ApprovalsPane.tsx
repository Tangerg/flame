import { iconGlyph } from "@/ui/icons/index";
import { DataError, SkeletonList } from "@/ui/index";
import { EmptyState } from "@flame/ui/empty-state";
import { useApprovalMode } from "@/features/agent/public/approvalPolicy";
import { useT } from "@/lib/i18n/index";
import { isUnsupportedMethod } from "@/lib/rpcErrors";
import { ModeSection } from "@/features/approvals/ui/ModeSection";
import { RulesSection } from "@/features/approvals/ui/RulesSection";
import { useRuntime, useRuntimeGeneration } from "@/features/connection/public/runtime";
import { runtimeLocationLabel } from "@/features/connection/public/runtimeLocation";
import { useRuntimeServiceStatus } from "@/features/connection/public/serviceStatus";
import { type RuntimeConnectionGeneration } from "@/features/connection/public/services";
import { tupleKey } from "@/lib/tupleKey";

export function ApprovalsPane() {
  const t = useT();
  const runtime = useRuntime();
  const generation = useRuntimeGeneration();
  const service = useRuntimeServiceStatus();
  if (!generation) {
    return service.phase === "checking" || service.phase === "reconnecting" ? (
      <SkeletonList count={3} label={t("common.loading")} />
    ) : (
      <DataError
        onRetry={() => runtime.status.refresh()}
        title={t("settings.connection.status.unavailable")}
      />
    );
  }
  return (
    <RuntimeApprovalsPane
      key={tupleKey(generation.endpoint, generation.storeNamespace, generation.processGeneration)}
      generation={generation}
      label={runtimeLocationLabel(runtime, generation, t)}
    />
  );
}

function RuntimeApprovalsPane({ generation, label }: { generation: RuntimeConnectionGeneration; label: string }) {
  const t = useT();
  const { data: approval, error, isError, refetch } = useApprovalMode(generation);
  return (
    <>
      {isError && isUnsupportedMethod(error) ? (
        <EmptyState
          icon={iconGlyph("shield")}
          tone="warning"
          title={t("approvals.unavailable")}
          sub={t("approvals.unavailable.sub")}
        />
      ) : isError ? (
        <DataError onRetry={() => refetch()} title={t("approvals.error.loadMode")} />
      ) : (
        <ModeSection approval={approval} generation={generation} runtimeLabel={label} />
      )}
      <RulesSection generation={generation} />
    </>
  );
}
