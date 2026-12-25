import * as stylex from "@stylexjs/stylex";
import { vocab } from "@flame/ui";

// Installed component bundles use host UI styles without StyleX compilation.
const REMINDER = {
  display: "-webkit-box",
  WebkitBoxOrient: "vertical",
  WebkitLineClamp: 3,
  overflow: "hidden",
} as const;

/** Words of a material, set as its reader sets them, so that columns stay columns. */
export const SourceWords = ({
  children,
  isReminder,
}: {
  children: string;
  /** The first lines are enough to know them again. */
  isReminder?: boolean;
}) => (
  <span
    {...stylex.props(vocab.mono, vocab.wrapText)}
    style={isReminder ? REMINDER : undefined}
  >
    {children}
  </span>
);
