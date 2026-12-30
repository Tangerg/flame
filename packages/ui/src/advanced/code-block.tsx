import * as stylex from "@stylexjs/stylex";
import { clsx as cn } from "clsx";
import { WrapText } from "@flame/icons/react";
import {
  use,
  useImperativeHandle,
  useLayoutEffect,
  useRef,
  type ComponentPropsWithRef,
  type ComponentPropsWithoutRef,
  type ReactElement,
  type Ref,
} from "react";
import { actionVisibility } from "../action-visibility";
import { ARTIFACT_SURFACE } from "./artifact-surface";
import {
  setCodeWrap,
  useCodeWrap,
  WholeCodeContext,
  type CodeActionLabels,
} from "../code-actions";
import { CopyButton } from "../basic/copy-button";
import { presentCodeContent } from "./reading-text";
import { selectAllInReader } from "../reader-selection";
import { trackHorizontalScroll } from "../basic/scroll-region";
import { ScrollFrame } from "../basic/scroll-frame";
import {
  literalSourceStyles,
  useCodeSource,
  useDiffSource,
  type CodeSourceProps,
  type DiffSourceProps,
} from "./source-renderers";
import {
  color,
  font,
  leading,
  motion,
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

const styles = stylex.create({
  frame: {
    [room.sourceFace]: surface.card,
    display: "flex",
    flexDirection: "column",
    minWidth: 0,
    maxWidth: "100%",
    overflow: "hidden",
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
  quiet: {
    transitionProperty: "opacity",
    transitionDuration: motion.fast,
    transitionTimingFunction: motion.easeState,
  },
  code: {
    "--diffs-gap-block": "0px",
    margin: 0,
    flex: "1 1 auto",
    minHeight: 0,
    minWidth: 0,
    maxWidth: "100%",
    overflow: "auto",
    overscrollBehavior: "contain auto",
    borderWidth: SOURCE_EDGE,
    borderStyle: "solid",
    borderColor: "transparent",
    whiteSpace: "pre",
    paddingInline: `calc(${space.s4} - ${SOURCE_EDGE})`,
    paddingBlockStart: 0,
    paddingBlockEnd: `calc(${space.s4} - ${SOURCE_EDGE})`,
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
  bounded = false,
  className,
  styles: extra,
  ...props
}: Omit<ComponentPropsWithRef<"div">, "style"> & {
  /** Scrolls what does not fit the height that source may have here. */
  bounded?: boolean;
  styles?: stylex.StyleXArray<stylex.StyleXStyles | null | false>;
}) {
  const styled = stylex.props(
    ARTIFACT_SURFACE.face,
    actionVisibility.host,
    styles.frame,
    bounded && [vocab.sourceHeight, styles.literalFrame, type.code],
    extra,
  );
  return (
    <div
      data-slot="code-frame"
      {...props}
      {...styled}
      className={cn(styled.className, className)}
    >
      {children}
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
    <Tooltip>
      <ToggleButton
        className={stylex.props(!wrapped && actionVisibility.shown).className}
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
  const styled = stylex.props(
    styles.actions,
    quiet && [actionVisibility.shown, styles.quiet],
  );
  return (
    <span {...props} {...styled} className={cn(styled.className, className)}>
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

export function CodeBody({
  children,
  label,
  language = "text",
  lineRange,
  styles: extra,
  ref,
}: {
  children: string | ReactElement;
  label: string;
  language?: string;
  lineRange?: CodeSourceProps["lineRange"];
  styles?: stylex.StyleXArray<stylex.StyleXStyles | null | false>;
  ref?: Ref<HTMLDivElement>;
}) {
  const wrapped = useCodeWrap();
  const Source = useCodeSource();
  const selectionContentRef = useRef<Element | null>(null);
  const viewport = useRef<HTMLDivElement>(null);
  useImperativeHandle(ref, () => viewport.current!, []);
  useLayoutEffect(() => {
    const body = viewport.current;
    if (wrapped || !body) return;
    return trackHorizontalScroll(body).disconnect;
  }, [wrapped]);
  return (
    <ScrollFrame
      ref={viewport}
      dir="ltr"
      role="region"
      aria-label={label}
      tabIndex={0}
      data-slot="code-body"
      data-focus-inset=""
      data-wrap={wrapped}
      onKeyDown={(event) => {
        selectAllInReader(
          event,
          selectionContentRef.current ?? event.currentTarget,
        );
      }}
      {...stylex.props(
        styles.code,
        lineRange && styles.numbered,
        type.code,
        wrapped && literalSourceStyles.wrapped,
        extra,
      )}
    >
      {typeof children === "string" ? (
        <Source
          source={children}
          language={language}
          lineRange={lineRange}
          wrapped={wrapped}
          selectionContentRef={selectionContentRef}
          onContentRendered={presentCodeContent}
        />
      ) : (
        children
      )}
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
  return (
    <CodeFrame bounded styles={ARTIFACT_SURFACE.source}>
      <CodeCaption
        language={caption ?? language}
        code={children}
        labels={labels}
      />
      <CodeBody ref={sourceBodyRef} label={label} language={language || "text"}>
        {children}
      </CodeBody>
    </CodeFrame>
  );
}
