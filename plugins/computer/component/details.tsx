import { Facts, formatMoment } from "@flame/ui";
import { TechnicalDetails } from "./result";
import type { Snapshot } from "./types";
import type { View } from "./useComputer";

/** What identifies the control. */
export function ControlDetails({
  snapshot: { host, session },
  view: { locale, t },
}: {
  snapshot: Snapshot;
  view: View;
}) {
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
        ]}
      />
    </TechnicalDetails>
  );
}
