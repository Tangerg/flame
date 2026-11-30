import { useEffect, useState, type CSSProperties } from "react";
import {
  useTranslator,
  type PluginComponentProps,
  type TranscriptRailInput,
  type TranscriptRailMessage,
} from "@flame/component-sdk";
import { formatClock, RichTooltip, RovingToolbar } from "@flame/ui";
import {
  color,
  fontSize,
  leading,
  motion,
  space,
} from "@flame/ui/tokens.stylex";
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
    justifyContent: "center",
    overflow: "hidden",
    paddingBlock: space.s6,
    paddingInlineStart: space.s6,
  },
  tick: {
    display: "flex",
    height: "9px",
    minHeight: "2px",
    flexShrink: 1,
    alignItems: "center",
  },
  bar: {
    borderRadius: "999px",
    transitionProperty: "background-color, width",
    transitionDuration: motion.fast,
    transitionTimingFunction: motion.easeState,
  },
  preview: {
    display: "flex",
    flexDirection: "column",
    gap: space.s1_5,
    width: "248px",
    textAlign: "left",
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

const REACH = 3;
const MAGNIFY = 16;
const FLOOR = 8;
const SHARE = 10;
const TRACK = FLOOR + SHARE + MAGNIFY;
const READING_LINE = 0.35;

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
      .replace(/[#>*_`~-]/g, " ")
      .replace(/\s+/g, " ")
      .trim();
    if (text) return text;
  }
  return "";
}

type TurnLayout = {
  activeId: string | null;
  spans: readonly { id: string; share: number }[];
};

const EMPTY_LAYOUT: TurnLayout = { activeId: null, spans: [] };

function readTurnLayout(
  navigation: TranscriptRailInput["navigation"],
  turnIds: readonly string[],
): TurnLayout {
  const { positions, contentLength, scroll, viewportLength } =
    navigation.readLayout(turnIds);
  const spans = positions.map(({ id, top }, index) => ({
    id,
    top,
    height: (positions[index + 1]?.top ?? contentLength) - top,
  }));
  const tallest = Math.max(1, ...spans.map(({ height }) => height));
  const readingLine = scroll + viewportLength * READING_LINE;
  const active = spans.findLast(({ top }) => top <= readingLine) ?? spans[0];
  return {
    activeId: active?.id ?? null,
    spans: spans.map(({ id, height }) => ({ id, share: height / tallest })),
  };
}

function sameLayout(current: TurnLayout, next: TurnLayout): boolean {
  return (
    current.activeId === next.activeId &&
    current.spans.length === next.spans.length &&
    current.spans.every((span, index) => {
      const other = next.spans[index]!;
      return (
        span.id === other.id &&
        Math.round(span.share * 20) === Math.round(other.share * 20)
      );
    })
  );
}

function useTurnLayout(
  navigation: TranscriptRailInput["navigation"],
  turnKeys: string,
) {
  const [layout, setLayout] = useState<TurnLayout>(EMPTY_LAYOUT);
  useEffect(() => {
    const turnIds = turnKeys ? turnKeys.split("\n") : [];
    let frame = 0;
    const update = () => {
      frame = 0;
      const next = readTurnLayout(navigation, turnIds);
      setLayout((current) => (sameLayout(current, next) ? current : next));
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
  return layout;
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
  const [reached, setReached] = useState<number | null>(null);
  const turns = conversationTurns(messages);
  const layout = useTurnLayout(
    navigation,
    turns.map(({ start }) => start.id).join("\n"),
  );
  if (turns.length < 2) return null;

  return (
    <RovingToolbar.Root
      orientation="vertical"
      aria-label={t("title")}
      style={styles.rail}
      onPointerLeave={() => setReached(null)}
    >
      {turns.map(({ start, answer }, index) => {
        const active = start.id === layout.activeId;
        const share =
          layout.spans.find((span) => span.id === start.id)?.share ?? 0;
        const swell =
          reached === null
            ? 0
            : Math.max(0, 1 - Math.abs(index - reached) / REACH);
        const stamp = formatClock(locale, start.createdAt);
        const label = `${userLabel} ${index + 1}/${turns.length}${stamp ? ` · ${stamp}` : ""}`;
        const reply = previewText(answer);
        return (
          <RichTooltip
            key={start.id}
            side="right"
            sideOffset={12}
            trigger={
              <RovingToolbar.Button
                type="button"
                data-control="button"
                data-focus-inset=""
                aria-current={active ? "true" : undefined}
                aria-label={label}
                onPointerEnter={() => setReached(index)}
                onFocus={() => setReached(index)}
                onBlur={() => setReached(null)}
                onClick={() => navigation.reveal(start.id)}
                style={{ ...styles.tick, width: TRACK }}
              >
                <span
                  style={{
                    ...styles.bar,
                    height: active ? 4 : 2,
                    maxHeight: "100%",
                    width: FLOOR + Math.round(share * SHARE + swell * MAGNIFY),
                    backgroundColor:
                      active || reached === index
                        ? color.fg
                        : "color-mix(in oklab, var(--color-text-faint) 55%, transparent)",
                  }}
                />
              </RovingToolbar.Button>
            }
          >
            <div style={styles.preview}>
              <span style={styles.question}>
                {previewText(start) || userLabel}
              </span>
              {reply && <span style={styles.answer}>{reply}</span>}
            </div>
          </RichTooltip>
        );
      })}
    </RovingToolbar.Root>
  );
}
