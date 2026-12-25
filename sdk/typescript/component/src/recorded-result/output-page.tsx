import * as token from "@flame/ui/tokens.stylex";
import { useRef, useState, type CSSProperties, type ReactNode } from "react";
import { Panel, type ReadingListHandle, Toolbar } from "@flame/ui";
import {
  OutputActions,
  OutputCommand,
  OutputFind,
  OutputLines,
  type OutputSearch,
} from "./output-lines";
import type { TerminalLine } from "./terminal-text";
import { useReaderTranslator } from "./translate";

const pageInset = `calc(${token.layout.edgeGutter} - ${token.edge.focusInset})`;
const quiet: CSSProperties = {
  margin: 0,
  paddingInline: token.layout.edgeGutter,
  fontFamily: token.font.sans,
  fontSize: token.fontSize.uiSm,
  lineHeight: token.leading.body,
  color: token.color.muted,
};

/** The output of one command over a whole page. New lines are followed from its end. */
export function OutputPage({
  label,
  command,
  lines,
  status,
  actions,
  locale,
}: {
  label: string;
  /** Undefined while it is still being read, null where nobody knows it. */
  command: string | null | undefined;
  lines: readonly TerminalLine[];
  /** What there is to say after the last line. */
  status?: ReactNode;
  actions?: ReactNode;
  locale: string;
}) {
  const t = useReaderTranslator(locale);
  const reader = useRef<ReadingListHandle>(null);
  const [search, setSearch] = useState<OutputSearch | null>(null);
  const empty = lines.length === 0;
  return (
    <Panel
      edgeToEdge
      label={label}
      controls={
        <Toolbar
          label={t("output.actions")}
          actions={
            <>
              {actions}
              {!empty && (
                <OutputActions lines={lines} t={t}>
                  <OutputFind search={search} onSearch={setSearch} t={t} />
                </OutputActions>
              )}
            </>
          }
        >
          {command ? (
            <OutputCommand text={command} />
          ) : (
            command === null && label
          )}
        </Toolbar>
      }
    >
      {empty ? (
        <div role="status" style={quiet}>
          {status}
        </div>
      ) : (
        <OutputLines
          reader={reader}
          lines={lines}
          inset={pageInset}
          footer={
            <div
              role="status"
              style={{
                ...quiet,
                paddingInline: pageInset,
                paddingBlock: `${status ? token.space.s2 : 0} ${token.layout.edgeGutter}`,
              }}
            >
              {status}
            </div>
          }
          search={search}
          onSearch={setSearch}
          t={t}
        />
      )}
    </Panel>
  );
}
