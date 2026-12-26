import * as stylex from "@stylexjs/stylex";
import { controlStyles } from "./control.styles";
import { motion } from "./tokens.stylex";

const timing = `${motion.fast} ${motion.easeState}`;
const styles = stylex.create({
  highlight: {
    "@layer components": {
      transition: `color ${timing}, fill-opacity ${timing}`,
    },
  },
  transform: {
    "@layer components": {
      transition: `color ${timing}, transform ${timing}`,
    },
  },
  sample: {
    "@layer components": {
      transition: `fill-opacity ${timing}, stroke ${timing}, r ${timing}`,
    },
  },
  fraction: { "@layer components": { transition: `width ${timing}` } },
});

// Switching the transition property off also cancels a transition in flight.
export const readingMotion = {
  highlight: [styles.highlight, controlStyles.reduceTransition],
  transform: [styles.transform, controlStyles.reduceTransition],
  sample: [styles.sample, controlStyles.reduceTransition],
  fraction: [styles.fraction, controlStyles.reduceTransition],
};
