import * as stylex from "@stylexjs/stylex";
import { useContentVisible } from "@flame/ui";
import { color, leading, space, type } from "@flame/ui/tokens.stylex";
import { AnimatePresence, motion } from "motion/react";
import { cancelFrame, frame } from "motion";
import { useEffect, useLayoutEffect, useRef, useState } from "react";
import { useMotionScale, useScheme } from "@/lib/appearance";
import { useT } from "@/lib/i18n";
import { Loader } from "@/ui/index";

const WAIT_MS = 300;
const SIZE = 64;
const TRAIL = 1.6;
const styles = stylex.create({
  wait: {
    display: "flex",
    alignItems: "center",
    gap: space.s1_5,
    color: color.foreground,
    paddingBlockStart: space.s4,
    lineHeight: leading.prose,
    minHeight: `calc(1lh + ${space.s4})`,
    transformOrigin: "left bottom",
    userSelect: "none",
    pointerEvents: "none",
  },
  rose: { width: "1.5em", height: "1.5em" },
});

function point(theta: number): [number, number] {
  const radius = 26 * Math.cos(3 * theta);
  return [32 + radius * Math.cos(theta), 32 + radius * Math.sin(theta)];
}

function Rose({ scale }: { scale: number }) {
  const ref = useRef<HTMLCanvasElement>(null);
  const scheme = useScheme();
  useLayoutEffect(() => {
    const canvas = ref.current!;
    const ctx = canvas.getContext("2d");
    if (!ctx) return;
    const density = Math.min(3, Math.max(2, window.devicePixelRatio));
    canvas.width = canvas.height = Math.round(canvas.clientWidth * density);
    ctx.scale(canvas.width / SIZE, canvas.height / SIZE);
    ctx.lineCap = "round";
    ctx.strokeStyle = getComputedStyle(canvas).color;
    const guide = new Path2D();
    for (let i = 0; i <= 180; i++) guide.lineTo(...point((i * Math.PI) / 180));
    const draw = ({ timestamp }: { timestamp: number }) => {
      const head = scale ? (timestamp * 0.002) / scale : 0;
      ctx.clearRect(0, 0, SIZE, SIZE);
      ctx.globalAlpha = 0.18;
      ctx.lineWidth = 2.4;
      ctx.stroke(guide);
      let previous = point(head - TRAIL);
      for (let i = 1; i <= 64; i++) {
        const s = i / 64;
        const next = point(head - TRAIL * (1 - s));
        ctx.globalAlpha = s ** 1.8;
        ctx.lineWidth = 0.4 + 7 * s ** 0.9;
        ctx.beginPath();
        ctx.moveTo(...previous);
        ctx.lineTo(...next);
        ctx.stroke();
        previous = next;
      }
    };
    draw({ timestamp: performance.now() });
    if (scale) frame.render(draw, true);
    return () => cancelFrame(draw);
  }, [scale, scheme]);
  return <canvas aria-hidden ref={ref} {...stylex.props(type.uiSm, styles.rose)} />;
}

export function ReplyWait({ waiting }: { waiting: boolean }) {
  const t = useT();
  const visible = useContentVisible();
  const scale = useMotionScale();
  const [ready, setReady] = useState(false);
  useEffect(() => {
    if (!waiting || !visible) {
      setReady(false);
      return;
    }
    const timer = window.setTimeout(() => setReady(true), WAIT_MS);
    return () => window.clearTimeout(timer);
  }, [waiting, visible]);
  if (!visible) return null;
  return (
    <AnimatePresence mode="popLayout">
      {waiting && ready && (
        <motion.div
          key="thinking"
          role="status"
          data-markdown-copy="exclude"
          initial={{ opacity: 0, scale: scale ? 0.9 : 1 }}
          animate={{ opacity: 1, scale: 1 }}
          transition={{ duration: 0.28 * scale, ease: [0, 0, 0.2, 1] }}
          exit={{ opacity: 0, transition: { duration: 0.2 * scale } }}
          {...stylex.props(styles.wait, type.prose)}
        >
          <Rose scale={scale} />
          <Loader text={t("reasoning.thinking")} />
        </motion.div>
      )}
    </AnimatePresence>
  );
}
