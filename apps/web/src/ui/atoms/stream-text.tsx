import { cancelFrame, frame } from "motion";
import { useLayoutEffect, useRef } from "react";
import { useMotionScale, useScheme } from "@/lib/appearance";
import { CJK, FADE_MS, graphemes, type RevealedText } from "./stream-reveal";

const BLUR = "0.09em";
const EASE_OUT = "cubic-bezier(0, 0, 0.2, 1)";
const DECODE_LENGTH = 7;
const DECODE_TICK_MS = 55;
const DECODE_MS = 220;

function BlurIn({ born, text }: { born: number; text: string }) {
  const ref = useRef<HTMLSpanElement>(null);
  const duration = FADE_MS * useMotionScale();
  useLayoutEffect(() => {
    const node = ref.current;
    if (!node || !duration) return;
    const age = performance.now() - born;
    if (age >= duration) return;
    const options = { duration, easing: EASE_OUT, delay: -age };
    const fade = node.animate({ opacity: [0, 1] }, options);
    const blur =
      age < duration * 0.6
        ? node.animate(
            { filter: [`blur(${BLUR})`, "blur(0)"] },
            { ...options, duration: duration * 0.6 },
          )
        : undefined;
    return () => {
      fade.cancel();
      blur?.cancel();
    };
  }, [born, duration]);
  return <span ref={ref}>{text}</span>;
}

function standIn(letter: string, index: number, tick: number) {
  // Real ideographs would read as words; full-width symbols fill the same box without meaning.
  const alphabet = CJK.test(letter)
    ? "＋－＝＊＃％＆／＜＞"
    : /^[ijlftrI1!.,;:'"|()[\]-]$/.test(letter)
      ? "il1!:;|."
      : "acenorsuvxz0235689=+*";
  const hash = Math.imul(index + 1, 2654435761) ^ Math.imul(tick + 1, 1597334677);
  return alphabet[(hash >>> 0) % alphabet.length]!;
}

function Decode({ text, offset, view }: { text: string; offset: number; view: RevealedText }) {
  const ref = useRef<HTMLSpanElement>(null);
  const scale = useMotionScale();
  const dark = useScheme() === "dark";
  const ahead = Math.max(0, view.text.length - (offset + text.length));
  const tail = graphemes.segment(text);
  let start = text.length;
  for (let distance = ahead; distance < DECODE_LENGTH && start > 0; distance++)
    start = tail.containing(start - 1)!.index;
  start = Math.max(start, view.arrivals[0]!.start - offset);

  useLayoutEffect(() => {
    const root = ref.current;
    if (!root || !scale) return;
    const cells = Array.from(root.children, (node, index) => {
      const cell = node as HTMLElement;
      const position = Number(cell.dataset.streamOffset);
      const arrival = view.arrivals.findLast((run) => run.start <= position);
      return { cell, position, arrival, distance: ahead + root.children.length - 1 - index };
    }).filter(({ cell }) => cell.textContent?.trim());
    const paint = ({ timestamp }: { timestamp: number }) => {
      const tick = Math.floor(timestamp / (DECODE_TICK_MS * scale));
      let active = false;
      for (const { cell, position, arrival, distance } of cells) {
        const age = arrival ? (timestamp - arrival.at) / (DECODE_MS * scale) : 1;
        const t = Math.max(distance / DECODE_LENGTH, age);
        if (t >= 1) {
          cell.removeAttribute("data-glyph-overlay");
          continue;
        }
        active = true;
        cell.dataset.glyphOverlay = standIn(cell.textContent!, position, tick);
        cell.style.setProperty(
          "--glyph-ink",
          `oklch(${dark ? "0.8 0.15" : "0.62 0.21"} ${300 + 120 * (0.5 - t)} / ${0.55 * (0.55 + 0.45 * t)})`,
        );
      }
      if (active) frame.update(paint);
    };
    paint({ timestamp: performance.now() });
    return () => cancelFrame(paint);
  }, [ahead, dark, scale, view, offset, text]);

  return (
    <>
      {text.slice(0, start)}
      <span ref={ref}>
        {Array.from(graphemes.segment(text.slice(start)), ({ segment, index }) => (
          <span key={offset + start + index} data-stream-offset={offset + start + index}>
            {segment}
          </span>
        ))}
      </span>
    </>
  );
}

export function StreamText({
  text,
  offset,
  view,
  code = false,
}: {
  text: string;
  offset: number;
  view: RevealedText;
  code?: boolean;
}) {
  const { arrivals } = view;
  const end = offset + text.length;
  if (!arrivals.length || end <= arrivals[0]!.start) return text;
  if (code) return <Decode text={text} offset={offset} view={view} />;
  const pieces = [text.slice(0, Math.max(0, arrivals[0]!.start - offset))] as React.ReactNode[];
  for (const [index, { start, at }] of arrivals.entries()) {
    const from = Math.max(start, offset);
    const to = Math.min(arrivals[index + 1]?.start ?? end, end);
    if (from >= to) continue;
    const part = text.slice(from - offset, to - offset);
    pieces.push(part.trim() ? <BlurIn key={from} born={at} text={part} /> : part);
  }
  return pieces;
}
