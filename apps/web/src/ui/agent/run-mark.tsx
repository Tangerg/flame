import * as stylex from "@stylexjs/stylex";
import {
  motion,
  useAnimationFrame,
  useMotionValue,
  useTransform,
  type MotionValue,
} from "motion/react";
import { useMotionScale } from "@/lib/appearance";
import { Icon } from "@/ui/icons/index";

// Equal angular samples let the outline change shape without rotating its starting point.
function rose(petals: number, depth: number) {
  const points = Array.from({ length: 90 }, (_, i) => {
    const angle = (2 * Math.PI * i) / 90;
    const radius = 9.8 - depth * (1 - Math.cos(petals * angle));
    return [12 + radius * Math.sin(angle), 12 - radius * Math.cos(angle)]
      .map((value) => value.toFixed(2))
      .join(" ");
  });
  return `M${points.join("L")}Z`;
}

const tracks = {
  thinking: rose(3, 3.45),
  working: rose(5, 2.75),
  waiting: rose(1, 0),
};
const period = { thinking: 1950, working: 1500, waiting: 4200 };
const outcomes = {
  completed: "check",
  failed: "circle-x",
  stopped: "stop",
  unconfirmed: "alert",
} as const;
type ActivePhase = keyof typeof tracks;
type Phase = ActivePhase | keyof typeof outcomes;

const styles = stylex.create({
  mark: {
    display: "grid",
    placeItems: "center",
    flexShrink: 0,
    width: "1.5em",
    height: "1.5em",
  },
  outcome: { display: "flex" },
});

export function RunMark({ phase }: { phase: Phase }) {
  const scale = useMotionScale();
  return (
    <span aria-hidden data-slot="run-mark" data-phase={phase} {...stylex.props(styles.mark)}>
      {phase === "thinking" || phase === "working" || phase === "waiting" ? (
        <svg
          width="100%"
          height="100%"
          viewBox="0 0 24 24"
          stroke="currentColor"
          strokeLinecap="round"
          strokeLinejoin="round"
          fill="none"
        >
          <motion.path
            initial={false}
            animate={{ d: tracks[phase] }}
            transition={{ ease: "easeOut", duration: 0.32 * scale }}
            strokeOpacity={scale ? 0.3 : 0.85}
            strokeWidth={1.5}
          />
          {scale > 0 && <Trail phase={phase} scale={scale} />}
        </svg>
      ) : (
        <motion.span
          {...stylex.props(styles.outcome)}
          initial={phase === "completed" && scale ? { clipPath: "inset(0 100% 0 0)" } : false}
          animate={{ clipPath: "inset(0 0% 0 0)" }}
          transition={{ duration: 0.28 * scale, ease: "easeInOut" }}
        >
          <Icon name={outcomes[phase]} size="md" />
        </motion.span>
      )}
    </span>
  );
}

function Trail({ phase, scale }: { phase: ActivePhase; scale: number }) {
  const head = useMotionValue(0);
  // Integrate the distance so changes in tempo never rewind the visible stroke.
  useAnimationFrame((_, delta) => head.set((head.get() + delta / (period[phase] * scale)) % 1));
  return [0.26, 0.16, 0.07].map((length, index) => (
    <Stroke
      key={length}
      head={head}
      length={length}
      index={index}
      track={tracks[phase]}
      scale={scale}
    />
  ));
}

function Stroke({
  head,
  length,
  index,
  track,
  scale,
}: {
  head: MotionValue<number>;
  length: number;
  index: number;
  track: string;
  scale: number;
}) {
  const pathOffset = useTransform(head, (value) => value - length);
  return (
    <motion.path
      initial={{ d: track, pathLength: length, pathSpacing: 1 - length }}
      animate={{ d: track }}
      style={{ pathOffset }}
      transition={{ ease: "easeOut", duration: 0.32 * scale }}
      strokeWidth={1.7 + index * 0.45}
      strokeOpacity={0.32 + index * 0.34}
    />
  );
}
