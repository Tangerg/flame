import { useId, useRef, useState, type ReactNode } from "react";
import {
  Announcement,
  Button,
  ConfirmDialog,
  DialogPresence,
  EmptyState,
  InlineLiteral,
  ListRow,
  Notice,
  PanelSection,
  RecordGroup,
  RecordHeading,
  RecordMeta,
  SkeletonList,
  Tooltip,
} from "@flame/ui";
import { useAgent } from "@/features/agent/public/agent";
import {
  approvalSubjectValue,
  type ApprovalRulesQuery,
  type Rule,
  useApprovalRules,
} from "@/features/agent/public/approvalPolicy";
import { toolActionLabel } from "@/features/agent/public/messagePresentation";
import {
  resolvedWorkspaceId,
  useActiveSessionId,
  useActiveSessionWorkspace,
} from "@/features/agent/public/session";
import { useToolSource } from "@/features/plugins/public/tools";
import { APPROVAL_FIELDS, useSettingsField } from "@/features/settings/public/fieldFocus";
import { useWorkspaceFolders } from "@/features/workspace/public/queries";
import { wasGenerationRetired } from "@/lib/asyncOwnership";
import { Trans, useT, type Translate } from "@/lib/i18n/index";
import { failureText, isUnsupportedMethod } from "@/lib/rpcErrors";
import { Icon, iconGlyph } from "@/ui/icons/index";

type Outcome = { kind: "removed" | "incomplete"; text: string; reason?: string };

export function RulesSection() {
  const sessionId = useActiveSessionId();
  const workspaceId = resolvedWorkspaceId(useActiveSessionWorkspace());
  return (
    <ApplyingRules
      key={sessionId || workspaceId}
      query={sessionId ? { sessionId } : { workspaceId }}
    />
  );
}

function ApplyingRules({ query }: { query: ApprovalRulesQuery }) {
  const agent = useAgent();
  const t = useT();
  const { data: rules, isPending, error, refetch } = useApprovalRules(query);
  const titleId = useId();
  const { label, ref: section } = useSettingsField<HTMLDivElement>(APPROVAL_FIELDS.rules);
  const reviewButton = useRef<HTMLButtonElement>(null);
  const [review, setReview] = useState<readonly Rule[]>();
  const [removing, setRemoving] = useState<readonly Rule[]>([]);
  const [outcome, setOutcome] = useState<Outcome>();
  const busy = removing.length > 0;

  async function removalOf(chosen: readonly Rule[]): Promise<Outcome | undefined> {
    let reason = "";
    try {
      await agent.forgetRules(chosen);
    } catch (cause) {
      if (wasGenerationRetired(cause)) return undefined;
      reason = failureText(t, cause, reason);
    }
    const listed = await refetch();
    if (!listed.isSuccess) return { kind: "incomplete", text: t("approvals.remove.unconfirmed") };
    const ids = new Set(listed.data.map(({ id }) => id));
    const count = chosen.filter(({ id }) => ids.has(id)).length;
    return count === 0
      ? { kind: "removed", text: t("approvals.remove.done", { count: chosen.length }) }
      : { kind: "incomplete", text: t("approvals.remove.left", { count }), reason };
  }

  async function remove(chosen: readonly Rule[]) {
    setOutcome(undefined);
    setRemoving(chosen);
    setOutcome(await removalOf(chosen));
    setRemoving([]);
    setReview(undefined);
  }

  if (error && isUnsupportedMethod(error)) return null;
  const elsewhere = review?.filter((rule) => rule.scope !== "session").length ?? 0;
  return (
    <PanelSection
      ref={section}
      aria-labelledby={titleId}
      tabIndex={-1}
      data-focus-inset=""
      title={<span id={titleId}>{label}</span>}
      actions={
        rules &&
        rules.length > 1 && (
          <Button
            ref={reviewButton}
            variant="ghost"
            size="sm"
            disabled={busy}
            onClick={() => setReview(rules)}
          >
            {t("approvals.remove.review", { count: rules.length })}
          </Button>
        )
      }
    >
      {outcome?.kind === "incomplete" && (
        <Notice status="warning" title={outcome.reason && outcome.text}>
          {outcome.reason || outcome.text}
        </Notice>
      )}
      {error ? (
        <Notice
          status="danger"
          action={{ label: t("common.retry"), onClick: () => void refetch() }}
        >
          {failureText(t, error, t("dataView.error.title"))}
        </Notice>
      ) : isPending ? (
        <SkeletonList label={t("common.loading")} />
      ) : rules.length === 0 ? (
        <EmptyState icon={iconGlyph("shield")} title={t("approvals.rules.empty")} align="start" />
      ) : (
        <RecordGroup variant="list">
          {rules.map((rule) => (
            <RuleRow
              key={rule.id}
              rule={rule}
              disabled={busy}
              isRemoving={!review && removing.includes(rule)}
              onRemove={() => void remove([rule])}
            />
          ))}
        </RecordGroup>
      )}
      <Announcement>{outcome?.kind === "removed" && outcome.text}</Announcement>
      <DialogPresence>
        {review && (
          <ConfirmDialog
            open
            title={t("approvals.remove.title", { count: review.length })}
            description={t("approvals.remove.impact")}
            confirmLabel={t("common.remove")}
            cancelLabel={t("common.cancel")}
            destructive
            isPending={busy}
            finalFocus={() => reviewButton.current ?? section.current ?? false}
            onConfirm={() => void remove(review)}
            onCancel={() => setReview(undefined)}
          >
            {elsewhere > 0 && t("approvals.remove.elsewhere", { count: elsewhere })}
          </ConfirmDialog>
        )}
      </DialogPresence>
    </PanelSection>
  );
}

