import * as stylex from "@stylexjs/stylex";
import { useMessageUnderWay } from "@/features/agent/public/input";
import { ThinkingLine } from "@/features/chat/public/tools/rendering";

interface WaitProps {
  /** Whether it waits for a Run that is still to start. */
  opening?: boolean;
  /** Since when the model is at it. */
  since?: number;
  styles?: stylex.StyleXStyles;
}

export function ReplyWait({ waiting, ...props }: WaitProps & { waiting: boolean }) {
  // The first assistant row takes the same place. An exit would paint both labels.
  return waiting ? <Waiting {...props} /> : null;
}

function Waiting({ opening = false, since, styles }: WaitProps) {
  const underWay = useMessageUnderWay();
  if (opening && !underWay) return null;
  return (
    <div role="status" {...stylex.props(styles)}>
      <ThinkingLine since={since} />
    </div>
  );
}
