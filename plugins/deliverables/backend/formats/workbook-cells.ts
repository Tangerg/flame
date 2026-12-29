import { attribute, namespaces, type XmlNode } from "./xml";
import { OfficePackage, relationshipTarget, MAIN_PARTS } from "./archive";
import type { CellValue } from "../../contracts/content";
import { parseJSON, projectNumber } from "@frame/sdk/json";

export interface CellAddress {
  column: number;
  row: number;
}
export interface CellRange {
  start: CellAddress;
  end: CellAddress;
}
export const xlsxBounds = { columns: 16384, rows: 1048576 } as const;
export function isSheetElement(node: XmlNode, local: string): boolean {
  return node.uri === namespaces.sheet && node.local === local;
}
export function cellAddress(value: string): CellAddress {
  const match = /^([A-Z]{1,3})([1-9][0-9]{0,6})$/u.exec(value);
  if (!match) throw new Error("invalid spreadsheet cell address");
  let column = 0;
  for (const letter of match[1]!) {
    column = column * 26 + letter.charCodeAt(0) - 64;
  }
  const row = Number(match[2]);
  if (column > xlsxBounds.columns || row > xlsxBounds.rows) {
    throw new Error("spreadsheet cell is outside XLSX dimensions");
  }
  return { column, row };
}
export function addressName(column: number, row: number): string {
  let name = "";
  while (column > 0) {
    column--;
    name = String.fromCharCode(65 + (column % 26)) + name;
    column = Math.floor(column / 26);
  }
  return `${name}${row}`;
}
export function cellRange(value: string): CellRange {
  const [first, last] = value.split(":");
  const start = cellAddress(first!);
  const end = cellAddress(last!);
  if (start.column > end.column || start.row > end.row) {
    throw new Error("spreadsheet range bounds are reversed");
  }
  return { start, end };
}
export function rangeContains(range: CellRange, point: CellAddress): boolean {
  return (
    point.row >= range.start.row &&
    point.row <= range.end.row &&
    point.column >= range.start.column &&
    point.column <= range.end.column
  );
}
export function rangeAddresses(value: string, maximum = 50_000): string[] {
  const { start, end } = cellRange(value);
  if ((end.row - start.row + 1) * (end.column - start.column + 1) > maximum) {
    throw new Error("spreadsheet range exceeds the supported cell count");
  }
  const result = [];
  for (let row = start.row; row <= end.row; row++) {
    for (let column = start.column; column <= end.column; column++) {
      result.push(addressName(column, row));
    }
  }
  return result;
}
// SpreadsheetML string items (CT_Rst) keep body text in direct <t> elements or
// rich-text runs; <rPh> phonetic hints and <phoneticPr> are metadata, never text.
function stringItemText(item: XmlNode): string {
  return item.children
    .map((child) => {
      if (child.uri !== namespaces.sheet) return "";
      if (child.local === "t") return child.text;
      if (child.local !== "r") return "";
      return child.children
        .filter((run) => isSheetElement(run, "t"))
        .map((run) => run.text)
        .join("");
    })
    .join("");
}

export function sharedStrings(archive: OfficePackage): string[] {
  if (!archive.parts.has("xl/sharedStrings.xml")) return [];
  return archive
    .xml("xl/sharedStrings.xml")
    .root.children.filter((node) => isSheetElement(node, "si"))
    .map(stringItemText);
}
export function cellDescription(
  cell: XmlNode | undefined,
  strings: string[],
): string {
  if (!cell) return "";
  const formula = cell.children.find((node) => isSheetElement(node, "f"));
  if (formula) {
    if (formula.attributes.t === "shared" && !formula.text) {
      return JSON.stringify({ type: "formula", shared: formula.attributes.si });
    }
    return JSON.stringify({ type: "formula", value: `=${formula.text}` });
  }
  return JSON.stringify(cellValue(cell, strings));
}

type CellProjection =
  | Exclude<CellValue, { type: "formula" }>
  | { type: "error"; value: string }
  | { type: "number"; value: string; representation: "native_decimal" };

function booleanCell(value: string | undefined): CellProjection {
  if (value !== "0" && value !== "1") {
    throw new Error("invalid spreadsheet boolean value");
  }
  return { type: "boolean", value: value === "1" };
}

function numberOrBlankCell(value: string | undefined): CellProjection {
  return value === undefined || value === ""
    ? { type: "blank" }
    : numericCell(value);
}

export function cellValue(cell: XmlNode, strings: string[]): CellProjection {
  const value = cell.children.find((node) => isSheetElement(node, "v"))?.text;
  switch (cell.attributes.t) {
    case "inlineStr": {
      const inline = cell.children.find((node) => isSheetElement(node, "is"));
      if (!inline) throw new Error("inline string cell has no string content");
      return { type: "string", value: stringItemText(inline) };
    }
    case "s":
      return { type: "string", value: sharedString(value, strings) };
    case "b":
      return booleanCell(value);
    case "e":
      return { type: "error", value: value ?? "" };
    case "str":
    case "d":
      return { type: "string", value: value ?? "" };
    case undefined:
    case "n":
      return numberOrBlankCell(value);
    default:
      throw new Error("unsupported spreadsheet cell value type");
  }
}

function sharedString(index: string | undefined, strings: string[]): string {
  const value =
    index && /^(?:0|[1-9][0-9]*)$/u.test(index)
      ? strings[Number(index)]
      : undefined;
  if (value === undefined) {
    throw new Error("spreadsheet references a missing shared string");
  }
  return value;
}

// A decimal that JSON cannot carry exactly keeps its native spreadsheet text.
function numericCell(value: string): CellProjection {
  if (
    !/^[+-]?(?:[0-9]+(?:\.[0-9]*)?|\.[0-9]+)(?:[eE][+-]?[0-9]+)?$/u.test(
      value,
    ) ||
    !Number.isFinite(Number(value))
  ) {
    throw new Error("invalid numeric spreadsheet cell");
  }
  try {
    return { type: "number", value: projectNumber(parseJSON(value)) };
  } catch (error) {
    if (!(
      error instanceof SyntaxError ||
      error instanceof RangeError ||
      error instanceof TypeError
    )) {
      throw error;
    }
    return { type: "number", value, representation: "native_decimal" };
  }
}

export function workbookSheets(
  archive: OfficePackage,
): Array<{ name: string; part: string }> {
  const workbook = archive.xml(MAIN_PARTS.xlsx);
  const relationships = archive.xml("xl/_rels/workbook.xml.rels").root.children;
  const result: Array<{ name: string; part: string }> = [];
  for (const sheet of workbook.nodes.filter((node) =>
    isSheetElement(node, "sheet"),
  )) {
    const relation = relationships.find(
      (candidate) =>
        candidate.attributes.Id ===
        attribute(sheet, namespaces.officeRelationships, "id"),
    );
    if (
      !relation ||
      !relation.attributes.Type?.endsWith("/worksheet") ||
      !sheet.attributes.name
    ) {
      throw new Error("workbook contains an unsupported sheet relationship");
    }
    const part = relationshipTarget(
      MAIN_PARTS.xlsx,
      relation.attributes.Target!,
    );
    if (
      result.some(
        (entry) =>
          entry.part === part ||
          entry.name.toLocaleLowerCase("en-US") ===
            sheet.attributes.name!.toLocaleLowerCase("en-US"),
      )
    ) {
      throw new Error("duplicate worksheet identity");
    }
    result.push({ name: sheet.attributes.name, part });
  }
  return result;
}
