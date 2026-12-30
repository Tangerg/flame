import { Pause, Play, RotateLeft } from "@flame/icons/react";
import * as stylex from "@stylexjs/stylex";
import {
  createContext,
  use,
  useEffectEvent,
  useId,
  useLayoutEffect,
  useMemo,
  useState,
  type Dispatch,
  type ReactNode,
  type SetStateAction,
  type SyntheticEvent,
} from "react";
import { Button } from "../basic/button";
import { useContentVisible } from "../content-visibility";
import { isConcealed } from "../focus";
import { Icon } from "../basic/font-scale";
import { StepButton } from "./page-stepper";
import { useMotionDisabled } from "../selection-motion";
import { space } from "../tokens.stylex";
import { Tooltip } from "../basic/tooltip";

const styles = stylex.create({
  controls: { display: "flex", gap: space.s1, flexWrap: "wrap" },
  caption: { display: "inline-grid" },
  phase: { gridRow: "1", gridColumn: "1" },
  hidden: { visibility: "hidden" },
});

interface Session {
  id: string;
  button: HTMLButtonElement;
  reduced: boolean;
  continuous: boolean;
}

const Player = createContext<{
  session?: Session;
  setSession: Dispatch<SetStateAction<Session | undefined>>;
} | null>(null);

export interface PlaybackProps {
  suppressTransitions?: boolean;
  onInteract?(): void;
  children: ReactNode;
}

function PlaybackRoot({
  suppressTransitions,
  onInteract,
  children,
  ...attributes
}: PlaybackProps) {
  const [session, setSession] = useState<Session>();
  const player = useMemo(() => ({ session, setSession }), [session]);
  const [dragging, setDragging] = useState<Window | null>(null);
  function interrupt(event: SyntheticEvent) {
    onInteract?.();
    if (session && !event.nativeEvent.composedPath().includes(session.button)) {
      setSession(undefined);
    }
  }
  useLayoutEffect(() => {
    if (!dragging) return;
    const stop = () => setDragging(null);
    dragging.addEventListener("pointerup", stop, true);
    dragging.addEventListener("pointercancel", stop, true);
    dragging.addEventListener("blur", stop);
    return () => {
      dragging.removeEventListener("pointerup", stop, true);
      dragging.removeEventListener("pointercancel", stop, true);
      dragging.removeEventListener("blur", stop);
    };
  }, [dragging]);
  return (
    <div
      {...attributes}
      data-reduce-motion={
        suppressTransitions || !!dragging || session?.continuous || undefined
      }
      onPointerDownCapture={interrupt}
      onPointerMoveCapture={(event) => {
        if (!dragging && event.isPrimary && event.buttons === 1) {
          setDragging(event.currentTarget.ownerDocument.defaultView);
        }
      }}
      onKeyDownCapture={interrupt}
    >
      <Player value={player}>{children}</Player>
    </div>
  );
}

export interface PlaybackControlsProps {
  label: string;
  labels: {
    play: string;
    pause: string;
    previous: string;
    next: string;
    restart: string;
  };
  index: number;
  count: number;
  disabled?: boolean;
  mode?: "steps" | "motion";
  onIndexChange(index: number): void;
}

function Controls({
  label,
  labels,
  count,
  index,
  mode = "steps",
  disabled,
  onIndexChange,
}: PlaybackControlsProps) {
  const player = use(Player);
  if (!player) throw new Error("Playback.Controls requires Playback");
  const { session: active, setSession } = player;
  const visible = useContentVisible();
  const id = useId();
  const reduced = useMotionDisabled();
  const session = active?.id === id ? active : undefined;
  const last = count - 1;
  const end = index >= last;
  const advance = useEffectEvent((to: number) => {
    if (session && !disabled && !end && to > index) onIndexChange(to);
  });
  const currentIndex = useEffectEvent(() => index);

  useLayoutEffect(() => {
    if (!session) return;
    const { button } = session;
    const stop = () =>
      setSession((current) => (current === session ? undefined : current));
    if (!visible || disabled || last < 1 || session.reduced !== reduced) {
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
      ) {
        return true;
      }
      stop();
      return false;
    }
    let cancel: () => void;
    if (session.continuous) {
      const start = win.performance.now();
      const first = currentIndex();
      const period = Math.min(100, 4000 / last);
      function frame(now: number) {
        if (!ready()) return;
        const next = Math.min(last, first + Math.floor((now - start) / period));
        advance(next);
        request = win.requestAnimationFrame(next < last ? frame : stop);
      }
      let request = win.requestAnimationFrame(frame);
      cancel = () => win.cancelAnimationFrame(request);
    } else {
      const timer = win.setInterval(() => {
        if (!ready()) return;
        const next = currentIndex() + 1;
        advance(next);
        if (next >= last) stop();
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
  }, [session, visible, disabled, reduced, last, setSession]);
  if (count < 2) return null;
  function move(to: number) {
    setSession(undefined);
    onIndexChange(to);
  }
  return (
    <div role="group" aria-label={label} {...stylex.props(styles.controls)}>
      <Button
        variant="tertiary"
        size="sm"
        disabled={disabled}
        onClick={({ currentTarget }) => {
          if (session) {
            setSession(undefined);
            return;
          }
          if (end) onIndexChange(0);
          setSession({
            id,
            button: currentTarget,
            reduced,
            continuous: mode === "motion" && !reduced,
          });
        }}
      >
        <Icon glyph={session ? Pause : Play} />
        <span {...stylex.props(styles.caption)}>
          <span {...stylex.props(styles.phase, !!session && styles.hidden)}>
            {labels.play}
          </span>
          <span {...stylex.props(styles.phase, !session && styles.hidden)}>
            {labels.pause}
          </span>
        </span>
      </Button>
      <StepButton
        previous
        label={labels.previous}
        disabled={disabled}
        onStep={index > 0 ? () => move(index - 1) : undefined}
      />
      <StepButton
        label={labels.next}
        disabled={disabled}
        onStep={end ? undefined : () => move(index + 1)}
      />
      <Tooltip.Button
        variant="ghost"
        isIconOnly
        size="sm"
        aria-label={labels.restart}
        disabled={disabled}
        onClick={() => move(0)}
      >
        <Icon glyph={RotateLeft} />
      </Tooltip.Button>
    </div>
  );
}

export const Playback = Object.assign(PlaybackRoot, { Controls });
