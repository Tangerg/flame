import type { Translate } from "@flame/component-sdk";
import {
  ListRow,
  LocationLinks,
  Metadata,
  PageLinks,
  pageRanges,
  RecordBody,
  RecordGroup,
  RecordMeta,
} from "@flame/ui";
import type { Inspection } from "../contracts/content";
import type { Check, RenderReport } from "../contracts/evidence";
import { Source } from "./provenance";
import { resolveCell } from "./sheets-grid";

type FindingsProps = { t: Translate } & (
  | { inspection: Inspection; onOpenCell?(id: string): void }
  | { render: RenderReport; locale: string; onPageChange(page: number): void }
);

type Finding = Pick<Check, "message" | "severity" | "location"> & {
  pages: number[];
  cells: Map<string, string>;
};

function previewPage(location: string | undefined, count: number) {
  const match = /^page:([1-9]\d*)$/.exec(location ?? "");
  if (!match) return;
  const page = Number(match[1]);
  if (page <= count) return page;
}

function findings(report: Inspection | RenderReport, t: Translate) {
  const rows = new Map<string, Finding>();
  const sheets =
    "items" in report && report.format === "xlsx"
      ? report.items.filter((item) => item.kind === "sheet")
      : [];
  for (const [index, check] of report.checks.entries()) {
    const { code, severity, location } = check;
    const key = `checks.result.${code}`;
    const text = t(key);
    const message = text === key ? check.message : text;
    const page =
      "pages" in report
        ? previewPage(location, report.pages.length)
        : undefined;
    const cell =
      location && sheets.length ? resolveCell({ sheets }, location) : undefined;
    const id =
      page || cell ? JSON.stringify([severity, code, message]) : String(index);
    const row: Finding = rows.get(id) ?? {
      message,
      severity,
      pages: [],
      cells: new Map(),
    };
    if (page) {
      row.pages.push(page);
    } else if (cell && location) {
      row.cells.set(location, `${cell.sheet.text}!${cell.ref}`);
    } else {
      row.location = location;
    }
    rows.set(id, row);
  }
  return rows;
}

export function Findings(props: FindingsProps) {
  const { t } = props;
  const report = "render" in props ? props.render : props.inspection;
  const { checks } = report;
  if (!checks.length) return <Metadata>{t("checks.none")}</Metadata>;
  const rows = findings(report, t);
  return (
    <RecordGroup variant="list" aria-label={t("checks.title")}>
      {[...rows].map(([id, { severity, message, location, pages, cells }]) => (
        <ListRow key={id}>
          {(severity !== "info" ||
            location ||
            pages.length > 0 ||
            cells.size > 0) && (
            <RecordMeta
              tone={
                severity === "error"
                  ? "danger"
                  : severity === "warning"
                    ? "warning"
                    : "default"
              }
            >
              {severity !== "info" && t(`severity.${severity}`)}
              {location && <bdi>{location}</bdi>}
              {cells.size > 0 && "inspection" in props && (
                <LocationLinks
                  label={t("checks.cells", { count: cells.size })}
                  items={Array.from(cells, ([id, label]) => ({ id, label }))}
                  disabled={!props.onOpenCell}
                  onOpen={(id) => props.onOpenCell?.(id)}
                />
              )}
              {pages.length > 0 && "render" in props && (
                <PageLinks
                  pages={pages}
                  locale={props.locale}
                  label={t("review.range", {
                    pages: pageRanges(pages, props.locale),
                  })}
                  pageLabel={(page) => t("common.page", { page })}
                  onPageChange={props.onPageChange}
                />
              )}
            </RecordMeta>
          )}
          <RecordBody>{message}</RecordBody>
        </ListRow>
      ))}
      <Source
        label={t("checks.original")}
        value={checks
          .map(({ code, location, message, severity }) =>
            [
              [severity, code, location].filter(Boolean).join(" · "),
              message,
            ].join("\n"),
          )
          .join("\n\n")}
      />
    </RecordGroup>
  );
}