function RuleRow({
  rule,
  disabled,
  isRemoving,
  onRemove,
}: {
  rule: Rule;
  disabled: boolean;
  isRemoving: boolean;
  onRemove(): void;
}) {
  const t = useT();
  const { tool, decision, stale } = rule;
  const title = toolActionLabel(t, { name: tool.name, source: tool }, "action").value;
  const value = approvalSubjectValue(rule.subject);
  return (
    <ListRow>
      <RecordHeading
        title={title}
        status={
          <>
            <RecordMeta tone={decision === "deny" ? "danger" : "default"}>
              {t(decision === "deny" ? "approvals.deny" : "approvals.allow")}
            </RecordMeta>
            {stale && <RecordMeta tone="warning">{t("approvals.stale")}</RecordMeta>}
          </>
        }
        description={<RuleReach rule={rule} />}
        actions={
          <Tooltip.Button
            aria-label={t("approvals.forget", { rule: value ? `${title} ${value}` : title })}
            hint={t("common.remove")}
            variant="ghost"
            size="sm"
            isIconOnly
            disabled={disabled}
            isPending={isRemoving}
            onClick={onRemove}
          >
            <Icon name="trash" />
          </Tooltip.Button>
        }
      />
    </ListRow>
  );
}

function RuleReach({ rule }: { rule: Rule }) {
  const t = useT();
  const source = useToolSource()(rule.tool);
  const { data: folders } = useWorkspaceFolders();
  const { scope, scopeId, subject } = rule;
  const folderId =
    scope === "workspace" ? scopeId : subject.kind === "all" ? undefined : subject.workspaceId;
  const folder = folderId && folders?.find(({ id }) => id === folderId)?.name;
  const place =
    scope === "session"
      ? t("approvals.scope.session")
      : folder
        ? t("approvals.scope.folder", { folder })
        : t(folderId ? "approvals.scope.workspace" : "approvals.scope.global");
  return (
    <>
      {source && `${source} · `}
      <RuleSubject subject={subject} t={t} />
      {` · ${place}`}
    </>
  );
}

function RuleSubject({ subject, t }: { subject: Rule["subject"]; t: Translate }): ReactNode {
  if (subject.kind === "all") return t("approval.preview.all");
  const value = approvalSubjectValue(subject);
  if (!value) return t("approval.preview.arguments");
  if (subject.kind === "exact") return <InlineLiteral>{value}</InlineLiteral>;
  return (
    <Trans
      i18nKey="approvals.subject.pattern"
      components={{ value: <InlineLiteral>{value}</InlineLiteral> }}
    />
  );
}
