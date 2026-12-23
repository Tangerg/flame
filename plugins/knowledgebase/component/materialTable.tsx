import * as stylex from "@stylexjs/stylex";
import { useEffect, useRef, useState } from "react";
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
  RecordGroup,
  Table,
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
type TableRead = MethodOutputs[typeof readTable];
type Material = MethodOutputs[typeof readMaterial]["document"];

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
  const [result, setResult] = useState<TableRead>();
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
          <RecordGroup>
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
                  <Table label={t("tableTitle")}>
                    <Table.Header>
                      <Table.Column isRowHeader>
                        {t("tablePosition")}
                      </Table.Column>
                      {table.header.map((cell) => (
                        <Table.Column key={projectNumber(cell.firstColumn)}>
                          {cell.text}
                        </Table.Column>
                      ))}
                    </Table.Header>
                    <Table.Body>
                      {table.rows.map((row) => (
                        <Table.Row key={`${row.page}:${row.line}`}>
                          <Table.RowHeader>
                            {String(row.page)}:{String(row.line)}
                          </Table.RowHeader>
                          {row.cells.map((cell, index) => (
                            <Table.Cell
                              key={projectNumber(cell.firstColumn)}
                              aria-label={t("tableCite", {
                                column: table.header[index]?.text ?? "",
                                value: cell.text,
                              })}
                              onClick={
                                canCite
                                  ? () =>
                                      onCite({
                                        documentId: table.document.id,
                                        revision: table.document.revision,
                                        page: row.page,
                                        firstLine: row.line,
                                        lastLine: row.line,
                                        firstColumn: cell.firstColumn,
                                        lastColumn: cell.lastColumn,
                                      })
                                  : undefined
                              }
                            >
                              {cell.text}
                            </Table.Cell>
                          ))}
                        </Table.Row>
                      ))}
                    </Table.Body>
                  </Table>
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
          </RecordGroup>
        </Disclosure.Body>
      </Disclosure.Content>
    </Disclosure>
  );
}
