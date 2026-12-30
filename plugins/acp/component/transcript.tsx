import { memo } from "react";
import type { Translate } from "@flame/component-sdk";
import { Brain, Unplug } from "@flame/icons/react";
import {
  ActivityLine,
  Markdown,
  Metadata,
  Notice,
  SentMessage,
  type TranscriptPart,
} from "@flame/ui";
import { isSettled, toolIcon, toolLine } from "./activity";
import type { Entry } from "./useTalk";

const PARTS: Record<Entry["kind"], TranscriptPart> = {
  user: "sent",
  agent: "reply",
  failure: "reply",
  thought: "activity",
  tool: "activity",
  disconnected: "activity",
};

export const partOf = ({ kind }: Entry) => PARTS[kind];

/** Whether an entry tells what the agent is at, unless that waits for an answer. */
export const isActivity = ({ kind, tool }: Entry, isLast: boolean) =>
  tool ? !isSettled(tool) : kind === "thought" && isLast;

/** The first words of a thought, without the marks of its layout. */
const gistOf = (thought: string) =>
  thought
    .split("\n")
    .map((line) =>
      line
        .replace(/^\s*(?:#{1,6}|[-*+>]|\d+[.)])\s+/u, "")
        .replace(/\*\*|__|`/gu, "")
        .trim(),
    )
    .find(Boolean);

export interface TranscriptEntryProps {
  entry: Entry;
  /** The agent is at it now. */
  isCurrent: boolean;
  /** It goes on once the reader allows it. */
  isWaiting: boolean;
  /** Its turn has ended. */
  isOver: boolean;
  cwd: string;
  agent: string;
  t: Translate;
}

export const TranscriptEntry = memo(function TranscriptEntry({
  entry: { kind, text = "", truncated, tool },
  isCurrent,
  isWaiting,
  isOver,
  cwd,
  agent,
  t,
}: TranscriptEntryProps) {
  const cut = truncated && <Metadata>{t("talk.cut")}</Metadata>;
  switch (kind) {
    case "user":
      return (
        <>
          <SentMessage
            labels={{ unfold: t("talk.unfold"), fold: t("talk.fold") }}
          >
            {text}
          </SentMessage>
          {cut}
        </>
      );
    case "agent":
      return (
        <>
          <Markdown size="sm">{text}</Markdown>
          {cut}
        </>
      );
    case "thought":
      return (
        <ActivityLine
          icon={Brain}
          active={isCurrent}
          label={t(isCurrent ? "talk.thinking" : "talk.thought")}
          detail={isCurrent ? undefined : gistOf(text)}
        >
          <Markdown size="sm">{text}</Markdown>
          {cut}
        </ActivityLine>
      );
    case "tool":
      return (
        tool && (
          <ActivityLine
            icon={toolIcon(tool)}
            active={isCurrent}
            {...toolLine(tool, { cwd, isWaiting, isOver, t })}
          />
        )
      );
    case "failure":
      return (
        <Notice status="danger" title={t("turn.failed", { agent })}>
          {text}
        </Notice>
      );
    case "disconnected":
      return <ActivityLine icon={Unplug} label={t("talk.disconnected")} />;
    default:
      return kind satisfies never;
  }
});
