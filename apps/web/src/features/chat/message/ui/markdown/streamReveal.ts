import { useEffect, useEffectEvent, useState } from "react";
import { type StreamReveal } from "@/features/theme/public/appearance";

const REVEAL_INTERVAL_MS = 32;
const TRAILING_TEXT_LIMIT = 12;
const segmenters = {
  smooth: new Intl.Segmenter(undefined, { granularity: "word" }),
  typewriter: new Intl.Segmenter(undefined, { granularity: "grapheme" }),
};

export function nextStreamOffset(text: string, revealed: number, mode: StreamReveal): number {
  // Keep up with bursts while ending each frame on a complete word or grapheme.
  const target = Math.max(revealed, text.length - TRAILING_TEXT_LIMIT);
  const next = segmenters[mode].segment(text).containing(target);
  return next ? next.index + next.segment.length : text.length;
}

export function useStreamReveal(text: string, mode: StreamReveal | null): string {
  const [revealed, setRevealed] = useState(text);
  const pending = mode !== null && revealed.length < text.length && text.startsWith(revealed);

  // History, completed replies and replaced text take effect immediately.
  if (!pending && revealed !== text) setRevealed(text);

  const advance = useEffectEvent(() => {
    if (mode === null) return;
    setRevealed((current) => text.slice(0, nextStreamOffset(text, current.length, mode)));
  });

  useEffect(() => {
    if (!pending) return;
    const timer = window.setInterval(advance, REVEAL_INTERVAL_MS);
    return () => window.clearInterval(timer);
  }, [pending]);

  return pending ? revealed : text;
}
