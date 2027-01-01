import type { ReactNode } from "react";
import {
  type CapturedToolResult,
  type ToolResultComponentProps,
  useTranslator,
} from "@flame/component-sdk";
import {
  CommandOutput,
  terminalLines,
} from "@flame/component-sdk/recorded-result";
import { TerminalSquare } from "@flame/icons/react";
import {
  bequeathFocus,
  Button,
  GlanceRow,
  RecordBody,
  RecordExcerpt,
  RecordGroup,
  RecordHeading,
  RecordMeta,
  useInGlance,
} from "@flame/ui";
import { useAgentTerminals } from "./agent-terminals";
import { catalogs } from "./catalogs";

const OPEN = "workspace_console_open_terminal";
const CLOSE = "workspace_console_close_terminal";

/** What a call saw of a terminal. Another result is left to the host. */
function seenTerminal({ status, result }: CapturedToolResult) {
  const { terminal, screen, history, exit_code } =
    status === "ok" && typeof result === "object" && result !== null
      ? (result as Record<string, unknown>)
      : {};
  if (typeof terminal !== "string" || typeof screen !== "string") {
    throw new Error("workspace console: expected the screen of a terminal");
  }
  const text = typeof history === "string" ? history + "\n" + screen : screen;
  return {
    terminal,
    lines: terminalLines(text.replace(/^\n+/u, "")),
    exitCode: typeof exit_code === "number" ? exit_code : undefined,
  };
}

/** The text that was typed, then the keys that were pressed. */
function input({ text, keys }: CapturedToolResult["args"]) {
  const parts = typeof text === "string" ? [text.replace(/\n$/u, "")] : [];
  if (Array.isArray(keys)) parts.push(keys.join(" "));
  return parts.filter(Boolean).join("\n");
}

/** What the agent did with a terminal. */
export function TerminalResult(props: ToolResultComponentProps) {
  const { context, locale } = props;
  const t = useTranslator(catalogs, locale);
  const { name, status } = context.toolResult;
  const args = context.toolResult.editedArgs ?? context.toolResult.args;
  if (name === CLOSE && status === "ok") {
    return <RecordBody>{t("closed")}</RecordBody>;
  }
  const { terminal, lines, exitCode } = seenTerminal(context.toolResult);
  const ended =
    exitCode === undefined ? undefined : t("status") + " " + exitCode;
  const output = (
    <CommandOutput
      command={input(args)}
      prompt=">"
      written={lines}
      locale={locale}
    />
  );
  return name === OPEN ? (
    <OpenedTerminal
      {...props}
      terminal={terminal}
      command={String(args.command)}
      ended={ended}
    >
      {output}
    </OpenedTerminal>
  ) : (
    <>
      {output}
      {ended && <RecordMeta>{ended}</RecordMeta>}
    </>
  );
}

/** The way to a terminal, which is in the Dock for as long as it is open. */
function OpenedTerminal({
  context,
  locale,
  terminal,
  command,
  ended,
  children,
}: ToolResultComponentProps & {
  terminal: string;
  command: string;
  /** How the program ended, if it did at once. */
  ended: string | undefined;
  /** What it wrote until then. */
  children: ReactNode;
}) {
  const t = useTranslator(catalogs, locale);
  const { toolResult, views } = context;
  const { reading } = useAgentTerminals(context, toolResult.sessionId);
  const isGone = reading.value?.every(({ id }) => id !== terminal);
  // The Dock tells what is wrong when there is no list.
  const canShow = isGone === undefined ? reading.error !== undefined : !isGone;
  const show =
    canShow && views
      ? (origin: HTMLElement) => views.open("terminal", terminal, origin)
      : undefined;
  if (useInGlance()) {
    return (
      <GlanceRow
        icon={TerminalSquare}
        label={<bdi>{command}</bdi>}
        title={command}
        meta={isGone ? t("closed") : ended}
        onPress={show}
      />
    );
  }
  return (
    <RecordGroup aria-label={t("terminal") + " · " + command}>
      <RecordHeading
        icon={TerminalSquare}
        title={
          <bdi>
            <RecordExcerpt>{command}</RecordExcerpt>
          </bdi>
        }
        description={ended}
        controls={
          <>
            {show && (
              <Button
                ref={bequeathFocus}
                aria-label={t("openTerminal") + " · " + command}
                size="sm"
                variant="tertiary"
                onClick={({ currentTarget }) => show(currentTarget)}
              >
                {t("open")}
              </Button>
            )}
            {isGone && <RecordMeta>{t("closed")}</RecordMeta>}
          </>
        }
      />
      {ended && children}
    </RecordGroup>
  );
}
