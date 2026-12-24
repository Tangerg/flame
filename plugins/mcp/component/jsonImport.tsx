import * as stylex from "@stylexjs/stylex";
import {
  useEffect,
  useEffectEvent,
  useMemo,
  useState,
  useSyncExternalStore,
} from "react";
import type { WorkbenchContext, Translate } from "@flame/component-sdk";
import { FileBraces } from "@flame/icons/react";
import {
  Button,
  DialogPresence,
  FormDialog,
  FormField,
  FormSection,
  Icon,
  TextArea,
  vocab,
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
export function JsonImport({
  context,
  settings,
  t,
  onImported,
}: {
  context: WorkbenchContext;
  settings: MCPSettings;
  t: Translate;
  onImported(count: number): void;
}) {
  const {
    importText: text,
    importProgress: progress,
    commands,
  } = useSyncExternalStore(settings.subscribe, settings.getSnapshot);
  const command = commands.get(IMPORT);
  const busy = command !== undefined;
  const [open, setOpen] = useState(false);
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
  const hasPrograms = programs.length > 0;
  const loadPrograms = useEffectEvent(() => settings.readLaunch(context));
  useEffect(() => {
    if (open && hasPrograms) loadPrograms();
  }, [open, hasPrograms, settings, context.signal]);

  const write = (next: string) => {
    setIssue(undefined);
    setSelections(new Map());
    settings.setImportText(context, next);
  };
  const settle = () => {
    setOpen(false);
    onImported(parseMcpImport(text).length);
  };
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
    <>
      <Button
        variant="ghost"
        onClick={() => {
          // An import that stopped halfway goes on with its text.
          if (progress?.completed === progress?.total) write("");
          setOpen(true);
        }}
      >
        <Icon glyph={FileBraces} size="sm" />
        {t("mcp.import")}
      </Button>
      <DialogPresence>
        {open && (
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
            disabled={busy || !text.trim()}
            onSubmit={() => void submit()}
            onClose={() => setOpen(false)}
          >
            <FormField error={issue?.kind !== "launch" && refusal}>
              <TextArea
                aria-label={t("mcp.import.config")}
                value={text}
                onChange={(event) => write(event.target.value)}
                rows={10}
                placeholder={EXAMPLE}
                disabled={busy}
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
                  error={
                    issue?.kind === "launch" && issue.server === name && refusal
                  }
                  busy={busy || !!progress?.completed}
                  onChange={(choice) => {
                    setIssue(undefined);
                    settings.setImportText(context, text);
                    setSelections((previous) =>
                      new Map(previous).set(name, choice),
                    );
                  }}
                />
              </FormSection>
            ))}
          </FormDialog>
        )}
      </DialogPresence>
    </>
  );
}
