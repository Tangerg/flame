import type { Ref } from "react";
import type { Translate } from "@flame/component-sdk";
import type { Background, BackgroundPolicy } from "@flame/runtime-client/wire";
import {
  Button,
  Facts,
  formatClock,
  RecordGroup,
  RecordHeading,
  RecordMeta,
  Switch,
} from "@flame/ui";

/** Whether the project may start work on its own, and how much of it. */
export function Policy({
  background: { policy, active, admittedToday, dailyResetAt },
  busy,
  toggle,
  onChange,
  onChangeLimits,
  locale,
  t,
}: {
  background: Background;
  busy: boolean;
  toggle: Ref<HTMLElement>;
  onChange(change: Partial<BackgroundPolicy>): Promise<void>;
  onChangeLimits(opener: HTMLElement): void;
  locale: string;
  t: Translate;
}) {
  return (
    <RecordGroup>
      <RecordHeading
        title={t("allow")}
        description={t(policy.paused ? "allow.paused" : "allow.hint")}
        controls={
          <>
            <Button
              variant="tertiary"
              disabled={busy}
              focusableWhenDisabled
              onClick={(event) => onChangeLimits(event.currentTarget)}
            >
              {t("limits.change")}
            </Button>
            <Switch
              ref={toggle}
              aria-label={t("allow")}
              checked={!policy.paused}
              disabled={busy}
              onCheckedChange={(allowed) => onChange({ paused: !allowed })}
            />
          </>
        }
      />
      <Facts
        layout="rows"
        values={[
          [
            t("limits.active"),
            <Used count={active} most={policy.maxActive} t={t} />,
          ],
          [
            t("limits.daily"),
            <Used count={admittedToday} most={policy.maxDailyRuns} t={t}>
              {t("limits.resets", { time: formatClock(locale, dailyResetAt) })}
            </Used>,
          ],
        ]}
      />
    </RecordGroup>
  );
}

function Used({
  count,
  most,
  children,
  t,
}: {
  count: number;
  most: number;
  children?: string;
  t: Translate;
}) {
  const isFull = count >= most;
  return (
    <RecordMeta>
      <span>
        {count} / {most}
      </span>
      {isFull && <RecordMeta tone="warning">{t("limits.reached")}</RecordMeta>}
      {children}
    </RecordMeta>
  );
}
