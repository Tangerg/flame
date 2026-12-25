import { useState, type ReactNode } from "react";
import type { Translate } from "@flame/component-sdk";
import {
  MAXIMUM_ACTIVE_BACKGROUND_RUNS,
  MAXIMUM_DAILY_BACKGROUND_RUNS,
  type BackgroundPolicy,
} from "@flame/runtime-client/wire";
import {
  FormDialog,
  FormField,
  FormRow,
  NumberField,
  type FormDialogProps,
} from "@flame/ui";

const LIMITS = [
  ["maxActive", "limits.active", MAXIMUM_ACTIVE_BACKGROUND_RUNS],
  ["maxDailyRuns", "limits.daily", MAXIMUM_DAILY_BACKGROUND_RUNS],
] as const;

export type Limits = Pick<BackgroundPolicy, (typeof LIMITS)[number][0]>;

export function LimitsDialog({
  limits,
  feedback,
  isPending,
  disabled,
  finalFocus,
  onSave,
  onClose,
  t,
}: {
  /** Those in force when the dialog opened. */
  limits: Limits;
  feedback: ReactNode;
  isPending: boolean;
  disabled: boolean;
  finalFocus: FormDialogProps["finalFocus"];
  onSave(limits: Limits): void;
  onClose(): void;
  t: Translate;
}) {
  const [{ maxActive, maxDailyRuns }, setEntered] = useState<{
    [K in keyof Limits]: number | null;
  }>(limits);
  const [sent, setSent] = useState(false);
  const entered = { maxActive, maxDailyRuns };
  return (
    <FormDialog
      open
      size="sm"
      title={t("limits.change")}
      description={t("limits.description")}
      feedback={feedback}
      submitLabel={t("common.save")}
      cancelLabel={t("common.cancel")}
      isPending={isPending}
      disabled={disabled}
      finalFocus={finalFocus}
      onSubmit={() => {
        setSent(true);
        if (maxActive !== null && maxDailyRuns !== null)
          onSave({ maxActive, maxDailyRuns });
      }}
      onClose={onClose}
    >
      <FormRow>
        {LIMITS.map(([name, label, most]) => (
          <FormField
            key={name}
            label={t(label)}
            hint={t("limits.most", { most })}
            error={
              sent && entered[name] === null ? t("limits.missing") : undefined
            }
          >
            <NumberField
              value={entered[name]}
              min={1}
              max={most}
              disabled={isPending}
              decreaseLabel={t("limits.fewer")}
              increaseLabel={t("limits.more")}
              onValueChange={(value) =>
                setEntered((entered) => ({ ...entered, [name]: value }))
              }
            />
          </FormField>
        ))}
      </FormRow>
    </FormDialog>
  );
}
