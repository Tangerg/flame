import * as stylex from "@stylexjs/stylex";
import { prose } from "@flame/ui/tokens.stylex";

const styles = stylex.create({
  margin: { marginBlock: `calc(${prose.step} * 5)` },
});

/** The room around what stands apart in an answer, such as code or a picture. */
export const artifactMargin = styles.margin;
