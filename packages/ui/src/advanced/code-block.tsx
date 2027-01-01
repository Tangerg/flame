import * as stylex from "@stylexjs/stylex";
import { clsx as cn } from "clsx";
import { WrapText } from "@flame/icons/react";
import {
  use,
  useLayoutEffect,
  useRef,
  type ComponentPropsWithRef,
  type ComponentPropsWithoutRef,
  type ReactNode,
  type Ref,
} from "react";
import { actionVisibility } from "../action-visibility";
import { clipboardCode } from "../clipboard";
import {
  setCodeWrap,
  useCodeWrap,
  WholeCodeContext,
  type CodeActionLabels,
} from "../code-actions";
import { CopyButton } from "../basic/copy-button";
import { copyReaderSelection, selectAllInReader } from "../reader-selection";
import { onResize } from "../resize";
import { trackHorizontalScroll } from "../basic/scroll-region";
import { ScrollFrame } from "../basic/scroll-frame";
import { useSharedRef } from "../shared-ref";
import { CodeLines, type ArrivingCode } from "./code-lines";
import {
  literalSourceStyles,
  useDiffSource,
  type DiffSourceProps,
} from "./source-renderers";
import {
  color,
  edge,
  font,
  layout,
  leading,
  radius,
  room,
  space,
  surface,
  type,
  weight,
} from "../tokens.stylex";
import { ToggleButton } from "../basic/toggle-button";
import { Tooltip } from "../basic/tooltip";
import { Icon } from "../basic/font-scale";
import { vocab } from "../vocabulary";

// The border keeps scrolling glyphs outside the inset focus perimeter.
const SOURCE_EDGE = "var(--focus-inset-edge)";
const OPENS_FRAME = ":is([data-slot='code-frame'] > :first-child > *)";

const styles = stylex.create({
  frame: {
    [room.ground]: surface.card,
    position: "relative",
    display: "flex",
    flexDirection: "column",
    minWidth: 0,
    maxWidth: "100%",
    overflow: "hidden",
    borderWidth: edge.control,
    borderStyle: "solid",
    borderColor: surface.border,
    borderRadius: radius.lg,
    backgroundColor: surface.card,
  },
  source: {
    [room.ground]: room.sourceFill,
    borderWidth: 0,
    backgroundColor: room.sourceFill,
  },
  canvas: {
    [room.ground]: surface.canvas,
    backgroundColor: surface.canvas,
  },
  literalFrame: {
    minHeight: 0,
    fontFamily: font.mono,
    fontVariantLigatures: "none",
    lineHeight: leading.relaxed,
  },
  caption: {
    display: "flex",
    flexWrap: "wrap",
    flexShrink: 0,
    alignItems: "center",
    gap: space.s1,
    minHeight: "calc(var(--control-height-xs) + var(--spacing) * 2)",
    paddingBlock: space.s1_5,
    paddingInlineStart: space.s4,
    paddingInlineEnd: space.s2,
    fontFamily: font.sans,
  },
  language: {
    flex: "1 0 auto",
    maxWidth: "100%",
    overflow: "hidden",
    textOverflow: "ellipsis",
    whiteSpace: "nowrap",
    color: color.muted,
    fontWeight: weight.medium,
  },
  actions: {
    display: "flex",
    flexWrap: "wrap",
    alignItems: "center",
    justifyContent: "flex-end",
    gap: space.s1,
    minWidth: 0,
    maxWidth: "100%",
    marginInlineStart: "auto",
  },
  // Centered on the first line, which can reach beneath them.
  corner: {
    position: "absolute",
    zIndex: 1,
    insetBlockStart: `calc(${space.s3} + (1lh - ${layout.controlHeightSm}) / 2)`,
    insetInlineEnd: space.s2,
    borderRadius: radius.button,
    lineHeight: leading.relaxed,
  },
  code: {
    margin: 0,
    flex: "1 1 auto",
    minHeight: 0,
    minWidth: 0,
    maxWidth: "100%",
    overscrollBehavior: "contain auto",
    borderWidth: SOURCE_EDGE,
    borderStyle: "solid",
    borderColor: "transparent",
    whiteSpace: "pre",
    paddingInline: `calc(${space.s4} - ${SOURCE_EDGE})`,
    paddingBlockStart: {
      default: 0,
      [OPENS_FRAME]: `calc(${space.s3} - ${SOURCE_EDGE})`,
    },
    paddingBlockEnd: {
      default: `calc(${space.s4} - ${SOURCE_EDGE})`,
      [OPENS_FRAME]: `calc(${space.s3} - ${SOURCE_EDGE})`,
    },
    fontFamily: font.mono,
    fontVariantLigatures: "none",
    lineHeight: leading.relaxed,
  },
  numbered: {
    paddingInlineStart: 0,
    paddingBlockStart: `calc(${space.s2} - ${SOURCE_EDGE})`,
    paddingBlockEnd: `calc(${space.s2} - ${SOURCE_EDGE})`,
  },
});

