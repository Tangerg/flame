import * as stylex from "@stylexjs/stylex";
import { useEffect, useRef, useState } from "react";
import type { CSSProperties } from "react";
import {
  failureText,
  type bindOperations,
  type useTranslator,
} from "@flame/component-sdk";
import { projectNumber } from "@frame/sdk/json";
import {
  Button,
  Disclosure,
  FormActions,
  FormField,
  Metadata,
  TextArea,
  vocab,
  Input,
} from "@flame/ui";
import type {
  MethodInputs,
  MethodOutputs,
} from "../package/io.github.tangerg.flame/contracts/methods.generated";
import type { readMaterial } from "./operations";
import type { Citation } from "./researchTarget";

const readTable = "flame.knowledgebase/read-table.v1";
type Table = MethodOutputs[typeof readTable];
type Material = MethodOutputs[typeof readMaterial]["document"];
const cellStyle: CSSProperties = {
  padding: "4px 8px",
  textAlign: "start",
  whiteSpace: "nowrap",
};

export function MaterialTable({
  operations,
  project,
  material,
  canCite,
  onCite,
  t,
}: {
  operations: ReturnType<typeof bindOperations<MethodInputs, MethodOutputs>>;
  project: string;
  material?: Material;
  canCite: boolean;
  onCite: (citation: Citation) => void;
  t: ReturnType<typeof useTranslator>;
}) {
  const [heading, setHeading] = useState("");
  const [lines, setLines] = useState("");
  const [result, setResult] = useState<Table>();
  const [error, setError] = useState<string>();
  const [busy, setBusy] = useState(false);
  const request = useRef<AbortController>(null);
  useEffect(() => () => request.current?.abort(), []);

  if (!material) return null;
  const query = async () => {
    const header = /^([1-9]\d*):([1-9]\d*)$/.exec(heading.trim());
    if (!header) {
      setError(t("tableSelection"));
      return;
    }
    const ranges: MethodInputs[typeof readTable]["ranges"] = [];
    for (const line of lines.trim().split(/\r?\n/)) {
      const range = /^([1-9]\d*):([1-9]\d*)-([1-9]\d*)$/.exec(line.trim());
      if (!range) {
        setError(t("tableSelection"));
        return;
      }
      ranges.push({
        page: Number(range[1]),
        firstLine: Number(range[2]),
        lastLine: Number(range[3]),
      });
    }
    const reader = new AbortController();
    request.current = reader;
    setError(undefined);
    setResult(undefined);
    setBusy(true);
    try {
      const table = await operations.query(
        readTable,
        {
          project,
          id: material.id,
          revision: material.revision,
          header: { page: Number(header[1]), line: Number(header[2]) },
          ranges,
        },
        reader.signal,
      );
      if (!reader.signal.aborted) setResult(table);
    } catch (failure) {
      if (!reader.signal.aborted) setError(failureText(failure));
    } finally {
      if (!reader.signal.aborted) setBusy(false);
    }
  };
  const table =
    result &&
    projectNumber(result.document.revision) === projectNumber(material.revision)
      ? result
      : undefined;

  return (
    <Disclosure>
      <Disclosure.Heading>
        <Disclosure.Trigger>
          {t("tableTitle")}
          <Disclosure.Indicator />
        </Disclosure.Trigger>
      </Disclosure.Heading>
      <Disclosure.Content>
        <Disclosure.Body>
          <FormField label={t("tableHeader")}>
            <Input
              value={heading}
              placeholder="1:3"
              onChange={(event) => {
                setHeading(event.target.value);
                setResult(undefined);
              }}
              disabled={busy}
            />
          </FormField>
          <FormField label={t("tableRanges")}>
            <TextArea
              value={lines}
              placeholder={"1:4-8\n2:2-6"}
              onChange={(event) => {
                setLines(event.target.value);
                setResult(undefined);
              }}
              disabled={busy}
              {...stylex.props(vocab.autosize)}
            />
          </FormField>
          <FormActions label={t("tableTitle")}>
            <Button
              disabled={busy || !heading.trim() || !lines.trim()}
              onClick={() => void query()}
              variant="ghost"
            >
              {t("tableRead")}
            </Button>
          </FormActions>
          {error && <p role="alert">{error}</p>}
          {table && (
            <>
              {table.rows.length > 0 && (
                <div
                  role="region"
                  tabIndex={0}
                  aria-label={t("tableTitle")}
                  style={{ overflowX: "auto" }}
                >
                  <table style={{ width: "100%", borderCollapse: "collapse" }}>
                    <thead>
                      <tr>
                        <th scope="col" style={cellStyle}>
                          {t("tablePosition")}
                        </th>
                        {table.header.map((cell) => (
                          <th
                            scope="col"
                            style={cellStyle}
                            key={projectNumber(cell.firstColumn)}
                          >
                            {cell.text}
                          </th>
                        ))}
                      </tr>
                    </thead>
                    <tbody>
                      {table.rows.map((row) => (
                        <tr key={`${row.page}:${row.line}`}>
                          <th scope="row" style={cellStyle}>
                            {String(row.page)}:{String(row.line)}
                          </th>
                          {row.cells.map((cell, index) => (
                            <td
                              key={projectNumber(cell.firstColumn)}
                              style={cellStyle}
                            >
                              <Button
                                size="sm"
                                variant="ghost"
                                aria-label={t("tableCite", {
                                  column: table.header[index]?.text ?? "",
                                  value: cell.text,
                                })}
                                disabled={!canCite}
                                onClick={() =>
                                  onCite({
                                    documentId: table.document.id,
                                    revision: table.document.revision,
                                    page: row.page,
                                    firstLine: row.line,
                                    lastLine: row.line,
                                    firstColumn: cell.firstColumn,
                                    lastColumn: cell.lastColumn,
                                  })
                                }
                              >
                                {cell.text}
                              </Button>
                            </td>
                          ))}
                        </tr>
                      ))}
                    </tbody>
                  </table>
                </div>
              )}
              {table.rows.length === 0 && (
                <Metadata>{t("tableEmpty")}</Metadata>
              )}
              {table.gaps.map((gap) => (
                <Metadata key={`${gap.page}:${gap.firstLine}`}>
                  {String(gap.page)}:{String(gap.firstLine)}–
                  {String(gap.lastLine)} ·{" "}
                  {t(
                    gap.kind === "empty_range"
                      ? "tableNoText"
                      : "tableColumnCount",
                  )}
                </Metadata>
              ))}
            </>
          )}
        </Disclosure.Body>
      </Disclosure.Content>
    </Disclosure>
  );
}
