import * as stylex from "@stylexjs/stylex";
import { useRef, type ReactNode, type Ref } from "react";
import { RAISED_SURFACE } from "../control-surface";
import { DraftInput } from "./draft-input";
import { FileDrop, type FileDropCue } from "./file-drop";
import { useSharedRef } from "../shared-ref";
import { SkeletonText } from "../basic/skeleton";
import { SuggestionFrameContext } from "./suggestion-popup";
import { color, draft, leading, motion, space, type } from "../tokens.stylex";
import { Tooltip } from "../basic/tooltip";

const compact = "@container composer (width < 480px)";
const writing =
  ':has(:is([data-slot="draft-input"], [data-slot="draft-frame"]):focus-within, [aria-expanded="true"])';
const choosing = ':has([data-slot="composer-controls"] [aria-expanded="true"])';
const adding = ':has([data-slot="draft-actions"][data-follow-up])';
const styles = stylex.create({
  surface: {
    "--raised-edge": {
      default: "color-mix(in oklab, var(--foreground) 12%, transparent)",
      "@media (hover: hover)": {
        ":hover": "color-mix(in oklab, var(--foreground) 16%, transparent)",
      },
    },
    "--raised-depth": {
      default: "color-mix(in oklab, var(--shadow-cast) 20%, transparent)",
      [writing]: "color-mix(in oklab, var(--shadow-cast) 30%, transparent)",
    },
    "--draft-placeholder": { default: null, [choosing]: 0 },
    display: "flex",
    flexDirection: "column",
    containerType: "inline-size",
    containerName: "composer",
    overflow: "hidden",
    backgroundColor: {
      default:
        "color-mix(in oklab, var(--default) 10%, var(--field-background))",
      [writing]: "var(--field-background)",
    },
    caretColor: { default: "var(--focus)", [choosing]: "transparent" },
    transitionProperty: "background-color, box-shadow",
    transitionDuration: motion.fast,
    transitionTimingFunction: motion.easeState,
    outline: {
      default: null,
      "@media (forced-colors: active)": {
        default: "1px solid CanvasText",
        ':has(:is([data-slot="draft-input"], [data-slot="draft-frame"]):focus-within, [data-slot="file-drop-cue"])':
          "var(--focus-ring)",
      },
    },
  },
  editor: {
    "--draft-inset": draft.textStart,
    "--draft-travel": {
      default: draft.below,
      ':has([data-slot="draft-attachments"][data-occupied])': "0px",
    },
    display: "flex",
    cursor: "text",
    minHeight: 0,
    flexDirection: "column",
    overflowY: "auto",
    overscrollBehavior: "contain",
    scrollPaddingBlock: space.s0_5,
    paddingBlockStart: draft.above,
    paddingBlockEnd: draft.below,
    paddingInline: draft.textStart,
  },
  status: {
    flexShrink: 0,
    paddingInline: draft.textStart,
    paddingBottom: { default: 0, ":not(:empty)": space.s2 },
    overflowWrap: "anywhere",
    color: color.muted,
    lineHeight: leading.body,
  },
  footer: {
    display: "flex",
    alignItems: "center",
    flexShrink: 0,
    flexWrap: { default: "nowrap", [compact]: "wrap", [adding]: "wrap" },
    justifyContent: "flex-end",
    rowGap: space.s2,
    columnGap: { default: space.s2, [compact]: space.s1 },
    paddingInline: draft.edge,
    paddingBlockEnd: draft.edge,
  },
  group: {
    display: "flex",
    alignItems: "center",
    minWidth: 0,
    maxWidth: "100%",
    gap: { default: space.s2, [compact]: space.s1 },
  },
  controls: { marginInlineEnd: "auto" },
  actions: {
    display: { default: "flex", [adding]: "contents" },
    justifyContent: "end",
  },
});

export interface DraftBoxProps {
  children: ReactNode;
  before?: ReactNode;
  controls?: ReactNode;
  actions?: ReactNode;
  loadingLabel?: string;
  status?: { id: string; message?: string; visuallyHidden?: boolean };
  drop?: FileDropCue;
  onFocusEditor?(): void;
  footerRef?: Ref<HTMLDivElement>;
  ref?: Ref<HTMLDivElement>;
}

function Box({
  children,
  before,
  controls,
  actions,
  loadingLabel,
  status,
  drop,
  onFocusEditor,
  footerRef,
  ref,
  ...props
}: DraftBoxProps) {
  const box = useRef<HTMLDivElement>(null);
  return (
    <FileDrop
      {...props}
      ref={useSharedRef(box, ref)}
      drop={drop}
      data-slot="composer-root"
      data-surface-pending={loadingLabel ? "" : undefined}
      {...stylex.props(RAISED_SURFACE.face, styles.surface)}
    >
      <div
        {...stylex.props(styles.editor)}
        onMouseDown={(event) => {
          if (
            event.target !== event.currentTarget ||
            event.button !== 0 ||
            loadingLabel
          ) {
            return;
          }
          event.preventDefault();
          if (onFocusEditor) {
            onFocusEditor();
          } else {
            event.currentTarget
              .querySelector<HTMLTextAreaElement>('[data-slot="draft-input"]')
              ?.focus();
          }
        }}
      >
        {before}
        {loadingLabel ? (
          <SkeletonText label={loadingLabel} />
        ) : (
          <SuggestionFrameContext value={box}>
            {children}
          </SuggestionFrameContext>
        )}
      </div>
      {status && (
        <div
          id={status.id}
          role="status"
          className={
            status.visuallyHidden
              ? "sr-only"
              : stylex.props(styles.status, type.uiSm).className
          }
        >
          {status.message}
        </div>
      )}
      {(controls != null || actions != null) && (
        <div
          ref={footerRef}
          data-slot="composer-footer"
          {...stylex.props(styles.footer)}
        >
          {controls != null && (
            <Tooltip.ButtonGroup
              data-slot="composer-controls"
              placement="top start"
              {...stylex.props(styles.group, styles.controls)}
            >
              {controls}
            </Tooltip.ButtonGroup>
          )}
          {actions != null && (
            <Tooltip.ButtonGroup
              placement="top end"
              {...stylex.props(styles.group, styles.actions)}
            >
              {actions}
            </Tooltip.ButtonGroup>
          )}
        </div>
      )}
    </FileDrop>
  );
}
export const DraftBox = Object.assign(Box, { Input: DraftInput });
