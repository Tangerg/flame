import { useAgent } from "@/features/agent/public/agent";
import { iconGlyph } from "@/ui/icons/index";
import {
  type Rule,
  describeApprovalRuleTool,
  describeApprovalSubject,
  useApprovalRules,
} from "@/features/agent/public/approvalPolicy";
import * as stylex from "@stylexjs/stylex";
import {
  Fragment,
  useId,
  useLayoutEffect,
  useRef,
  useState,
  type ReactNode,
  type RefObject,
} from "react";
import { wasGenerationRetired } from "@/lib/asyncOwnership";
import { rpcErrorText } from "@/lib/rpcErrors";
import { DataView, TextButton } from "@/ui/index";
import {
  ConfirmDialog,
  DialogPresence,
  PanelSection,
  vocab,
  handoffFocus,
  Button,
  Tooltip,
  Icon,
  RecordMeta,
  Alert,
} from "@flame/ui";
import { useActiveSessionId } from "@/features/agent/public/session";
import { useRuntime } from "@/features/connection/public/runtime";
import { type RuntimeConnectionGeneration } from "@/features/connection/public/services";
import { useCommandAction } from "@/features/command/public/commandAction";
import { Trans, useT, type Translate } from "@/lib/i18n/index";
import { APPROVAL_FIELDS, useSettingsField } from "@/features/settings/public/fieldFocus";
import {
  color,
  face,
  layout,
  motion,
  radius,
  space,
  surface,
  type as typeStep,
  weight,
} from "@flame/ui/tokens.stylex";

const r = stylex.create({
  // Rows bleed by their inset so rule text starts on the mode choices' edge.
  list: {
    display: "flex",
    flexDirection: "column",
    gap: space.s0_5,
    marginInline: `calc(-1 * ${space.s2})`,
  },
  rule: {
    display: "grid",
    gridTemplateColumns: "minmax(0, 1fr) auto",
    alignItems: "start",
    gap: layout.controlGap,
    borderRadius: radius.row,
    backgroundColor: { default: null, ":hover": surface.hover },
    paddingInline: space.s2,
    paddingBlock: space.s2,
    transitionProperty: "background-color",
    transitionDuration: motion.color,
    transitionTimingFunction: motion.easeState,
  },
  copy: {
    display: "grid",
    gridTemplateColumns: "minmax(0, 1fr)",
    gap: layout.labelGap,
    minWidth: 0,
    overflowWrap: "anywhere",
  },
  identity: {
    display: "flex",
    flexWrap: "wrap",
    alignItems: "center",
    gap: layout.controlGap,
    minWidth: 0,
  },
  details: { minWidth: 0, whiteSpace: "pre-wrap" },
  verdict: { flexShrink: 0, fontWeight: weight.medium },
  tool: { color: color.foreground, minWidth: 0, maxWidth: "100%" },
  receipt: { marginBottom: space.s2 },
});

interface RemovalReview {
  generation: RuntimeConnectionGeneration;
  sessionId: string;
  rules: readonly Rule[];
}

interface RemovalReceipt {
  review: RemovalReview;
  message: string;
  incomplete: boolean;
}

