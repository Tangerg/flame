import * as stylex from "@stylexjs/stylex";
import { color, motion, type, weight } from "@flame/ui/tokens.stylex";
import { useMotionScale } from "@/lib/appearance";
interface LoaderProps {
  text: string;
}

const styles = stylex.create({
  root: {
    display: "inline-block",
    fontWeight: weight.regular,
    color: color.muted,
  },
  shimmer: {
    backgroundImage: `linear-gradient(90deg, ${color.muted} 35%, ${color.foreground} 50%, ${color.muted} 65%)`,
    backgroundSize: "200% 100%",
    backgroundPosition: "150% 0",
    backgroundClip: "text",
    color: { default: "transparent", "@media (forced-colors: active)": "CanvasText" },
    animation: {
      default: motion.shimmer,
      "@media (prefers-reduced-motion: reduce)": "none",
    },
  },
});

export function Loader({ text }: LoaderProps) {
  const scale = useMotionScale();
  return (
    <span data-slot="loader" {...stylex.props(styles.root, type.uiMd, scale > 0 && styles.shimmer)}>
      {text}
    </span>
  );
}
