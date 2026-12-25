import { useCallback, useState, type RefObject } from "react";
import { codeLabels, type Translate } from "@flame/component-sdk";
import {
  Button,
  CodeBlock,
  Disclosure,
  FileEdit,
  handoffFocus,
  Notice,
  RequestCard,
} from "@flame/ui";
import { filesNamed, ownTitle } from "./activity";
import type { Option, PermissionRequest } from "./operations";
import { pathWithin } from "./sessions";
import type { ToolCall } from "./useTalk";

/** From the one that stops the work to the one that lets it go on once. */
const ORDER: readonly Option["kind"][] = [
  "reject_always",
  "reject_once",
  "allow_always",
  "allow_once",
];

/** Names that say no more than the kind of the answer, which Flame can translate. */
const PLAIN_NAMES: Readonly<Record<Option["kind"], RegExp>> = {
  allow_once: /^(yes|allow|allow once)$/i,
  allow_always: /^(always allow|allow always)$/i,
  reject_once: /^(no|reject|deny|reject once)$/i,
  reject_always: /^(always reject|reject always|always deny)$/i,
};

const nameOf = ({ kind, name }: Option, t: Translate) =>
  PLAIN_NAMES[kind].test(name.trim()) ? t(`answer.${kind}`) : name;

function argumentsOf(input: string | undefined): Record<string, unknown> {
  try {
    const value: unknown = JSON.parse(input ?? "");
    return value !== null && typeof value === "object"
      ? (value as Record<string, unknown>)
      : {};
  } catch {
    return {};
  }
}

/** The exact command, which the title of a call may shorten. */
function commandOf(tool: ToolCall | undefined, input: string | undefined) {
  if (tool?.kind !== "execute") return;
  const { command } = argumentsOf(input);
  if (typeof command === "string") return command;
  if (Array.isArray(command)) return command.join(" ");
  return ownTitle(tool);
}

export function questionOf(
  { changes = [] }: PermissionRequest,
  tool: ToolCall | undefined,
  { cwd, agent, t }: { cwd: string; agent: string; t: Translate },
) {
  // Each change is headed by its file.
  if (changes.length > 1)
    return t("ask.editFiles", { agent, count: changes.length });
  const [change] = changes;
  if (change)
    return t(change.before === undefined ? "ask.createFile" : "ask.editFile", {
      agent,
    });
  if (tool?.kind === "execute") return t("ask.execute", { agent });
  const file = tool && filesNamed(tool, cwd, t);
  switch (tool?.kind) {
    case "read":
    case "edit":
    case "delete":
    case "move":
      if (file) return t(`ask.${tool.kind}`, { agent, file });
  }
  const title = (tool && ownTitle(tool)) ?? file;
  return title ? t("ask.other", { agent, title }) : t("ask.unknown", { agent });
}

/** A call that the agent asks for, and the answers it offers. */
export function PermissionCard({
  request: { id, input, changes = [], truncated, options },
  tool,
  question,
  others,
  cwd,
  isSending,
  isHeld,
  takesFocus,
  field,
  onAnswer,
  t,
}: {
  request: PermissionRequest;
  tool: ToolCall | undefined;
  question: string;
  /** How many more requests wait. */
  others: number;
  cwd: string;
  isSending: boolean;
  /** No answer can be sent now. */
  isHeld: boolean;
  /** The focus was in the request before this one. */
  takesFocus: RefObject<boolean>;
  /** Takes over the focus when no other request follows. */
  field: RefObject<HTMLElement | null>;
  onAnswer(option: Option): void;
  t: Translate;
}) {
  const [chosen, setChosen] = useState<string>();
  const command = commandOf(tool, input);
  const answers = options.toSorted(
    (left, right) => ORDER.indexOf(left.kind) - ORDER.indexOf(right.kind),
  );
  const attach = useCallback(
    (card: HTMLElement | null) => {
      if (!card) return;
      // The next request is read before anything is done with it.
      if (takesFocus.current) card.focus({ preventScroll: true });
      takesFocus.current = false;
      return () => {
        takesFocus.current = handoffFocus(card, field.current);
      };
    },
    [takesFocus, field],
  );
  const labels = codeLabels(t);
  const details = input !== undefined && (
    <CodeBlock label={t("ask.arguments")} language="json" labels={labels}>
      {input}
    </CodeBlock>
  );
  return (
    <RequestCard
      key={id}
      ref={attach}
      question={question}
      note={others > 0 ? t("ask.others", { count: others }) : undefined}
      answers={answers.map((option, index) => (
        <Button
          key={option.id}
          size="sm"
          variant={
            index === answers.length - 1 && option.kind.startsWith("allow")
              ? "primary"
              : "tertiary"
          }
          disabled={isHeld || isSending}
          isPending={isSending && chosen === option.id}
          onClick={({ detail }) => {
            // The second click of a double click may meet the next request.
            if (detail > 1) return;
            setChosen(option.id);
            onAnswer(option);
          }}
        >
          {nameOf(option, t)}
        </Button>
      ))}
    >
      {truncated && <Notice status="warning">{t("ask.truncated")}</Notice>}
      {command !== undefined && (
        <CodeBlock label={t("ask.command")} language="bash" labels={labels}>
          {command}
        </CodeBlock>
      )}
      {changes.map(({ path, before, after }) => (
        <FileEdit
          key={path}
          path={pathWithin(cwd, path)}
          before={before}
          after={after}
          labels={{
            created: t("file.added"),
            rewritten: t("file.rewritten"),
          }}
        />
      ))}
      {command !== undefined || changes.length > 0
        ? details && (
            <Disclosure>
              <Disclosure.Heading>
                <Disclosure.Trigger>
                  {t("ask.arguments")}
                  <Disclosure.Indicator />
                </Disclosure.Trigger>
              </Disclosure.Heading>
              <Disclosure.Content>
                <Disclosure.Body>{details}</Disclosure.Body>
              </Disclosure.Content>
            </Disclosure>
          )
        : details}
    </RequestCard>
  );
}
