import { useAgent } from "@/features/agent/public/agent";
import * as stylex from "@stylexjs/stylex";
import { wasGenerationRetired } from "@/lib/asyncOwnership";
import { Button, ChoiceList, ChoiceOption, Disclosure, Facts, PanelSection } from "@flame/ui";
import { SkeletonList } from "@/ui/index";
import {
  APPROVAL_MODE_LABEL_KEY,
  describeApprovalMode,
  describeApprovalModeGates,
} from "@/features/agent/public/approvalPolicy";
import { type ApprovalMode, type Policy } from "@/features/agent/public/approvalPolicy";
import { useCommandAction } from "@/features/command/public/commandAction";
import { useRuntime } from "@/features/connection/public/runtime";
import { type RuntimeConnectionGeneration } from "@/features/connection/public/services";
import { APPROVAL_FIELDS, useSettingsField } from "@/features/settings/public/fieldFocus";
import { useLocale, useT } from "@/lib/i18n/index";
import { useId, useState } from "react";
import { color, leading, space, type as typeStep, weight } from "@flame/ui/tokens.stylex";
const m = stylex.create({
  body: {
    display: "flex",
    minWidth: 0,
    flex: 1,
    flexWrap: "wrap",
    alignItems: "baseline",
    columnGap: space.s3,
    rowGap: space.s0_5,
  },
  name: { color: color.foreground, fontWeight: weight.medium, minWidth: "7rem" },
  muted: { color: color.muted, lineHeight: leading.body },
  heading: { width: "fit-content", maxWidth: "100%" },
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
  const locale = useLocale();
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
        aria-labelledby={labelId}
        aria-describedby={scopeId}
        pending={pending !== null}
        onValueChange={([next]) => {
          if (next !== undefined) onChange(next as ApprovalMode);
        }}
      >
        {allowed.map((option) => {
          const label = t(APPROVAL_MODE_LABEL_KEY[option]);
          const detail = describeApprovalMode(option, t);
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
              description={detail}
              pending={pending !== null}
              busy={busy}
            >
              <span {...stylex.props(m.body)}>
                <span {...stylex.props(m.name, typeStep.uiMd)}>{label}</span>
                <span {...stylex.props(m.muted, typeStep.uiSm)}>{detail}</span>
                {busy && <span {...stylex.props(m.muted, typeStep.uiSm)}>{applying}</span>}
              </span>
            </ChoiceOption>
          );
        })}
      </ChoiceList>
      <Disclosure>
        <Disclosure.Heading {...stylex.props(m.heading)}>
          <Disclosure.Trigger
            render={<Button variant="ghost" size="sm" {...stylex.props(m.muted)} />}
          >
            {t("approvals.mode.permissions", { mode: t(APPROVAL_MODE_LABEL_KEY[mode]) })}
            <Disclosure.Indicator />
          </Disclosure.Trigger>
        </Disclosure.Heading>
        <Disclosure.Content>
          <Facts layout="rows" values={describeApprovalModeGates(currentGates, t, locale)} />
        </Disclosure.Content>
      </Disclosure>
      <output className="sr-only">
        {pending !== null && `${t(APPROVAL_MODE_LABEL_KEY[pending])} · ${applying}`}
      </output>
    </>
  );
}
