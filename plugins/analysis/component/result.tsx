import { projectNumber } from "@frame/sdk/json";
import type { CSSProperties } from "react";
import type { Translate } from "@flame/component-sdk";
import {
  ComparisonCell,
  ComparisonTable,
  Disclosure,
  FormField,
  Metadata,
  PanelSection,
  Input,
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
const totalStyle: CSSProperties = {
  borderBlockStart: `1px solid ${token.surface.separator}`,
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
      <ComparisonCell
        key={label}
        numeric
        style={total ? totalStyle : undefined}
      >
        {key === "rows"
          ? projectNumber(record[key]).toLocaleString(locale)
          : usd.format(projectNumber(record[key]) / 100)}
      </ComparisonCell>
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
      <ComparisonTable label={t("resultList")}>
        <thead>
          <tr>
            <ComparisonCell scope="col" leading>
              {t("month")}
            </ComparisonCell>
            {columns.map(([label]) => (
              <ComparisonCell key={label} scope="col" numeric>
                {t(label)}
              </ComparisonCell>
            ))}
          </tr>
        </thead>
        <tbody>
          {result.months.map((item) => (
            <tr key={item.month}>
              <ComparisonCell scope="row" leading>
                {item.month}
              </ComparisonCell>
              {amounts(item)}
            </tr>
          ))}
        </tbody>
        <tfoot>
          <tr>
            <ComparisonCell scope="row" leading style={totalStyle}>
              {t("total")}
            </ComparisonCell>
            {amounts(result.totals, true)}
          </tr>
        </tfoot>
      </ComparisonTable>
      <Disclosure>
        <Disclosure.Heading>
          <Disclosure.Trigger>
            {t("margin")}
            <Disclosure.Indicator />
          </Disclosure.Trigger>
        </Disclosure.Heading>
        <Disclosure.Content>
          <Disclosure.Body>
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
          </Disclosure.Body>
        </Disclosure.Content>
      </Disclosure>
      <Disclosure>
        <Disclosure.Heading>
          <Disclosure.Trigger>
            {t("definition")}
            <Disclosure.Indicator />
          </Disclosure.Trigger>
        </Disclosure.Heading>
        <Disclosure.Content>
          <Disclosure.Body>
            <Metadata>
              {result.definition.engine} · {result.definition.units}
            </Metadata>
            <Metadata>SHA-256 {result.dataset.sha256}</Metadata>
            <p>{result.definition.rounding}</p>
            <p>{result.definition.excluded}</p>
            <pre style={{ whiteSpace: "pre-wrap" }}>
              {result.definition.sql}
            </pre>
          </Disclosure.Body>
        </Disclosure.Content>
      </Disclosure>
      {current && matchesDraft && (
        <>
          <FormField label={t("source")}>
            <Input
              value={JSON.stringify({
                installationId: installation,
                project,
                resultId: result.id,
              })}
              readOnly
            />
          </FormField>
          <Metadata>{t("useReference")}</Metadata>
        </>
      )}
    </PanelSection>
  );
}
