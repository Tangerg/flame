import * as stylex from "@stylexjs/stylex";
import type { ReactNode, Ref } from "react";
import { DraftInput } from "./draft-input";
import { Icon, type IconGlyph } from "./font-scale";
import { SkeletonText } from "./skeleton";
import {
  color,
  leading,
  motion,
  radius,
  space,
  surface,
  type,
  weight,
} from "./tokens.stylex";
import { Tooltip } from "./tooltip";

const compact = "@container composer (width < 480px)";
const flat = ':is(:root[data-layout="classic"] *)';
const writing =
  ':has([data-slot="composer-input"]:focus, [data-slot="draft-input"]:focus, [aria-expanded="true"])';
const choosing = ':has([data-slot="composer-controls"] [aria-expanded="true"])';
const adding = ':has([data-slot="draft-actions"][data-follow-up])';
const styles = stylex.create({
  surface: {
    "--composer-fill": {
      default:
        "color-mix(in oklab, var(--app-composer-surface, var(--default)) 25%, var(--field-background))",
      [writing]: "var(--field-background)",
    },
    "--composer-edge": {
      default: "color-mix(in oklab, var(--foreground) 12%, transparent)",
      "@media (hover: hover)": {
        ":hover": "color-mix(in oklab, var(--foreground) 16%, transparent)",
      },
    },
    "--composer-depth": {
      default:
        "color-mix(in oklab, var(--shadow-cast, black) 20%, transparent)",
      [writing]:
        "color-mix(in oklab, var(--shadow-cast, black) 30%, transparent)",
    },
    "--composer-placeholder-opacity": { default: null, [choosing]: 0 },
    position: "relative",
    display: "flex",
    minWidth: 0,
    minHeight: "var(--composer-surface-min, 0px)",
    maxHeight: "var(--composer-surface-limit, none)",
    flexDirection: "column",
    containerType: "inline-size",
    containerName: "composer",
    overflow: "hidden",
    borderRadius: radius.composer,
    backgroundColor: {
      default: "var(--composer-fill)",
      [flat]: "color-mix(in oklab, var(--composer-fill) 86%, transparent)",
    },
    WebkitBackdropFilter: {
      default: null,
      [flat]: "var(--composer-backdrop, none)",
    },
    backdropFilter: { default: null, [flat]: "var(--composer-backdrop, none)" },
    boxShadow:
      "0 0 0 var(--hairline-width, 1px) var(--composer-edge), 0 3px 8px var(--composer-depth), 0 0 20px color-mix(in oklab, var(--shadow-cast, black) 22%, transparent)",
    caretColor: { default: "var(--focus)", [choosing]: "transparent" },
    transitionProperty: "background-color, box-shadow",
    transitionDuration: motion.fast,
    transitionTimingFunction: motion.easeState,
    outline: {
      default: null,
      "@media (forced-colors: active)": {
        default: "1px solid CanvasText",
        ':has([data-slot="composer-input"]:focus-visible, [data-slot="draft-input"]:focus-visible, [data-slot="composer-drop-cue"])':
          "var(--focus-ring)",
      },
    },
  },
  editor: {
    "--draft-travel": {
      default:
        "min(var(--composer-editor-top, 14px), var(--composer-editor-bottom, 8px))",
      ':has([data-slot="draft-attachments"][data-occupied])': "0px",
    },
    display: "flex",
    cursor: "text",
    minHeight: 0,
    flexDirection: "column",
    overflowY: "auto",
    overscrollBehavior: "contain",
    scrollPaddingBlock: space.s0_5,
    paddingBlockStart: "var(--composer-editor-top, 14px)",
    paddingBlockEnd: "var(--composer-editor-bottom, 8px)",
    paddingInlineStart: "var(--composer-editor-start, 1rem)",
    paddingInlineEnd: "var(--composer-editor-end, 1rem)",
  },
  status: {
    flexShrink: 0,
    paddingInlineStart: "var(--composer-editor-start, 1rem)",
    paddingInlineEnd: "var(--composer-editor-end, 1rem)",
    paddingBottom: { default: 0, ":not(:empty)": space.s2 },
    overflowWrap: "anywhere",
    color: color.muted,
    lineHeight: leading.body,
  },
  footer: {
    "--control-height-md": "var(--composer-control-height, 32px)",
    display: "flex",
    alignItems: "center",
    flexShrink: 0,
    flexWrap: { default: "nowrap", [compact]: "wrap", [adding]: "wrap" },
    justifyContent: "flex-end",
    rowGap: space.s2,
    columnGap: { default: space.s2, [compact]: space.s1 },
    paddingInline: "var(--composer-footer, 0.5rem)",
    paddingBlockEnd: "var(--composer-footer, 0.5rem)",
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
  drop: {
    position: "absolute",
    inset: 0,
    zIndex: 1,
    display: "flex",
    alignItems: "center",
    justifyContent: "center",
    gap: space.s2,
    paddingInline: "var(--composer-editor-start, 1rem)",
    borderRadius: "inherit",
    backgroundColor: surface.default,
    color: color.accentSoftForeground,
    pointerEvents: "none",
  },
  refused: { color: color.warningSoftForeground },
  dropLabel: {
    color: color.foreground,
    fontWeight: weight.medium,
    overflowWrap: "anywhere",
  },
});

export interface DraftBoxProps {
  children: ReactNode;
  before?: ReactNode;
  controls?: ReactNode;
  actions?: ReactNode;
  loadingLabel?: string;
  status?: { id: string; message?: string; visuallyHidden?: boolean };
  drop?: { label: string; icon: IconGlyph; refused?: boolean };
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
  return (
    <div
      {...props}
      ref={ref}
      data-slot="composer-root"
      data-surface-pending={loadingLabel ? "" : undefined}
      {...stylex.props(styles.surface)}
    >
      {drop && (
        <div
          data-slot="composer-drop-cue"
          role="status"
          {...stylex.props(styles.drop, drop.refused && styles.refused)}
        >
          <Icon glyph={drop.icon} size="lg" />
          <span {...stylex.props(styles.dropLabel, type.uiMd)}>
            {drop.label}
          </span>
        </div>
      )}
      <div
        {...stylex.props(styles.editor)}
        onMouseDown={(event) => {
          if (
            event.target !== event.currentTarget ||
            event.button !== 0 ||
            loadingLabel
          )
            return;
          event.preventDefault();
          if (onFocusEditor) onFocusEditor();
          else
            event.currentTarget
              .querySelector<HTMLTextAreaElement>('[data-slot="draft-input"]')
              ?.focus();
        }}
      >
        {before}
        {loadingLabel ? <SkeletonText label={loadingLabel} /> : children}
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
    </div>
  );
}
export const DraftBox = Object.assign(Box, { Input: DraftInput });
