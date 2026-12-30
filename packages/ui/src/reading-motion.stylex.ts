import * as stylex from "@stylexjs/stylex";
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
  // Without the property a transition in flight ends too.
  followed: {
    "@layer components": {
      transitionProperty: { ':is([data-reduce-motion="true"] *)': "none" },
    },
  },
});

export const readingMotion = {
  highlight: [styles.highlight, styles.followed],
  transform: [styles.transform, styles.followed],
  sample: [styles.sample, styles.followed],
  fraction: [styles.fraction, styles.followed],
};
