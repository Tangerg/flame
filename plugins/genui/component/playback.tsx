import { useEffectEvent, useLayoutEffect, useRef, useState } from "react";
import {
  ChevronLeft,
  ChevronRight,
  Pause,
  Play,
  RotateLeft,
} from "@flame/icons/react";
import { Button, Tooltip, isConcealed, useContentVisible } from "@flame/ui";
import * as token from "@flame/ui/tokens.stylex";
import type { SliderRange } from "../contracts/slider";
import { useDisplay } from "./display";

export function Playback({
  range,
  value,
  disabled,
  mode,
  onChange,
}: {
  range: SliderRange;
  value: number;
  disabled: boolean;
  mode: "steps" | "motion";
  onChange: (value: number) => void;
}) {
  const { t, playback } = useDisplay();
  const visible = useContentVisible();
  const toggle = useRef<HTMLButtonElement>(null);
  const [playing, setPlaying] = useState(false);
  const index = range.index(value);
  const end = index >= range.steps;
  function move(to: number) {
    onChange(range.at(to));
  }
  const advance = useEffectEvent(() => {
    const button = toggle.current;
    if (
      !button ||
      !button.isConnected ||
      isConcealed(button) ||
      button.ownerDocument.hidden ||
      !button.checkVisibility({ visibilityProperty: true })
    ) {
      setPlaying(false);
      return;
    }
    move(index + 1);
  });
  useLayoutEffect(() => {
    const button = toggle.current;
    if (!playing || !button) return;
    if (!visible || disabled || end) {
      setPlaying(false);
      return;
    }
    const doc = button.ownerDocument;
    const win = doc.defaultView!;
    const stop = () => setPlaying(false);
    playback.current?.stop();
    playback.current = { button, stop };
    const observer = new IntersectionObserver(([entry]) => {
      if (!entry?.isIntersecting) stop();
    });
    observer.observe(button);
    doc.addEventListener("visibilitychange", stop);
    win.addEventListener("pagehide", stop);
    const motion = win.matchMedia("(prefers-reduced-motion: reduce)");
    motion.addEventListener("change", stop);
    const timer = win.setInterval(
      advance,
      mode === "steps" || motion.matches ? 800 : 100,
    );
    return () => {
      win.clearInterval(timer);
      observer.disconnect();
      if (playback.current?.button === button) playback.current = null;
      doc.removeEventListener("visibilitychange", stop);
      win.removeEventListener("pagehide", stop);
      motion.removeEventListener("change", stop);
    };
  }, [playing, visible, disabled, end, mode, playback]);
  return (
    <div style={{ display: "flex", gap: token.space.s1, flexWrap: "wrap" }}>
      <Button
        ref={toggle}
        variant="secondary"
        size="sm"
        disabled={disabled}
        onClick={() => {
          if (end) move(0);
          setPlaying(!playing);
        }}
      >
        {playing ? <Pause /> : <Play />}
        {playing ? t("playback.pause") : t("playback.play")}
      </Button>
      <Tooltip.Button
        variant="ghost"
        isIconOnly
        size="sm"
        aria-label={t("playback.previous")}
        disabled={disabled || index <= 0}
        onClick={() => {
          setPlaying(false);
          move(index - 1);
        }}
      >
        <ChevronLeft />
      </Tooltip.Button>
      <Tooltip.Button
        variant="ghost"
        isIconOnly
        size="sm"
        aria-label={t("playback.next")}
        disabled={disabled || end}
        onClick={() => {
          setPlaying(false);
          move(index + 1);
        }}
      >
        <ChevronRight />
      </Tooltip.Button>
      <Tooltip.Button
        variant="ghost"
        isIconOnly
        size="sm"
        aria-label={t("playback.restart")}
        disabled={disabled}
        onClick={() => {
          setPlaying(false);
          move(0);
        }}
      >
        <RotateLeft />
      </Tooltip.Button>
    </div>
  );
}
