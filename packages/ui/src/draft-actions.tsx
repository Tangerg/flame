import { ArrowUp, Stop } from "@flame/icons/react";
import * as stylex from "@stylexjs/stylex";
import { motion } from "motion/react";
import { Button } from "./button";
import { useFocusExit } from "./focus";
import { Icon, type IconGlyph } from "./font-scale";
import {
  reducedSelectionTransition,
  selectionTransition,
  useMotionDisabled,
} from "./selection-motion";
import { corner, space } from "./tokens.stylex";
import { Tooltip } from "./tooltip";

const styles = stylex.create({
  actions: {
    display: "flex",
    alignItems: "center",
    flexShrink: 0,
    maxWidth: "100%",
  },
  control: { display: "flex", flexShrink: 0 },
  additional: { display: "flex", minWidth: 0, marginInlineEnd: space.s2 },
  follow: {
    paddingInline: space.s3,
    gap: space.s1,
    overflowWrap: "anywhere",
  },
});

export interface DraftAction {
  label: string;
  onClick(): void;
  disabled?: boolean;
  isPending?: boolean;
  shortcut?: string;
}

export interface DraftActionsProps {
  send: DraftAction & { descriptionId?: string; dialogIcon?: IconGlyph };
  stop?: DraftAction & {
    isAside?: boolean;
    followUp?: { label: string; shortLabel: string };
  };
  onFocusExit(): void;
  focusableWhenDisabled?: boolean;
}

export function DraftActions({
  send,
  stop,
  focusableWhenDisabled,
  onFocusExit,
}: DraftActionsProps) {
  const action = stop ?? send;
  const release = useFocusExit(onFocusExit);
  const still = useMotionDisabled();
  const dialog = !stop && !!send.dialogIcon;
  const follow = stop?.followUp;
  const secondary = stop ? stop.isAside : send.disabled && !send.isPending;

  return (
    <span
      data-slot="draft-actions"
      data-follow-up={follow ? "" : undefined}
      onMouseDown={(event) => {
        if (
          event.button === 0 &&
          !(event.target as Element).closest("button")
        ) {
          event.preventDefault();
        }
      }}
      {...stylex.props(styles.actions)}
    >
      {follow && (
        <motion.span
          ref={release}
          initial={still ? false : { opacity: 0, scale: 0.95 }}
          animate={{ opacity: 1, scale: 1 }}
          transition={still ? reducedSelectionTransition : selectionTransition}
          {...stylex.props(styles.additional)}
        >
          <Button
            focusableWhenDisabled={focusableWhenDisabled}
            disabled={send.disabled}
            isPending={send.isPending}
            aria-label={follow.label}
            aria-describedby={send.descriptionId}
            onClick={send.onClick}
            variant="primary"
            size="md"
            {...stylex.props(corner.pill, styles.follow)}
          >
            {!send.isPending && (
              <Icon glyph={ArrowUp} size={16} data-glyph="full" />
            )}
            {follow.shortLabel}
          </Button>
        </motion.span>
      )}
      <span
        key={stop ? "stop" : dialog ? "dialog" : "send"}
        ref={release}
        {...stylex.props(styles.control)}
      >
        <Tooltip.Button
          shortcut={
            dialog || action.disabled || action.isPending
              ? undefined
              : action.shortcut
          }
          focusableWhenDisabled={focusableWhenDisabled}
          disabled={action.disabled}
          isPending={action.isPending}
          aria-label={action.label}
          aria-describedby={stop ? undefined : send.descriptionId}
          aria-haspopup={dialog ? "dialog" : undefined}
          onClick={action.onClick}
          variant={follow ? "ghost" : secondary ? "tertiary" : "primary"}
          isIconOnly
          size="md"
          {...stylex.props(corner.pill)}
        >
          <motion.span
            {...stylex.props(styles.control)}
            initial={
              still
                ? false
                : stop
                  ? { scale: 1.35, opacity: 0.5 }
                  : { y: 3, scale: 0.8, opacity: 0.5 }
            }
            animate={{ y: 0, scale: 1, opacity: 1 }}
            transition={
              still ? reducedSelectionTransition : selectionTransition
            }
          >
            <Icon
              glyph={stop ? Stop : (send.dialogIcon ?? ArrowUp)}
              size={stop ? 16 : "lg"}
              data-glyph="full"
            />
          </motion.span>
        </Tooltip.Button>
      </span>
    </span>
  );
}
