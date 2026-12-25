import { projectNumber, type JSONNumber } from "@frame/sdk/json";
import { Facts, formatBytes, formatMoment, Metadata } from "@flame/ui";
import { TechnicalDetails } from "./result";
import type { Snapshot } from "./types";
import type { View } from "./useComputer";

/** What identifies the control, and how much its log has recorded. */
export function ControlDetails({
  snapshot: { host, receipts, session },
  view: { locale, t },
}: {
  snapshot: Snapshot;
  view: View;
}) {
  const count = (value: JSONNumber) =>
    new Intl.NumberFormat(locale).format(projectNumber(value));
  const size = (value: JSONNumber) => formatBytes(locale, projectNumber(value));
  const time = (at: string | undefined) =>
    at && <time dateTime={at}>{formatMoment(locale, at, "second")}</time>;
  return (
    <TechnicalDetails t={t}>
      <Facts
        layout="rows"
        values={[
          [t("tech.system"), `${host.platform} / ${host.arch}`],
          [t("tech.control"), session?.id],
          [t("tech.worker"), session?.workerId],
          [t("tech.surface"), session?.surfaceDigest],
          [t("tech.start"), time(session?.openedAt)],
          [t("tech.end"), time(session?.expiresAt)],
          [t("tech.operation"), session?.operation?.id],
          [
            t("log.records"),
            `${count(receipts.records)} / ${count(receipts.maxRecords)}`,
          ],
          [
            t("log.size"),
            `${size(receipts.bytes)} / ${size(receipts.maxBytes)}`,
          ],
          [t("log.pending"), count(receipts.pending)],
        ]}
      />
      <Metadata>{t("log.help")}</Metadata>
    </TechnicalDetails>
  );
}
