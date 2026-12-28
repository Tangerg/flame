import { useAgent } from "@/features/agent/public/agent";
import * as stylex from "@stylexjs/stylex";
import { wasGenerationRetired } from "@/lib/asyncOwnership";
import { Button, ChoiceList, Disclosure, Facts, PanelSection, SkeletonList } from "@flame/ui";
import {
  APPROVAL_MODE_LABEL_KEY,
  describeApprovalMode,
  describeApprovalModeGates,
} from "@/features/agent/public/approvalPolicy";
import { type ApprovalMode, type Policy } from "@/features/agent/public/approvalPolicy";
import { useCommandAction } from "@/features/command/public/commandAction";
import { useRuntime } from "@/features/connection/public/runtime";
import { runtimeCommandsAvailable } from "@/features/connection/public/serviceStatus";
import { APPROVAL_FIELDS, useSettingsField } from "@/features/settings/public/fieldFocus";
import { useLocale, useT } from "@/lib/i18n/index";
import { useId, useState } from "react";
import { color, leading } from "@flame/ui/tokens.stylex";
const m = stylex.create({
  muted: { color: color.muted, lineHeight: leading.body },
  heading: { "--ghost-hang": 1, width: "fit-content", maxWidth: "100%" },
});

export function ModeSection({ approval }: { approval: Policy | undefined }) {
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
        <ModeChoices approval={approval} labelId={labelId} scopeId={scopeId} />
      )}
    </PanelSection>
  );
}

function ModeChoices({
  approval: { mode, allowed, gates: currentGates, version },
  labelId,
  scopeId,
}: {
  approval: Policy;
  labelId: string;
  scopeId: string;
}) {
  const agentAccess = useAgent();
  const runtime = useRuntime();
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
    if (pending !== null || next === mode || !runtimeCommandsAvailable(runtime)) return;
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
        value={[mode]}
        options={allowed.map((value) => ({
          value,
          label: t(APPROVAL_MODE_LABEL_KEY[value]),
          description: describeApprovalMode(value, t),
          busy: value === pending,
          note: value === pending ? applying : undefined,
        }))}
        selectedRef={selectedRef}
        aria-labelledby={labelId}
        aria-describedby={scopeId}
        pending={pending !== null}
        onValueChange={([next]) => {
          if (next !== undefined) onChange(next);
        }}
      />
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
