import { useEffect, useMemo, useState } from "react";
import { type Translate } from "@flame/component-sdk";
import { projectNumber } from "@frame/sdk/json";
import {
  Button,
  Callout,
  Disclosure,
  Facts,
  FormActions,
  FormField,
  FormRow,
  Metadata,
  PanelSection,
  RecordGroup,
  Input,
} from "@flame/ui";
import type { Snapshot } from "./types";
import { LIMITS, remainingReceiptBudget } from "../contracts/limits";

const BYTE_UNITS = ["byte", "kilobyte", "megabyte", "gigabyte"] as const;

// Decimal steps, as macOS reports file sizes.
function byteSize(locale: string, bytes: number): string {
  let unit = 0;
  let value = bytes;
  while (value >= 1000 && unit < BYTE_UNITS.length - 1) {
    value /= 1000;
    unit++;
  }
  return new Intl.NumberFormat(locale, {
    style: "unit",
    unit: BYTE_UNITS[unit],
    unitDisplay: unit ? "short" : "long",
    maximumFractionDigits: unit ? 1 : 0,
  }).format(value);
}

function ReceiptCapacity({
  value,
  locale,
  t,
}: {
  value: Snapshot["receipts"];
  locale: string;
  t: Translate;
}) {
  const number = useMemo(() => new Intl.NumberFormat(locale), [locale]);
  return (
    <PanelSection title={t("receipts.title")}>
      <Facts
        values={[
          [
            t("receipts.records"),
            `${number.format(projectNumber(value.records))} / ${number.format(projectNumber(value.maxRecords))}`,
          ],
          [
            t("receipts.bytes"),
            `${byteSize(locale, projectNumber(value.bytes))} / ${byteSize(locale, projectNumber(value.maxBytes))}`,
          ],
          [t("receipts.pending"), number.format(projectNumber(value.pending))],
        ]}
      />
      <Metadata>{t("receipts.help")}</Metadata>
    </PanelSection>
  );
}

function LeaseExpiry({
  value,
  locale,
  dateTime,
}: {
  value: string;
  locale: string;
  dateTime: Intl.DateTimeFormat;
}) {
  const [now, setNow] = useState(Date.now);
  const relative = useMemo(
    () => new Intl.RelativeTimeFormat(locale, { style: "short" }),
    [locale],
  );
  useEffect(() => {
    const timer = window.setInterval(() => setNow(Date.now()), 1000);
    return () => window.clearInterval(timer);
  }, []);
  const end = new Date(value);
  const seconds = Math.ceil((end.getTime() - now) / 1000);

  return (
    <>
      <time dateTime={value}>{dateTime.format(end)}</time>
      {seconds > 0 && (
        <>
          {" · "}
          {seconds < 60
            ? relative.format(seconds, "second")
            : relative.format(Math.ceil(seconds / 60), "minute")}
        </>
      )}
    </>
  );
}

export function TaskOverview({
  snapshot,
  active,
  dateTime,
  locale,
  t,
}: {
  snapshot: Snapshot;
  active: boolean;
  dateTime: Intl.DateTimeFormat;
  locale: string;
  t: Translate;
}) {
  const session = snapshot.session;
  let status = t(`session.${session?.state ?? "inactive"}`);
  if (session?.reason) status = t(`reason.${session.reason}`);
  else if (session?.approval) status = t("session.approval");

  return (
    <PanelSection title={t("session.title")}>
      <Facts
        values={[
          [t("host.name"), snapshot.host.hostname],
          [t("session.status"), status],
          [
            t("operation.current"),
            session?.operation && t(`operation.${session.operation.tool}`),
          ],
          [
            t("session.expires"),
            active && session ? (
              <LeaseExpiry
                value={session.expiresAt}
                locale={locale}
                dateTime={dateTime}
              />
            ) : undefined,
          ],
        ]}
      />
      {!snapshot.configured && (
        <Callout kind="warning">{t("host.setup")}</Callout>
      )}
    </PanelSection>
  );
}

export function ReceiptNotice({
  value,
  t,
}: {
  value: Snapshot["receipts"];
  t: Translate;
}) {
  const remaining = remainingReceiptBudget(
    {
      ...LIMITS,
      maxRecords: projectNumber(value.maxRecords),
      maxBytes: projectNumber(value.maxBytes),
    },
    {
      records: BigInt(projectNumber(value.records)),
      bytes: BigInt(projectNumber(value.bytes)),
    },
  );
  const full = remaining.records <= 0n || remaining.inputBytes <= 0n;
  if (
    !full &&
    remaining.records > 1n &&
    remaining.inputBytes >= BigInt(LIMITS.maxInputBytes)
  )
    return null;

  return (
    <Callout kind="warning">
      {t(full ? "receipts.full" : "receipts.limited")}
    </Callout>
  );
}

export function TechnicalDetails({
  snapshot,
  active,
  dateTime,
  locale,
  t,
}: {
  snapshot: Snapshot;
  active: boolean;
  dateTime: Intl.DateTimeFormat;
  locale: string;
  t: Translate;
}) {
  const session = snapshot.session;
  const operation = session?.operation;
  return (
    <Disclosure>
      <Disclosure.Heading>
        <Disclosure.Trigger>
          {t("details.title")}
          <Disclosure.Indicator />
        </Disclosure.Trigger>
      </Disclosure.Heading>
      <Disclosure.Content>
        <Disclosure.Body>
          <RecordGroup>
            <Facts
              values={[
                [
                  t("host.platform"),
                  `${snapshot.host.platform} / ${snapshot.host.arch}`,
                ],
                [
                  t("host.configuration"),
                  t(snapshot.configured ? "host.configured" : "host.missing"),
                ],
                [t("session.id"), session?.id],
                [t("session.worker"), session?.workerId],
                [t("session.surface"), session?.surfaceDigest],
                [
                  t("session.opened"),
                  session && dateTime.format(new Date(session.openedAt)),
                ],
                [
                  t("session.expires"),
                  !active && session
                    ? dateTime.format(new Date(session.expiresAt))
                    : undefined,
                ],
                [t("operation.id"), operation?.id],
                [
                  t("operation.started"),
                  operation && dateTime.format(new Date(operation.startedAt)),
                ],
              ]}
            />
            <Metadata>{t("host.scope")}</Metadata>
            {active && <Metadata>{t("close.help")}</Metadata>}
            <ReceiptCapacity value={snapshot.receipts} locale={locale} t={t} />
          </RecordGroup>
        </Disclosure.Body>
      </Disclosure.Content>
    </Disclosure>
  );
}

export function LeaseForm({
  value,
  invalid,
  disabled,
  onChange,
  onOpen,
  t,
}: {
  value: string;
  invalid: boolean;
  disabled: boolean;
  onChange(value: string): void;
  onOpen(): void;
  t: Translate;
}) {
  return (
    <PanelSection title={t("open.title")} description={t("open.help")}>
      <FormRow>
        <FormField label={t("open.lease")}>
          <Input
            value={value}
            inputMode="numeric"
            onChange={(event) => {
              onChange(event.target.value);
            }}
            disabled={disabled}
            aria-invalid={invalid || undefined}
          />
        </FormField>
      </FormRow>
      {invalid && (
        <p role="alert">
          {t("open.invalid", {
            minimum: String(LIMITS.minLeaseSeconds),
            maximum: String(LIMITS.maxLeaseSeconds),
          })}
        </p>
      )}
      <FormActions label={t("open.title")}>
        <Button variant="primary" disabled={disabled} onClick={onOpen}>
          {t("open.action")}
        </Button>
      </FormActions>
    </PanelSection>
  );
}
