import * as stylex from "@stylexjs/stylex";
import { clsx as cn } from "clsx";
import { WrapText } from "@flame/icons/react";
import {
  createContext,
  use,
  useImperativeHandle,
  useLayoutEffect,
  useRef,
  useSyncExternalStore,
  type ComponentPropsWithRef,
  type ComponentPropsWithoutRef,
  type ReactElement,
  type Ref,
} from "react";
import { ARTIFACT_SURFACE } from "./artifact-surface";
import { CopyButton } from "./copy-button";
import { isImeKey } from "./keyboard";
import { presentCodeContent } from "./reading-text";
import {
  scrollReaderWithForeignSelection,
  selectAllInReader,
} from "./reader-selection";
import {
  scrollWithHorizontalArrow,
  trackHorizontalScroll,
} from "./scroll-region";
import { ScrollFrame } from "./scroll-frame";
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
  space,
  surface,
  type,
  weight,
} from "./tokens.stylex";
import { ToggleButton } from "./toggle-button";
import { Tooltip } from "./tooltip";
import { Icon } from "./font-scale";

let wrapCode = false;
const wrapListeners = new Set<() => void>();

function subscribeWrap(listener: () => void): () => void {
  wrapListeners.add(listener);
  return () => wrapListeners.delete(listener);
}

const readWrap = () => wrapCode;

/** Set around code that must not be read in part, such as a command to allow. */
export const WholeCodeContext = createContext(false);

export function useCodeWrap(): boolean {
  const isWhole = use(WholeCodeContext);
  const isWrapped = useSyncExternalStore(subscribeWrap, readWrap, readWrap);
  return isWhole || isWrapped;
}

export function setCodeWrap(next: boolean): void {
  if (wrapCode === next) return;
  wrapCode = next;
  for (const listener of wrapListeners) listener();
}

export interface CodeActionLabels {
  copy: string;
  copied: string;
  wrap: string;
  unwrap: string;
}

// The border keeps scrolling glyphs outside the inset focus perimeter.
const SOURCE_EDGE = "var(--focus-inset-edge)";

const styles = stylex.create({
  frame: {
    // Pinned line numbers and changed lines paint themselves over this.
    "--code-face": surface.card,
    "--code-wrap-opacity": {
      "@media (hover: hover)": { ":not(:hover, :focus-within)": 0 },
    },
    display: "flex",
    flexDirection: "column",
    minWidth: 0,
    maxWidth: "100%",
    overflow: "hidden",
  },
  wrap: { opacity: "var(--code-wrap-opacity, 1)" },
  literalFrame: {
    minHeight: 0,
    maxHeight: "var(--code-max-height, min(36rem, 80dvh))",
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
  code: {
    "--diffs-gap-block": "0px",
    margin: 0,
    flex: "1 1 auto",
    minHeight: 0,
    minWidth: 0,
    maxWidth: "100%",
    maxHeight: "var(--code-max-height, min(28rem, 60vh))",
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

export function CodeFrame({
  children,
  bounded = false,
  className,
  styles: extra,
  ...props
}: Omit<ComponentPropsWithRef<"div">, "style"> & {
  "data-slot"?: string;
  bounded?: boolean;
  styles?: stylex.StyleXArray<stylex.StyleXStyles | null | false>;
}) {
  const styled = stylex.props(
    ARTIFACT_SURFACE.face,
    styles.frame,
    bounded && [styles.literalFrame, type.code],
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
        className={stylex.props(!wrapped && styles.wrap).className}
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
  copyReveal?: { "data-reveal": string; className: string };
}

export function CodeActions({
  code,
  labels,
  wrappable = true,
  copyable = true,
  copyReveal,
  className,
  children,
  ...props
}: Omit<ComponentPropsWithoutRef<"span">, "style"> & CodeActionsProps) {
  const styled = stylex.props(styles.actions);
  return (
    <span {...props} {...styled} className={cn(styled.className, className)}>
      {children}
      {wrappable && <CodeWrapButton labels={labels} />}
      {copyable && (
        <CopyButton
          {...copyReveal}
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
  copyReveal,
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
        copyReveal={copyReveal}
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
        if (event.cancelable && !isImeKey(event.nativeEvent))
          scrollWithHorizontalArrow(event);
        scrollReaderWithForeignSelection(event, "both", "nearest");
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
    <CodeFrame bounded data-slot="code-block" styles={ARTIFACT_SURFACE.source}>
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
