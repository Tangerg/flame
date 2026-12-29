import { useEffect, useMemo, useState } from "react";
import {
  useTranslator,
  type SessionComponentProps,
  type TranscriptRailInput,
  type TranscriptRailMessage,
} from "@flame/component-sdk";
import { JumpRail, type JumpMark } from "@flame/ui";
import { en } from "./locales/en";
import { de } from "./locales/de";
import { es } from "./locales/es";
import { fr } from "./locales/fr";
import { ja } from "./locales/ja";
import { ko } from "./locales/ko";
import { zh } from "./locales/zh";
import { zhTW } from "./locales/zh-TW";

const catalogs = { en, de, es, fr, ja, ko, zh, "zh-TW": zhTW };

// Stay near the reveal inset even on tall screens with several short turns in view.
const READING_INSET = 56;
const SCROLL_EDGE_TOLERANCE = 1;

function previewText(message: TranscriptRailMessage) {
  for (const block of message.text) {
    const text = block
      .slice(0, 1024)
      .replace(/```[\s\S]*?(?:```|$)/g, " ")
      .replace(/^\|.*\|[ \t]*\r?\n\|[-: |]+\|[ \t]*$/gm, "")
      .replace(/^\|(.+)\|[ \t]*$/gm, (_, row: string) =>
        row.trim().replace(/[ \t]*\|[ \t]*/g, " · "),
      )
      .replace(/^(?:#{1,6}|[-*+>])[ \t]+/gm, "")
      .replace(/!?\[([^\]\n]+)\]\([^)\n]+\)/g, "$1")
      .replace(/\*\*|`/g, "")
      .replace(/\s+/g, " ")
      .trim();
    if (text) return text;
  }
}

function conversationTurns(messages: readonly TranscriptRailMessage[]) {
  const turns: JumpMark[] = [];
  for (const message of messages) {
    const turn = turns.at(-1);
    if (message.role === "user" || !turn) {
      turns.push({ id: message.id, title: previewText(message) });
    } else if (message.role === "assistant") {
      turn.description = previewText(message) || turn.description;
    }
  }
  return turns;
}

function readCurrentTurn(
  navigation: TranscriptRailInput["navigation"],
  turnIds: readonly string[],
): string | null {
  const { positions, contentLength, scroll, viewportLength } =
    navigation.readLayout(turnIds);
  if (viewportLength <= 0) return null;
  // The last turn may be visible below the reading line once the scroll position is clamped.
  if (contentLength - scroll - viewportLength <= SCROLL_EDGE_TOLERANCE) {
    return positions.at(-1)?.id ?? null;
  }
  if (scroll <= SCROLL_EDGE_TOLERANCE) return positions[0]?.id ?? null;
  const readingLine = scroll + Math.min(READING_INSET, viewportLength / 2);
  return (
    (positions.findLast(({ top }) => top <= readingLine) ?? positions[0])?.id ??
    null
  );
}

function useCurrentTurn(
  navigation: TranscriptRailInput["navigation"],
  turnKeys: string,
) {
  const [current, setCurrent] = useState<string | null>(null);
  useEffect(() => {
    const turnIds = turnKeys ? turnKeys.split("\n") : [];
    let frame = 0;
    const update = () => {
      frame = 0;
      setCurrent(readCurrentTurn(navigation, turnIds));
    };
    const stop = navigation.subscribeLayout(() => {
      if (!frame) frame = requestAnimationFrame(update);
    });
    update();
    return () => {
      stop();
      if (frame) cancelAnimationFrame(frame);
    };
  }, [navigation, turnKeys]);
  return current;
}

export function TurnNavigation({
  input,
  locale,
}: SessionComponentProps<TranscriptRailInput>) {
  if (!input) return null;
  return <TurnRail transcript={input} locale={locale} />;
}

function TurnRail({
  transcript,
  locale,
}: {
  transcript: TranscriptRailInput;
  locale: string;
}) {
  const { messages, navigation } = transcript;
  const t = useTranslator(catalogs, locale);
  const turns = useMemo(() => conversationTurns(messages), [messages]);
  const current = useCurrentTurn(
    navigation,
    turns.map(({ id }) => id).join("\n"),
  );
  return (
    <JumpRail
      label={t("title")}
      items={turns}
      current={current}
      itemLabel={(position) => t("message", { position })}
      onJump={(id, gesture) =>
        navigation.reveal(id, { instant: gesture === "drag" })
      }
    />
  );
}
