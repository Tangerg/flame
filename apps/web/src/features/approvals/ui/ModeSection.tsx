import { useAgent } from "@/features/agent/public/agent";
import * as stylex from "@stylexjs/stylex";
import { wasGenerationRetired } from "@/lib/asyncOwnership";
import { ChoiceList, ChoiceOption, PanelSection } from "@flame/ui";
import { SkeletonList } from "@/ui/index";
import {
  APPROVAL_MODE_LABEL_KEY,
  describeApprovalModeGates,
} from "@/features/agent/public/approvalPolicy";
import { type ApprovalMode, type Policy } from "@/features/agent/public/approvalPolicy";
import { useCommandAction } from "@/features/command/public/commandAction";
import { useRuntime } from "@/features/connection/public/runtime";
import { type RuntimeConnectionGeneration } from "@/features/connection/public/services";
import { APPROVAL_FIELDS, useSettingsField } from "@/features/settings/public/fieldFocus";
import { useT } from "@/lib/i18n/index";
import { useId, useState } from "react";
import { color, layout, leading, space, type as typeStep, weight } from "@flame/ui/tokens.stylex";
const m = stylex.create({
  body: { display: "flex", minWidth: 0, flex: 1, flexDirection: "column", gap: space.s0_5 },
  title: { display: "flex", flexWrap: "wrap", alignItems: "baseline", gap: space.s2 },
  name: { color: color.foreground, fontWeight: weight.medium },
  muted: { color: color.muted, lineHeight: leading.body },
  gates: { display: "flex", flexWrap: "wrap", columnGap: layout.contentGap, rowGap: space.s0_5 },
  gate: { minWidth: 0, overflowWrap: "anywhere" },
});

export function ModeSection({
  approval,
  generation,
}: {
  approval: Policy | undefined;
  generation: RuntimeConnectionGeneration;
}) {
  const t = useT();
  const labelId = useId();
  const scopeId = useId();
  return (
    <PanelSection
      title={<span id={labelId}>{t(APPROVAL_FIELDS.mode)}</span>}
      description={<span id={scopeId}>{t("approvals.mode.scope")}</span>}
    >
      {approval === undefined ? (
        <SkeletonList
          count={Object.keys(APPROVAL_MODE_LABEL_KEY).length}
          label={t("common.loading")}
        />
      ) : (
        <ModeChoices
          approval={approval}
          generation={generation}
          labelId={labelId}
          scopeId={scopeId}
        />
      )}
    </PanelSection>
  );
}

function ModeChoices({
  approval: { mode, allowed, gates: currentGates, version },
  generation,
  labelId,
  scopeId,
}: {
  approval: Policy;
  generation: RuntimeConnectionGeneration;
  labelId: string;
  scopeId: string;
}) {
  const agentAccess = useAgent();
  const { connection } = useRuntime();
  const t = useT();
  const { ref: selectedRef } = useSettingsField<HTMLButtonElement>(APPROVAL_FIELDS.mode);
  const [pending, setPending] = useState<ApprovalMode | null>(null);
  const applying = t("approvals.mode.applying");
  const modeAction = useCommandAction({
    wasRetired: wasGenerationRetired,
    fallback: t("approvals.error.mode"),
  });

  const onChange = (next: ApprovalMode) => {
    if (pending !== null || next === mode || connection.connectionGeneration() !== generation)
      return;
    modeAction.run(async () => {
      setPending(next);
      try {
        await agentAccess.setApprovalMode({ mode: next, version });
      } finally {
        setPending(null);
      }
    });
  };
  return (
    <>
      <ChoiceList
        multiple={false}
        value={[mode]}
        values={allowed}
        labelledBy={labelId}
        describedBy={scopeId}
        pending={pending !== null}
        onValueChange={([next]) => {
          if (next !== undefined) onChange(next as ApprovalMode);
        }}
      >
        {allowed.map((option) => {
          const label = t(APPROVAL_MODE_LABEL_KEY[option]);
          const gates = option === mode ? describeApprovalModeGates(currentGates, t) : [];
          if (option === "auto") gates.push(t("approvals.mode.auto.detail"));
          const selected = option === mode;
          const busy = option === pending;
          return (
            <ChoiceOption
              key={option}
              ref={selected ? selectedRef : undefined}
              multiple={false}
              value={option}
              selected={selected}
              label={label}
              description={gates.join(" · ")}
              pending={pending !== null}
              busy={busy}
            >
              <span {...stylex.props(m.body)}>
                <span {...stylex.props(m.title)}>
                  <span {...stylex.props(m.name, typeStep.uiMd)}>{label}</span>
                  {busy && <span {...stylex.props(m.muted, typeStep.uiSm)}>{applying}</span>}
                </span>
                <span {...stylex.props(m.gates, m.muted, typeStep.uiSm)}>
                  {gates.map((gate) => (
                    <span key={gate} {...stylex.props(m.gate)}>
                      {gate}
                    </span>
                  ))}
                </span>
              </span>
            </ChoiceOption>
          );
        })}
      </ChoiceList>
      <output className="sr-only">
        {pending !== null && `${t(APPROVAL_MODE_LABEL_KEY[pending])} · ${applying}`}
      </output>
    </>
  );
}
