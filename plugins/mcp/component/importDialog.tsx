import * as stylex from "@stylexjs/stylex";
import { useMemo, useState, useSyncExternalStore } from "react";
import type { WorkbenchContext, Translate } from "@flame/component-sdk";
import {
  FormDialog,
  FormField,
  FormSection,
  TextArea,
  vocab,
  type FormDialogProps,
} from "@flame/ui";
import {
  McpImportError,
  type McpImportIssue,
  parseMcpImport,
  type LaunchSelection,
} from "./import";
import { LaunchPicker } from "./launch";
import { IMPORT, type MCPSettings } from "./settings";
import { CommandFeedback } from "./feedback";
const EXAMPLE = JSON.stringify(
  {
    mcpServers: {
      "my-server": { type: "http", url: "https://example.com/mcp" },
    },
  },
  null,
  2,
);
const ISSUE_KEYS: Record<McpImportIssue["kind"], string> = {
  json: "mcp.import.invalidJson",
  shape: "mcp.import.invalidShape",
  empty: "mcp.import.empty",
  name: "mcp.import.invalidName",
  headerConflict: "mcp.import.headerConflict",
  unsupportedTransport: "mcp.import.unsupportedTransport",
  transport: "mcp.import.missingTransport",
  command: "mcp.import.missingCommand",
  launch: "mcp.import.launch",
  url: "mcp.import.missingUrl",
  timeout: "mcp.import.invalidTimeout",
};
export function ImportDialog({
  context,
  settings,
  finalFocus,
  t,
  onDone,
  onClose,
}: {
  context: WorkbenchContext;
  settings: MCPSettings;
  finalFocus: FormDialogProps["finalFocus"];
  t: Translate;
  onDone(count: number): void;
  onClose(): void;
}) {
  const {
    importText: text,
    importProgress: progress,
    commands,
  } = useSyncExternalStore(settings.subscribe, settings.getSnapshot);
  const command = commands.get(IMPORT);
  const isBusy = command !== undefined;
  const [issue, setIssue] = useState<McpImportIssue>();
  const [selections, setSelections] = useState(
    new Map<string, LaunchSelection>(),
  );
  const programs = useMemo(() => {
    try {
      return parseMcpImport(text).filter((item) => item.process);
    } catch (error) {
      if (error instanceof McpImportError) return [];
      throw error;
    }
  }, [text]);

  const write = (next: string) => {
    setIssue(undefined);
    setSelections(new Map());
    settings.setImportText(context, next);
  };
  const settle = () => onDone(parseMcpImport(text).length);
  const submit = async () => {
    setIssue(undefined);
    try {
      if (await settings.importServers(context, selections)) settle();
    } catch (error) {
      if (context.signal.aborted) return;
      if (!(error instanceof McpImportError)) throw error;
      setIssue(error.issue);
    }
  };
  const refusal = issue && t(ISSUE_KEYS[issue.kind], { ...issue });
  return (
    <FormDialog
      open
      size="lg"
      title={t("mcp.import")}
      feedback={
        <CommandFeedback
          context={context}
          settings={settings}
          resource={IMPORT}
          refusalTitle={
            progress?.completed
              ? t("mcp.import.partial", {
                  count: progress.completed,
                  total: progress.total,
                })
              : undefined
          }
          t={t}
          onSettled={settle}
        />
      }
      submitLabel={t("mcp.import.confirm")}
      cancelLabel={t("common.cancel")}
      isPending={command?.phase === "running"}
      disabled={isBusy || !text.trim()}
      finalFocus={finalFocus}
      onSubmit={() => void submit()}
      onClose={onClose}
    >
      <FormField error={issue?.kind !== "launch" && refusal}>
        <TextArea
          aria-label={t("mcp.import.config")}
          value={text}
          onChange={(event) => write(event.target.value)}
          rows={10}
          placeholder={EXAMPLE}
          disabled={isBusy}
          spellCheck={false}
          autoCorrect="off"
          autoCapitalize="none"
          {...stylex.props(vocab.mono)}
        />
      </FormField>
      {programs.map(({ name, process }) => (
        <FormSection
          key={name}
          title={name}
          description={[process?.command, process?.directory]
            .filter(Boolean)
            .join(" · ")}
        >
          <LaunchPicker
            context={context}
            settings={settings}
            t={t}
            selection={selections.get(name) ?? {}}
            error={issue?.kind === "launch" && issue.server === name && refusal}
            disabled={isBusy || !!progress?.completed}
            onChange={(choice) => {
              setIssue(undefined);
              settings.setImportText(context, text);
              setSelections((previous) => new Map(previous).set(name, choice));
            }}
          />
        </FormSection>
      ))}
    </FormDialog>
  );
}
