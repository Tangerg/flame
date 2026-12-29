import type { VisualStyleSpec } from "@/features/theme/public/types";
import { DEFAULT_MOTION } from "@/lib/visualStyleMotion";
import { visualStyleTokens } from "./tokens";
export const flameStyle: VisualStyleSpec = {
  id: "flame",
  motion: DEFAULT_MOTION,
  tokens: visualStyleTokens({}),
};
