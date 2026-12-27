import { useEffectEvent, useId, useLayoutEffect } from "react";
import {
  ChevronLeft,
  ChevronRight,
  Pause,
  Play,
  RotateLeft,
} from "@flame/icons/react";
import {
  Button,
  Tooltip,
  isConcealed,
  useContentVisible,
  useMotionDisabled,
} from "@flame/ui";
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
  const { t, playback, setPlayback } = useDisplay();
  const visible = useContentVisible();
  const id = useId();
  const reduced = useMotionDisabled();
  const session = playback?.id === id ? playback : undefined;
  const index = range.index(value);
  const end = index >= range.steps;
  function move(to: number) {
    onChange(range.at(to));
  }
  const advance = useEffectEvent((to: number) => {
    if (session && !disabled && !end && to > index) move(to);
  });
  const currentIndex = useEffectEvent(() => index);
  const { steps } = range;
  useLayoutEffect(() => {
    if (!session) return;
    const { button } = session;
    const stop = () =>
      setPlayback((current) => (current === session ? undefined : current));
    if (!visible || disabled || session.reduced !== reduced) {
      stop();
      return;
    }
    const doc = button.ownerDocument;
    const win = doc.defaultView!;
    const observer = new IntersectionObserver(([entry]) => {
      if (!entry?.isIntersecting) stop();
    });
    observer.observe(button);
    doc.addEventListener("visibilitychange", stop);
    win.addEventListener("pagehide", stop);
    function ready() {
      if (
        button.isConnected &&
        !isConcealed(button) &&
        !doc.hidden &&
        button.checkVisibility({ visibilityProperty: true })
      )
        return true;
      stop();
      return false;
    }
    let cancel: () => void;
    if (session.continuous) {
      // Sample one bounded sweep, never a backlog of missed writes.
      // Only the bound draft value is displayed, copied or restored.
      const start = win.performance.now();
      const first = currentIndex();
      const period = Math.min(100, 4000 / steps);
      function frame(now: number) {
        if (!ready()) return;
        const next = Math.min(
          steps,
          first + Math.floor((now - start) / period),
        );
        advance(next);
        // Paint the last sample before restoring transitions on this surface.
        request = win.requestAnimationFrame(next < steps ? frame : stop);
      }
      let request = win.requestAnimationFrame(frame);
      cancel = () => win.cancelAnimationFrame(request);
    } else {
      const timer = win.setInterval(() => {
        if (!ready()) return;
        const next = currentIndex() + 1;
        advance(next);
        if (next >= steps) stop();
      }, 800);
      cancel = () => win.clearInterval(timer);
    }
    return () => {
      cancel();
      observer.disconnect();
      doc.removeEventListener("visibilitychange", stop);
      win.removeEventListener("pagehide", stop);
      stop();
    };
  }, [session, visible, disabled, reduced, steps, setPlayback]);
  return (
    <div style={{ display: "flex", gap: token.space.s1, flexWrap: "wrap" }}>
      <Button
        variant="tertiary"
        size="sm"
        disabled={disabled}
        onClick={(event) => {
          if (end) move(0);
          setPlayback(
            session
              ? undefined
              : {
                  id,
                  button: event.currentTarget,
                  reduced,
                  continuous: mode === "motion" && !reduced,
                },
          );
        }}
      >
        {session ? <Pause /> : <Play />}
        {session ? t("playback.pause") : t("playback.play")}
      </Button>
      <Tooltip.Button
        variant="ghost"
        isIconOnly
        size="sm"
        aria-label={t("playback.previous")}
        disabled={disabled || index <= 0}
        onClick={() => {
          setPlayback(undefined);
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
          setPlayback(undefined);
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
          setPlayback(undefined);
          move(0);
        }}
      >
        <RotateLeft />
      </Tooltip.Button>
    </div>
  );
}
