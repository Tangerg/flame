import { Fragment } from "react";
import { iconGlyph } from "@/ui/icons/index";
import { Notice } from "@flame/ui";
import { EmptyState } from "@flame/ui/empty-state";
import { useApprovalMode } from "@/features/agent/public/approvalPolicy";
import { useT } from "@/lib/i18n/index";
import { failureText, isUnsupportedMethod } from "@/lib/rpcErrors";
import { ModeSection } from "@/features/approvals/ui/ModeSection";
import { RulesSection } from "@/features/approvals/ui/RulesSection";
import { useRuntimeProcess } from "@/features/connection/public/runtime";

export function ApprovalsPane() {
  const t = useT();
  const process = useRuntimeProcess();
  const { data: approval, error, isError, refetch } = useApprovalMode();
  // What was picked or reviewed for one Runtime must not reach the next.
  return (
    <Fragment key={process?.id}>
      {isError && isUnsupportedMethod(error) ? (
        <EmptyState
          icon={iconGlyph("shield")}
          tone="warning"
          title={t("approvals.unavailable")}
          sub={t("approvals.unavailable.sub")}
        />
      ) : isError ? (
        <Notice
          status="danger"
          action={{ label: t("common.retry"), onClick: () => void refetch() }}
        >
          {failureText(error, t("approvals.error.loadMode"))}
        </Notice>
      ) : (
        <ModeSection approval={approval} />
      )}
      <RulesSection />
    </Fragment>
  );
}