export function RulesSection({ generation }: { generation: RuntimeConnectionGeneration }) {
  const agentAccess = useAgent();
  const { connection } = useRuntime();

  const t = useT();
  const sessionId = useActiveSessionId();
  const { data, isPending, isSuccess, error, refetch } = useApprovalRules({
    generation,
    sessionId,
  });
  const { busy, run } = useCommandAction({
    wasRetired: wasGenerationRetired,
    fallback: t("approvals.error.forget"),
  });
  const descriptionPrefix = useId();
  const titleId = `${descriptionPrefix}-title`;
  const { label, ref: context } = useSettingsField<HTMLDivElement>(APPROVAL_FIELDS.rules);
  const reviewButton = useRef<HTMLButtonElement>(null);
  const removeConfirmed = useRef(false);
  const [review, setReview] = useState<RemovalReview | null>(null);
  const [receipt, setReceipt] = useState<RemovalReceipt | null>(null);
  const [removal, setRemoval] = useState<{ kind: "batch" } | { kind: "rule"; id: string }>();
  const source = useRef({ agentAccess, sessionId });
  useLayoutEffect(() => {
    source.current = { agentAccess, sessionId };
  });
  useLayoutEffect(() => {
    setReview(null);
    setReceipt(null);
  }, [agentAccess, generation, sessionId]);

  const reviewing =
    review?.generation === generation && review?.sessionId === sessionId ? review : null;
  const visibleReceipt =
    receipt?.review.generation === generation && receipt?.review.sessionId === sessionId
      ? receipt
      : null;
  const removeReviewed = (reviewed: RemovalReview) => {
    const current = () =>
      context.current?.isConnected === true &&
      source.current.agentAccess === agentAccess &&
      source.current.sessionId === reviewed.sessionId &&
      connection.connectionGeneration() === reviewed.generation;
    setReview(null);
    if (!current()) return;
    removeConfirmed.current = true;
    setReceipt(null);
    setRemoval({ kind: "batch" });
    run(async () => {
      let failure: string | undefined;
      try {
        await agentAccess.forgetRules(reviewed.rules);
      } catch (cause) {
        if (wasGenerationRetired(cause)) throw cause;
        failure = rpcErrorText(cause) ?? t("approvals.remove.failure");
      }
      if (!current()) return;
      const refreshed = await refetch({ cancelRefetch: false });
      if (!current()) return;
      if (!refreshed.isSuccess) {
        setReceipt({
          review: reviewed,
          message: t("approvals.remove.unconfirmed"),
          incomplete: true,
        });
        return;
      }
      const ids = new Set(refreshed.data.map(({ id }) => id));
      const remaining = reviewed.rules.filter(({ id }) => ids.has(id)).length;
      const result = t("approvals.remove.result", {
        removed: reviewed.rules.length - remaining,
        remaining,
      });
      setReceipt({
        review: reviewed,
        message: failure ? `${failure}\n${result}` : result,
        incomplete: failure !== undefined || remaining > 0,
      });
    });
  };

  return (
    <PanelSection
      title={<span id={titleId}>{label}</span>}
      actions={
        isSuccess && data.length > 0 ? (
          <TextButton
            ref={reviewButton}
            isPending={busy && removal?.kind === "batch"}
            disabled={busy && removal?.kind !== "batch"}
            onClick={() => {
              removeConfirmed.current = false;
              setReview({ generation, sessionId, rules: data });
            }}
          >
            {t("approvals.remove.review", { count: data.length })}
          </TextButton>
        ) : undefined
      }
    >
      <div ref={context} role="group" aria-labelledby={titleId} tabIndex={-1} data-focus-inset="">
        {visibleReceipt && (
          <Alert
            className={stylex.props(r.receipt).className}
            status={visibleReceipt.incomplete ? "warning" : "success"}
          >
            <Alert.Indicator />
            <Alert.Content>
              <Alert.Description>{visibleReceipt.message}</Alert.Description>
            </Alert.Content>
          </Alert>
        )}
        <DataView
          items={data}
          isLoading={isPending}
          failure={error}
          onRetry={refetch}
          unsupported={{ icon: "shield" }}
          empty={{
            icon: "shield",
            title: t("approvals.rules.empty"),
            align: "start",
          }}
          error={{ align: "start" }}
        >
          {(rows) => (
            <div {...stylex.props(r.list)}>
              {rows.map((rule, index) => {
                const descriptionId = `${descriptionPrefix}-${index}`;
                return (
                  <div key={rule.id} data-focus-unit="" {...stylex.props(r.rule)}>
                    <div id={descriptionId} {...stylex.props(r.copy)}>
                      <div {...stylex.props(r.identity, typeStep.uiMd)}>
                        <span
                          {...stylex.props(r.verdict, rule.decision === "deny" && vocab.danger)}
                        >
                          {rule.decision === "deny" ? t("approvals.deny") : t("approvals.allow")}
                        </span>
                        <span {...stylex.props(r.tool, face.mono)}>{rule.tool.name}</span>
                        {rule.stale && (
                          <RecordMeta tone="warning">{t("approvals.stale")}</RecordMeta>
                        )}
                      </div>
                      <div {...stylex.props(r.details, vocab.muted, typeStep.uiSm)}>
                        <RuleDetails rule={rule} t={t} />
                      </div>
                    </div>
                    <RuleForget
                      context={context}
                      current={() =>
                        source.current.agentAccess === agentAccess &&
                        source.current.sessionId === sessionId &&
                        connection.connectionGeneration() === generation
                      }
                      name={t("approvals.forget", { tool: rule.tool.name })}
                      descriptionId={descriptionId}
                      pending={busy && removal?.kind === "rule" && removal.id === rule.id}
                      disabled={busy}
                      onClick={() => {
                        if (connection.connectionGeneration() !== generation) return;
                        setReceipt(null);
                        setRemoval({ kind: "rule", id: rule.id });
                        run(() => agentAccess.forgetRules([rule]));
                      }}
                    />
                  </div>
                );
              })}
            </div>
          )}
        </DataView>
      </div>
      <DialogPresence>
        {reviewing && (
          <ConfirmDialog
            open
            title={t("approvals.remove.title")}
            description={t("approvals.remove.impact")}
            confirmLabel={t("approvals.remove.confirm")}
            cancelLabel={t("common.cancel")}
            destructive
            finalFocus={() =>
              (removeConfirmed.current
                ? context.current
                : (reviewButton.current ?? context.current)) ?? false
            }
            onConfirm={() => removeReviewed(reviewing)}
            onCancel={() => setReview(null)}
          >
            <ReviewScope rules={reviewing.rules} t={t} />
          </ConfirmDialog>
        )}
      </DialogPresence>
    </PanelSection>
  );
}