/**
 * What source stands in. Its `quiet` actions, and the switch that wraps lines, show while the
 * pointer or the keyboard is in it.
 */
export function CodeFrame({
  children,
  actions,
  bounded = false,
  plane = "card",
  className,
  ...props
}: Omit<ComponentPropsWithRef<"div">, "style"> & {
  /** Commands over its corner, shown on approach, for source without a caption. */
  actions?: ReactNode;
  /** Scrolls what does not fit the height that source may have here. */
  bounded?: boolean;
  /** `source` has no edge, and `canvas` stands out from the card around it. */
  plane?: "card" | "source" | "canvas";
}) {
  const styled = stylex.props(
    styles.frame,
    plane !== "card" && styles[plane],
    bounded && [vocab.sourceHeight, styles.literalFrame, type.code],
  );
  return (
    <div
      data-slot="code-frame"
      data-approach="text"
      {...props}
      {...styled}
      className={cn(styled.className, className)}
    >
      {children}
      {actions && (
        <span
          data-on-approach="text"
          {...stylex.props(
            vocab.ground,
            type.code,
            styles.corner,
            actionVisibility.shown,
          )}
        >
          {actions}
        </span>
      )}
    </div>
  );
}

export function CodeWrapButton({
  labels,
}: {
  labels: Pick<CodeActionLabels, "wrap" | "unwrap">;
}) {
  const wrapped = useCodeWrap();
  const label = wrapped ? labels.unwrap : labels.wrap;
  if (use(WholeCodeContext)) return null;
  return (
    <span
      data-on-approach="text"
      {...stylex.props(vocab.line, !wrapped && actionVisibility.shown)}
    >
      <Tooltip>
        <ToggleButton
          pressed={wrapped}
          onPressedChange={setCodeWrap}
          aria-label={label}
          variant="ghost"
          isIconOnly
          size="sm"
        >
          <Icon glyph={WrapText} />
        </ToggleButton>
        <Tooltip.Content>{label}</Tooltip.Content>
      </Tooltip>
    </span>
  );
}

interface CodeActionsProps {
  code: string | (() => string);
  labels: CodeActionLabels;
  wrappable?: boolean;
  copyable?: boolean;
}

/** Copies source and wraps its lines. Pass further actions as children. */
export function CodeActions({
  code,
  labels,
  wrappable = true,
  copyable = true,
  quiet = false,
  className,
  children,
  ...props
}: Omit<ComponentPropsWithoutRef<"span">, "style"> &
  CodeActionsProps & {
    /** Shown only while the pointer or the keyboard is in the frame. */
    quiet?: boolean;
  }) {
  const styled = stylex.props(styles.actions, quiet && actionVisibility.shown);
  return (
    <span
      data-on-approach="text"
      {...props}
      {...styled}
      className={cn(styled.className, className)}
    >
      {children}
      {wrappable && <CodeWrapButton labels={labels} />}
      {copyable && (
        <CopyButton
          material={code}
          label={labels.copy}
          copiedLabel={labels.copied}
        />
      )}
    </span>
  );
}

