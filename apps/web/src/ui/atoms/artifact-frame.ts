import * as stylex from "@stylexjs/stylex";
import { ARTIFACT_SURFACE } from "@flame/ui";
import { prose } from "@flame/ui/tokens.stylex";

const transcript = stylex.create({
  margin: { marginBlock: `calc(${prose.step} * 5)` },
});

export const artifactMargin = transcript.margin;

export const artifactFrame = {
  frame: [ARTIFACT_SURFACE.face, transcript.margin],
} as const;