function ReviewScope({ rules, t }: { rules: readonly Rule[]; t: Translate }) {
  const allowed = rules.filter(({ decision }) => decision === "allow").length;
  const scopes = (["session", "workspace", "global"] as const).flatMap((scope) => {
    const count = rules.filter((rule) => rule.scope === scope).length;
    return count
      ? [t("approvals.remove.scope", { scope: t(`approvals.scope.${scope}`), total: count })]
      : [];
  });
  return (
    <div>
      <div>{t("approvals.remove.decisions", { allowed, denied: rules.length - allowed })}</div>
      <div>{scopes.join(" · ")}</div>
    </div>
  );
}

function RuleForget({
  context,
  current,
  name,
  descriptionId,
  pending,
  disabled,
  onClick,
}: {
  context: RefObject<HTMLDivElement | null>;
  current(): boolean;
  name: string;
  descriptionId: string;
  pending: boolean;
  disabled: boolean;
  onClick(): void;
}) {
  return (
    <Tooltip>
      <Button
        data-rule-forget=""
        aria-label={name}
        aria-describedby={descriptionId}
        disabled={disabled && !pending}
        onClick={(event) => {
          if (current()) handoffFocus(event.currentTarget, context.current);
          onClick();
        }}
        variant="ghost"
        isIconOnly
        isPending={pending}
        {...stylex.props(vocab.hold)}
        size="sm"
      >
        <Icon glyph={iconGlyph("x")} size="xs" />
      </Button>
      <Tooltip.Content>{name}</Tooltip.Content>
    </Tooltip>
  );
}

function Literal({ text }: { text: string }) {
  return <span {...stylex.props(face.mono)}>{text}</span>;
}

function RuleDetails({ rule, t }: { rule: Rule; t: Translate }) {
  const source = describeApprovalRuleTool(rule.tool);
  const subject = describeApprovalSubject(rule.subject, t);
  const parts: ReactNode[] = [t(`approvals.scope.${rule.scope}`)];
  if (rule.scopeId) parts.push(<Literal text={rule.scopeId} />);
  if (source) parts.push(<Literal text={source} />);
  if (subject)
    parts.push(
      <Trans
        i18nKey="approvals.subject.entry"
        values={{ kind: subject.label }}
        components={{ value: <Literal text={subject.value} /> }}
      />,
    );
  return parts.map((part, index) => (
    <Fragment key={index}>
      {index > 0 && " · "}
      {part}
    </Fragment>
  ));
}
