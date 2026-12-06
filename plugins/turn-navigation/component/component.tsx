import {
  useEffect,
  useMemo,
  useRef,
  useState,
  type CSSProperties,
} from "react";
import {
  useTranslator,
  type PluginComponentProps,
  type TranscriptRailInput,
  type TranscriptRailMessage,
} from "@flame/component-sdk";
import { Button, formatClock, RichTooltip, RovingToolbar } from "@flame/ui";
import { color, fontSize, leading, space } from "@flame/ui/tokens.stylex";
import { en } from "./locales/en";
import { de } from "./locales/de";
import { es } from "./locales/es";
import { fr } from "./locales/fr";
import { ja } from "./locales/ja";
import { ko } from "./locales/ko";
import { zh } from "./locales/zh";
import { zhTW } from "./locales/zh-TW";

const catalogs = { en, de, es, fr, ja, ko, zh, "zh-TW": zhTW };
const styles = {
  rail: {
    display: "flex",
    height: "100%",
    width: "fit-content",
    flexDirection: "column",
    alignItems: "flex-start",
    justifyContent: "safe center",
    overflowX: "hidden",
    overflowY: "auto",
    overscrollBehavior: "contain",
    scrollbarWidth: "thin",
    paddingBlock: space.s6,
    paddingInlineStart: space.s6,
  },
  bar: {
    borderRadius: "999px",
    width: space.s2_5,
    height: space.s0_5,
    backgroundColor: color.fgFaint,
  },
  currentBar: {
    width: space.s4,
    height: space.s1,
    backgroundColor: color.fg,
  },
  preview: {
    display: "flex",
    flexDirection: "column",
    gap: space.s1_5,
    width: "248px",
    textAlign: "start",
  },
  question: {
    display: "-webkit-box",
    WebkitBoxOrient: "vertical",
    WebkitLineClamp: 1,
    overflow: "hidden",
    color: color.fg,
    fontSize: fontSize.uiMd,
    fontWeight: 500,
    lineHeight: leading.snug,
  },
  answer: {
    display: "-webkit-box",
    WebkitBoxOrient: "vertical",
    WebkitLineClamp: 3,
    overflow: "hidden",
    color: color.fgMuted,
    fontSize: fontSize.uiSm,
    lineHeight: leading.body,
  },
} satisfies Record<string, CSSProperties>;

const READING_LINE = 0.35;
const SCROLL_EDGE_TOLERANCE = 1;
const LABEL_PREVIEW_LENGTH = 80;

type Turn = { start: TranscriptRailMessage; answer?: TranscriptRailMessage };

function conversationTurns(messages: readonly TranscriptRailMessage[]): Turn[] {
  const turns: Turn[] = [];
  for (const message of messages) {
    const latest = turns.at(-1);
    if (message.role === "user" || !latest) {
      turns.push({ start: message });
    } else if (message.role === "assistant" && !latest.answer) {
      latest.answer = message;
    }
  }
  return turns;
}

function previewText(message: TranscriptRailMessage | undefined): string {
  for (const block of message?.text ?? []) {
    const text = block
      .replace(/```[\s\S]*?```/g, " ")
      .replace(/\s+/g, " ")
      .trim();
    if (text) return text;
  }
  return "";
}

function readCurrentTurn(
  navigation: TranscriptRailInput["navigation"],
  turnIds: readonly string[],
): string | null {
  const { positions, contentLength, scroll, viewportLength } =
    navigation.readLayout(turnIds);
  if (viewportLength <= 0) return null;
  // The last turn may be visible below the reading line once the scroll position is clamped.
  if (contentLength - scroll - viewportLength <= SCROLL_EDGE_TOLERANCE)
    return positions.at(-1)?.id ?? null;
  if (scroll <= SCROLL_EDGE_TOLERANCE) return positions[0]?.id ?? null;
  const readingLine = scroll + viewportLength * READING_LINE;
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
}: PluginComponentProps<TranscriptRailInput>) {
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
  const { messages, navigation, userLabel } = transcript;
  const t = useTranslator(catalogs, locale);
  const railRef = useRef<HTMLDivElement>(null);
  const currentMarker = useRef<HTMLButtonElement>(null);
  const turns = useMemo(() => conversationTurns(messages), [messages]);
  const current = useCurrentTurn(
    navigation,
    turns.map(({ start }) => start.id).join("\n"),
  );

  useEffect(() => {
    const rail = railRef.current;
    const marker = currentMarker.current;
    if (!rail || !marker || rail.matches(":hover, :focus-within")) return;
    const visible = rail.getBoundingClientRect();
    const item = marker.getBoundingClientRect();
    if (item.top < visible.top) rail.scrollTop += item.top - visible.top;
    if (item.bottom > visible.bottom)
      rail.scrollTop += item.bottom - visible.bottom;
  }, [current]);

  if (turns.length < 2) return null;

  return (
    <RovingToolbar.Root
      ref={railRef}
      orientation="vertical"
      aria-label={t("title")}
      style={styles.rail}
    >
      {turns.map(({ start, answer }, index) => {
        const active = start.id === current;
        const stamp = formatClock(locale, start.createdAt);
        const position = `${userLabel} ${index + 1}/${turns.length}${stamp ? ` · ${stamp}` : ""}`;
        const question = previewText(start);
        const snippet = [...question]
          .slice(0, LABEL_PREVIEW_LENGTH)
          .join("")
          .trimEnd();
        const label = snippet
          ? `${snippet}${snippet.length < question.length ? "…" : ""} · ${position}`
          : position;
        const reply = previewText(answer);
        return (
          <RichTooltip
            key={start.id}
            side="right"
            sideOffset={12}
            trigger={
              <RovingToolbar.Button
                ref={active ? currentMarker : undefined}
                render={<Button variant="ghost" size="icon-sm" />}
                type="button"
                data-focus-inset=""
                aria-current={active ? "location" : undefined}
                aria-label={label}
                onClick={() => navigation.reveal(start.id)}
              >
                <span
                  aria-hidden
                  style={
                    active
                      ? { ...styles.bar, ...styles.currentBar }
                      : styles.bar
                  }
                />
              </RovingToolbar.Button>
            }
          >
            <div style={styles.preview}>
              <span style={styles.question}>{question || userLabel}</span>
              {reply && <span style={styles.answer}>{reply}</span>}
            </div>
          </RichTooltip>
        );
      })}
    </RovingToolbar.Root>
  );
}
