import {
  parseContent,
  workbookContentSchema,
  type CellValue,
} from "../../contracts/content";
import { refusal } from "../refusal";
import { OfficePackage } from "./archive";
import { worksheetCells } from "./workbook";
import {
  cellAddress,
  cellDescription,
  sharedStrings,
  workbookSheets,
} from "./workbook-cells";
import {
  authoredWorkbookChartPart,
  withoutWorkbookChartCaches,
  workbookChartXML,
} from "./workbook-charts";
import {
  clearWorkbookCalculation,
  editWorksheet,
  type CellEdit,
} from "./workbook-editing";
import { parseXML } from "./xml";

const blank: CellValue = { type: "blank" };
const blankDescription = JSON.stringify(blank);

export function updateSalesWorkbook(
  bytes: Uint8Array,
  originalJSON: string,
  replacementJSON: string,
): Uint8Array {
  const original = parseContent(workbookContentSchema, originalJSON).sheets[0]!;
  const replacement = parseContent(workbookContentSchema, replacementJSON)
    .sheets[0]!;
  const archive = OfficePackage.open("xlsx", bytes);
  const sheet = workbookSheets(archive).find(
    ({ name }) => name === original.name,
  );
  if (!sheet)
    throw refusal(
      "publication_changed",
      "the generated sales worksheet is missing",
    );
  const chart = authoredWorkbookChartPart(archive, sheet.part, 0);
  const originalValues = new Map(
    original.cells.map(({ address, value }) => [address, value]),
  );
  const replacementValues = new Map(
    replacement.cells.map(({ address, value }) => [address, value]),
  );
  const originalChart = workbookChartXML(
    original.charts![0]!,
    sheet.name,
    originalValues,
    1,
  );
  if (
    !chart ||
    !archive.parts.has(chart) ||
    withoutWorkbookChartCaches(archive.xml(chart)) !==
      withoutWorkbookChartCaches(parseXML(Buffer.from(originalChart)))
  ) {
    throw refusal("publication_changed", "the generated sales chart changed");
  }

  const strings = sharedStrings(archive);
  const cells = worksheetCells(archive.xml(sheet.part));
  const numberStyles = new Map<number, string>();
  for (const cell of original.cells) {
    const style = cells.get(cell.address)?.attributes.s;
    if (cell.style?.numberFormat && style !== undefined) {
      const { column } = cellAddress(cell.address);
      if (!numberStyles.has(column)) numberStyles.set(column, style);
    }
  }
  const edits: CellEdit[] = [];
  const managed = new Set([
    ...originalValues.keys(),
    ...replacementValues.keys(),
  ]);
  for (const reference of managed) {
    const actual = cellDescription(cells.get(reference), strings);
    const before = JSON.stringify(originalValues.get(reference) ?? blank);
    if ((actual || blankDescription) !== before)
      throw refusal(
        "publication_changed",
        `generated sales cell ${reference} changed`,
      );
    const value = replacementValues.get(reference) ?? blank;
    if (JSON.stringify(value) === before) continue;
    const position = cellAddress(reference);
    edits.push({
      reference,
      position,
      expect: actual,
      value,
      newStyle: numberStyles.get(position.column),
    });
  }
  if (edits.length) {
    editWorksheet(archive, sheet.part, edits, strings);
    clearWorkbookCalculation(archive);
  }
  archive.setXML(
    chart,
    workbookChartXML(replacement.charts![0]!, sheet.name, replacementValues, 1),
  );
  return archive.save();
}
