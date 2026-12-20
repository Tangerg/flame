import * as stylex from "@stylexjs/stylex";
import {
  useEffect,
  useEffectEvent,
  useId,
  useMemo,
  useLayoutEffect,
  useRef,
  useState,
  useSyncExternalStore,
} from "react";
import {
  failureText,
  type ComponentContext,
  type Translate,
} from "@flame/component-sdk";
import * as token from "@flame/ui/tokens.stylex";
import { FileBraces } from "@flame/icons/react";
import { Button, Icon, RecordBody, TextArea, vocab, Modal } from "@flame/ui";
import {
  McpImportError,
  type McpImportIssue,
  parseMcpImport,
  type LaunchSelection,
} from "./import";
import { LaunchPicker } from "./launch";
import { IMPORT, type MCPSettings } from "./settings";
import { CommandFeedback } from "./feedback";
const editorStyle = {
  maxHeight: "100%",
  minHeight: `calc(1lh + ${token.space.s4} + ${token.edge.control} * 2)`,
} as const;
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
}: {
  context: ComponentContext;
  settings: MCPSettings;
  t: Translate;
}) {
  const state = useSyncExternalStore(settings.subscribe, settings.getSnapshot);
  const [open, setOpen] = useState(false);
  const [error, setError] = useState<{ invalid: boolean; text: string }>();
  const field = useRef<HTMLTextAreaElement>(null);
  const errorRef = useRef<HTMLDivElement>(null);
  const errorId = useId();
  const command = state.commands.get(IMPORT);
  const busy = command !== undefined;
  const [selections, setSelections] = useState(
    new Map<string, LaunchSelection>(),
  );
  const programs = useMemo(() => {
    try {
      return parseMcpImport(state.importText).filter((item) => item.process);
    } catch (error) {
      if (error instanceof McpImportError) return [];
      throw error;
    }
  }, [state.importText]);
  const hasPrograms = programs.length > 0;
  const loadPrograms = useEffectEvent(() => settings.readLaunch(context));
  useEffect(() => {
    if (open && hasPrograms) loadPrograms();
  }, [open, hasPrograms, settings, context.signal]);
  const progress = state.importProgress;
  const completed =
    progress !== undefined && progress.completed === progress.total;
  useLayoutEffect(() => {
    if (error) errorRef.current?.scrollIntoView({ block: "nearest" });
  }, [error]);
  const onImport = async () => {
    setError(undefined);
    try {
      await settings.importServers(context, selections);
    } catch (error) {
      if (context.signal.aborted) return;
      setError({
        invalid: error instanceof McpImportError,
        text:
          error instanceof McpImportError
            ? t(ISSUE_KEYS[error.issue.kind], { ...error.issue })
            : failureText(error),
      });
    }
  };
  return (
    <>
      <Button
        variant="ghost"
        size="sm"
        disabled={command?.phase === "running"}
        onClick={() => setOpen(true)}
      >
        <Icon glyph={FileBraces} size="sm" />
        {t("mcp.import")}
      </Button>
      <Modal open={open} onOpenChange={setOpen}>
        <Modal.Backdrop>
          <Modal.Container initialFocus={field}>
            <Modal.Dialog>
              <form
                onSubmit={(event) => {
                  event.preventDefault();
                  if (!busy && state.importText.trim() && !completed)
                    void onImport();
                }}
                style={{ display: "contents" }}
              >
                <Modal.CloseTrigger aria-label={t("common.close")} />
                <Modal.Header>
                  <Modal.Heading>{t("mcp.import")}</Modal.Heading>
                </Modal.Header>
                <Modal.Body>
                  <TextArea
                    aria-label={t("mcp.import.config")}
                    ref={field}
                    style={editorStyle}
                    value={state.importText}
                    onChange={(event) => {
                      setError(undefined);
                      setSelections(new Map());
                      settings.setImportText(context, event.target.value);
                    }}
                    rows={10}
                    aria-describedby={error?.invalid ? errorId : undefined}
                    placeholder={EXAMPLE}
                    aria-invalid={error?.invalid || undefined}
                    readOnly={busy}
                    aria-disabled={busy || undefined}
                    spellCheck={false}
                    autoCorrect="off"
                    autoCapitalize="none"
                    {...stylex.props(vocab.mono)}
                  />
                  {!completed &&
                    programs.map(({ name, process }) => (
                      <div key={name}>
                        <RecordBody>
                          {[name, process?.command, process?.directory]
                            .filter(Boolean)
                            .join(" · ")}
                        </RecordBody>
                        <LaunchPicker
                          context={context}
                          settings={settings}
                          t={t}
                          selection={selections.get(name) ?? {}}
                          busy={busy || progress !== undefined}
                          onChange={(choice) => {
                            setError(undefined);
                            setSelections((previous) =>
                              new Map(previous).set(name, choice),
                            );
                          }}
                        />
                      </div>
                    ))}
                  {progress && !completed && (
                    <RecordBody>
                      {t("mcp.import.partial", {
                        count: progress.completed,
                        total: progress.total,
                      })}
                    </RecordBody>
                  )}
                  {error && (
                    <div
                      ref={errorRef}
                      id={errorId}
                      role="alert"
                      style={{ whiteSpace: "normal", overflowWrap: "anywhere" }}
                    >
                      {error.text}
                    </div>
                  )}
                  <CommandFeedback
                    context={context}
                    settings={settings}
                    resource={IMPORT}
                    t={t}
                  />
                  {completed && (
                    <div role="status">
                      <RecordBody>
                        {t("mcp.import.ok", { count: progress.total })}
                      </RecordBody>
                    </div>
                  )}
                </Modal.Body>
                <Modal.Footer>
                  <Button
                    type="button"
                    variant="secondary"
                    onClick={() => setOpen(false)}
                  >
                    {t("common.cancel")}
                  </Button>
                  <Button
                    type="submit"
                    disabled={!state.importText.trim() || busy || completed}
                    variant="primary"
                    isPending={command?.phase === "running"}
                  >
                    {t(
                      command?.phase === "running"
                        ? "mcp.importing"
                        : "mcp.import.confirm",
                    )}
                  </Button>
                </Modal.Footer>
              </form>
            </Modal.Dialog>
          </Modal.Container>
        </Modal.Backdrop>
      </Modal>
    </>
  );
}
