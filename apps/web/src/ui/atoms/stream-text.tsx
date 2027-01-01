import { useLayoutEffect, useRef, type RefObject } from "react";
import { useMotionScale } from "@/lib/appearance";
import { FADE_MS, type RevealedText } from "./stream-reveal";

/** When what begins at a place of a text came, while it is still coming in. */
export function bornAt(arrivals: RevealedText["arrivals"], offset: number): number | undefined {
  return arrivals.findLast((run) => run.start <= offset)?.at;
}

/** Brings an element in that came at BORN. */
export function useFadeIn(ref: RefObject<HTMLElement | null>, born: number | undefined) {
  const duration = FADE_MS * useMotionScale();
  useLayoutEffect(() => {
    const node = ref.current;
    if (!node || !duration || born === undefined) return;
    // Markdown can reparent a fragment as a block takes shape. Continue from
    // its original arrival so text that's already legible never flashes again.
    const age = performance.now() - born;
    if (age >= duration) return;
    const fade = node.animate(
      { opacity: [0.38, 1] },
      { duration, easing: "ease-out", delay: -age },
    );
    return () => fade.cancel();
  }, [ref, born, duration]);
}

function FadeIn({ born, text }: { born: number; text: string }) {
  const ref = useRef<HTMLSpanElement>(null);
  useFadeIn(ref, born);
  return <span ref={ref}>{text}</span>;
}

export function StreamText({
  text,
  offset,
  arrivals,
  together,
}: {
  text: string;
  offset: number;
  arrivals: RevealedText["arrivals"];
  together?: boolean;
}) {
  const end = offset + text.length;
  if (!arrivals.length || end <= arrivals[0]!.start) return text;
  if (together) {
    // Splitting a cell across spans can change its intrinsic width in WebKit.
    // Use its first arrival so appending a digit never fades the first one again.
    const born = bornAt(arrivals, offset);
    return born === undefined ? text : <FadeIn born={born} text={text} />;
  }
  const pieces = [text.slice(0, Math.max(0, arrivals[0]!.start - offset))] as React.ReactNode[];
  for (const [index, run] of arrivals.entries()) {
    const from = Math.max(run.start, offset);
    const to = Math.min(arrivals[index + 1]?.start ?? end, end);
    if (from >= to) continue;
    const part = text.slice(from - offset, to - offset);
    pieces.push(part.trim() ? <FadeIn key={from} born={run.at} text={part} /> : part);
  }
  return pieces;
}
