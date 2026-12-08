import { useMemo } from "react";
import { type Translate } from "@flame/component-sdk";
import { projectNumber } from "@frame/sdk/json";
import {
  Button,
  Callout,
  Facts,
  FormActions,
  FormField,
  FormRow,
  Metadata,
  PanelSection,
  Input,
  Chip,
} from "@flame/ui";
import type { Snapshot } from "./types";
import { LIMITS } from "../contracts/limits";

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

export function HostDetails({
  snapshot,
  locale,
  t,
}: {
  snapshot: Snapshot;
  locale: string;
  t: Translate;
}) {
  return (
    <>
      <PanelSection title={t("host.title")}>
        <Facts
          values={[
            [t("host.name"), snapshot.host.hostname],
            [
              t("host.platform"),
              `${snapshot.host.platform} / ${snapshot.host.arch}`,
            ],
            [
              t("host.configuration"),
              t(snapshot.configured ? "host.configured" : "host.missing"),
            ],
          ]}
        />
        <Metadata>{t("host.scope")}</Metadata>
        {!snapshot.configured && (
          <Callout kind="warning">{t("host.setup")}</Callout>
        )}
      </PanelSection>
      <ReceiptCapacity value={snapshot.receipts} locale={locale} t={t} />
    </>
  );
}

export function SessionDetails({
  session,
  active,
  dateTime,
  t,
}: {
  session: NonNullable<Snapshot["session"]>;
  active: boolean;
  dateTime: Intl.DateTimeFormat;
  t: Translate;
}) {
  return (
    <PanelSection
      title={t("session.title")}
      actions={
        <Chip
          color={
            session.state === "faulted"
              ? "danger"
              : session.state === "ready"
                ? "success"
                : "default"
          }
        >
          {t(`session.${session.state}`)}
        </Chip>
      }
    >
      <Facts
        values={[
          [t("session.id"), session.id],
          [t("session.worker"), session.workerId],
          [t("session.opened"), dateTime.format(new Date(session.openedAt))],
          [t("session.expires"), dateTime.format(new Date(session.expiresAt))],
          [t("session.surface"), session.surfaceDigest],
          [
            t("session.reason"),
            session.reason ? t(`reason.${session.reason}`) : undefined,
          ],
        ]}
      />
      {session.operation && (
        <Callout kind="note">
          <Facts
            values={[
              [t("operation.id"), session.operation.id],
              [t("execute.tool"), session.operation.tool],
              [
                t("operation.started"),
                dateTime.format(new Date(session.operation.startedAt)),
              ],
            ]}
          />
        </Callout>
      )}
      {active && <Metadata>{t("close.help")}</Metadata>}
    </PanelSection>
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