export function CodeCaption({
  language,
  code,
  labels,
  wrappable,
  copyable,
  children,
  ...props
}: Omit<ComponentPropsWithoutRef<"div">, "className" | "style"> &
  CodeActionsProps & {
    language?: string;
  }) {
  return (
    <div
      {...props}
      data-slot="code-caption"
      {...stylex.props(styles.caption, type.uiXs)}
    >
      {language && <span {...stylex.props(styles.language)}>{language}</span>}
      <CodeActions
        code={code}
        labels={labels}
        wrappable={wrappable}
        copyable={copyable}
      >
        {children}
      </CodeActions>
    </div>
  );
}

/** Keeps the last line in view until the reader scrolls away from it. */
function followEnd(viewport: HTMLElement, source: HTMLElement): () => void {
  let pinned = true;
  const follow = () => {
    if (pinned) viewport.scrollTop = viewport.scrollHeight;
  };
  const notice = () => {
    const below =
      viewport.scrollHeight - viewport.clientHeight - viewport.scrollTop;
    pinned = below <= 1;
  };
  const stop = onResize([source], () => follow);
  viewport.addEventListener("scroll", notice, { passive: true });
  return () => {
    stop();
    viewport.removeEventListener("scroll", notice);
    // The last line comes in with the end.
    follow();
  };
}

export function CodeBody({
  children,
  label,
  language = "text",
  firstLine,
  arriving,
  followsEnd = false,
  ref,
}: {
  children: string;
  label: string;
  language?: string;
  /** The number of its first line. Without it no line is numbered. */
  firstLine?: number;
  /** The end of source that is still being written. */
  arriving?: ArrivingCode;
  /**
   * Keeps the last line in view while more comes in, until the reader scrolls
   * away from it.
   */
  followsEnd?: boolean;
  ref?: Ref<HTMLDivElement>;
}) {
  const wrapped = useCodeWrap();
  const source = useRef<HTMLElement>(null);
  const viewport = useRef<HTMLDivElement>(null);
  useLayoutEffect(() => {
    const body = viewport.current;
    if (wrapped || !body) return;
    return trackHorizontalScroll(body);
  }, [wrapped]);
  useLayoutEffect(() => {
    if (followsEnd) return followEnd(viewport.current!, source.current!);
  }, [followsEnd]);
  return (
    <ScrollFrame
      ref={useSharedRef(viewport, ref)}
      dir="ltr"
      label={label}
      focusMode="always"
      data-slot="code-body"
      data-focus-inset=""
      data-wrap={wrapped}
      onKeyDown={(event) => selectAllInReader(event, source.current!)}
      onCopy={(event) => {
        const copied = copyReaderSelection(event, children, source.current!);
        if (copied === children) {
          event.clipboardData.setData(
            "text/html",
            clipboardCode(copied).outerHTML,
          );
        }
      }}
      {...stylex.props(
        styles.code,
        firstLine !== undefined && styles.numbered,
        type.code,
        wrapped && literalSourceStyles.wrapped,
      )}
    >
      <CodeLines
        ref={source}
        source={children}
        language={language}
        firstLine={firstLine}
        wrapped={wrapped}
        arriving={arriving}
      />
    </ScrollFrame>
  );
}

export function DiffBody(props: Omit<DiffSourceProps, "wrapped">) {
  const wrapped = useCodeWrap();
  const Source = useDiffSource();
  return <Source {...props} wrapped={wrapped} />;
}

export function CodeBlock({
  children,
  label,
  caption,
  language,
  labels,
  sourceBodyRef,
}: {
  children: string;
  label: string;
  caption?: string;
  language?: string;
  labels: CodeActionLabels;
  sourceBodyRef?: Ref<HTMLDivElement>;
}) {
  const name = caption ?? language;
  return (
    <CodeFrame
      bounded
      plane="source"
      actions={!name && <CodeActions code={children} labels={labels} />}
    >
      {name && <CodeCaption language={name} code={children} labels={labels} />}
      <CodeBody ref={sourceBodyRef} label={label} language={language || "text"}>
        {children}
      </CodeBody>
    </CodeFrame>
  );
}
