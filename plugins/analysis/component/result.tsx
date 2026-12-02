import { projectNumber } from "@frame/sdk/json";
import type { CSSProperties } from "react";
import type { Translate } from "@flame/component-sdk";
import {
  Disclosure,
  FormField,
  Metadata,
  PanelSection,
  ScrollRegion,
  TextField,
} from "@flame/ui";
import * as token from "@flame/ui/tokens.stylex";
import type { MethodOutputs } from "../package/io.github.tangerg.flame/contracts/methods.generated";

type View = MethodOutputs["flame.analysis/read-sales-result.v1"];
const columns = [
  ["counts", "rows"],
  ["revenue", "revenue"],
  ["refund", "refund"],
  ["cost", "cost"],
  ["scenarioCost", "scenarioCost"],
  ["margin", "scenarioMargin"],
] as const;
const amountStyle: CSSProperties = {
  padding: `${token.space.s2} ${token.space.s3}`,
  textAlign: "end",
  whiteSpace: "nowrap",
  fontVariantNumeric: "tabular-nums",
};
const monthStyle: CSSProperties = {
  ...amountStyle,
  textAlign: "start",
  position: "sticky",
  insetInlineStart: 0,
  backgroundColor: token.surface.canvas,
  zIndex: 1,
};
const totalStyle: CSSProperties = {
  borderBlockStart: `1px solid ${token.surface.divider}`,
  fontWeight: token.weight.medium,
};

export function SalesResult({
  view,
  project,
  installation,
  locale,
  draft,
  t,
}: {
  view: View;
  project: string;
  installation: string;
  locale: string;
  draft: number;
  t: Translate;
}) {
  const { result, current } = view;
  const matchesDraft =
    draft === projectNumber(result.parameters.costBasisPoints);
  const usd = new Intl.NumberFormat(locale, {
    currency: "USD",
    style: "currency",
  });
  const amounts = (record: View["result"]["totals"], total = false) =>
    columns.map(([label, key]) => (
      <td key={label} style={total ? { ...amountStyle, ...totalStyle } : amountStyle}>
        {key === "rows"
          ? projectNumber(record[key]).toLocaleString(locale)
          : usd.format(projectNumber(record[key]) / 100)}
      </td>
    ));
  const limit = Math.max(
    1,
    ...result.months.map((item) =>
      Math.abs(projectNumber(item.scenarioMargin)),
    ),
  );
  return (
    <PanelSection
      title={t(!current ? "historical" : matchesDraft ? "current" : "draft")}
    >
      <Metadata>
        {result.dataset.filename} · v{String(result.dataset.revision)} ·{" "}
        {String(result.parameters.costBasisPoints)}
      </Metadata>
      <ScrollRegion label={t("resultList")}>
        <table style={{ width: "100%", borderCollapse: "separate", borderSpacing: 0 }}>
          <caption className="sr-only">{t("resultList")}</caption>
          <thead>
            <tr>
              <th scope="col" style={monthStyle}>
                {t("month")}
              </th>
              {columns.map(([label]) => (
                <th key={label} scope="col" style={amountStyle}>
                  {t(label)}
                </th>
              ))}
            </tr>
          </thead>
          <tbody>
            {result.months.map((item) => (
              <tr key={item.month}>
                <th scope="row" style={monthStyle}>
                  {item.month}
                </th>
                {amounts(item)}
              </tr>
            ))}
          </tbody>
          <tfoot>
            <tr>
              <th scope="row" style={{ ...monthStyle, ...totalStyle }}>
                {t("total")}
              </th>
              {amounts(result.totals, true)}
            </tr>
          </tfoot>
        </table>
      </ScrollRegion>
      <Disclosure title={t("margin")}>
        {result.months.map((item) => {
          const margin = projectNumber(item.scenarioMargin);
          return (
            <div key={item.month}>
              <Metadata>
                {item.month} · {usd.format(margin / 100)}
              </Metadata>
              <div
                aria-hidden="true"
                style={{
                  position: "relative",
                  height: 6,
                  marginBlockEnd: 6,
                  color: "inherit",
                }}
              >
                <div
                  style={{
                    position: "absolute",
                    height: "100%",
                    left: "50%",
                    borderInlineStart: "1px solid currentColor",
                  }}
                />
                <div
                  style={{
                    position: "absolute",
                    width: `${(Math.abs(margin) / limit) * 50}%`,
                    ...(margin < 0 ? { right: "50%" } : { left: "50%" }),
                    height: "100%",
                    backgroundColor: "currentColor",
                    opacity: margin < 0 ? 0.45 : 0.75,
                  }}
                />
              </div>
            </div>
          );
        })}
      </Disclosure>
      <Disclosure title={t("definition")}>
        <Metadata>
          {result.definition.engine} · {result.definition.units}
        </Metadata>
        <Metadata>SHA-256 {result.dataset.sha256}</Metadata>
        <p>{result.definition.rounding}</p>
        <p>{result.definition.excluded}</p>
        <pre style={{ whiteSpace: "pre-wrap" }}>{result.definition.sql}</pre>
      </Disclosure>
      {current && matchesDraft && (
        <>
          <FormField label={t("source")}>
            <TextField
              readOnly
              value={JSON.stringify({
                installationId: installation,
                project,
                resultId: result.id,
              })}
            />
          </FormField>
          <Metadata>{t("useReference")}</Metadata>
        </>
      )}
    </PanelSection>
  );
}
