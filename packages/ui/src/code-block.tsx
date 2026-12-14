import * as stylex from "@stylexjs/stylex";
import { clsx as cn } from "clsx";
import { Copy, UnfoldHorizontal, WrapText } from "@flame/icons/react";
import {
  useCallback,
  useLayoutEffect,
  useRef,
  useSyncExternalStore,
  type ComponentPropsWithRef,
  type ComponentPropsWithoutRef,
  type ReactElement,
  type Ref,
} from "react";
import { ARTIFACT_SURFACE } from "./artifact-surface";
import { useCopy } from "./clipboard";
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
import {
  literalSourceStyles,
  useCodeSource,
  useDiffSource,
  type DiffSourceProps,
} from "./source-renderers";
import { color, font, leading, space, type, weight } from "./tokens.stylex";
import { Button } from "./button";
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

export function useCodeWrap(): boolean {
  return useSyncExternalStore(subscribeWrap, readWrap, readWrap);
}

function setCodeWrap(next: boolean): void {
  if (wrapCode === next) return;
  wrapCode = next;
  for (const listener of wrapListeners) listener();
}

export interface CodeActionLabels {
  copy: string;
  wrap: string;
  unwrap: string;
}

const ENGLISH_CODE_ACTIONS: CodeActionLabels = {
  copy: "Copy code",
  wrap: "Enable word wrap",
  unwrap: "Disable word wrap",
};

// The border keeps scrolling glyphs outside the inset focus perimeter.
const SOURCE_EDGE = "var(--focus-inset-edge)";

const styles = stylex.create({
  frame: {
    display: "flex",
    flexDirection: "column",
    minWidth: 0,
    maxWidth: "100%",
    overflow: "hidden",
  },
  literalFrame: {
    minHeight: 0,
    maxHeight: "min(36rem, 80dvh)",
    fontFamily: font.mono,
    lineHeight: leading.relaxed,
  },
  caption: {
    display: "flex",
    flexWrap: "wrap",
    flexShrink: 0,
    alignItems: "center",
    gap: space.s1,
    minHeight: "calc(var(--control-height-xs) + var(--spacing) * 2)",
    paddingBlock: space.s1,
    paddingInlineStart: space.s3,
    paddingInlineEnd: space.s1_5,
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
    margin: 0,
    flex: "1 1 auto",
    minHeight: 0,
    minWidth: 0,
    maxWidth: "100%",
    maxHeight: "min(28rem,60vh)",
    overflow: "auto",
    overscrollBehavior: "contain auto",
    borderWidth: SOURCE_EDGE,
    borderStyle: "solid",
    borderColor: "transparent",
    whiteSpace: "pre",
    paddingInline: `calc(${space.s3} - ${SOURCE_EDGE})`,
    paddingBlockStart: space.s0_5,
    paddingBlockEnd: space.s3,
    fontFamily: font.mono,
    lineHeight: leading.relaxed,
    userSelect: "text",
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
  labels = ENGLISH_CODE_ACTIONS,
}: {
  labels?: Pick<CodeActionLabels, "wrap" | "unwrap">;
}) {
  const wrapped = useCodeWrap();
  const label = wrapped ? labels.unwrap : labels.wrap;
  return (
    <Tooltip>
      <ToggleButton
        pressed={wrapped}
        onPressedChange={setCodeWrap}
        aria-label={label}
        variant="ghost"
        isIconOnly
        size="sm"
      >
        <Icon glyph={wrapped ? WrapText : UnfoldHorizontal} />
      </ToggleButton>
      <Tooltip.Content>{label}</Tooltip.Content>
    </Tooltip>
  );
}

interface CodeActionsProps {
  code: string;
  labels?: CodeActionLabels;
  wrappable?: boolean;
  copyable?: boolean;
  copyReveal?: { "data-reveal": string; className: string };
}

export function CodeActions({
  code,
  labels = ENGLISH_CODE_ACTIONS,
  wrappable = true,
  copyable = true,
  copyReveal,
  className,
  children,
  ...props
}: Omit<ComponentPropsWithoutRef<"span">, "style"> & CodeActionsProps) {
  const copy = useCopy(code, labels.copy);
  const styled = stylex.props(styles.actions);
  return (
    <span {...props} {...styled} className={cn(styled.className, className)}>
      {children}
      {wrappable && <CodeWrapButton labels={labels} />}
      {copyable && (
        <Tooltip>
          <Button
            onClick={() => void copy()}
            {...copyReveal}
            aria-label={labels.copy}
            variant="ghost"
            isIconOnly
            size="sm"
          >
            <Icon glyph={Copy} />
          </Button>
          <Tooltip.Content>{labels.copy}</Tooltip.Content>
        </Tooltip>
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
      <span {...stylex.props(styles.language)}>{language || "text"}</span>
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
  styles: extra,
  ref,
}: {
  children: string | ReactElement;
  label: string;
  language?: string;
  styles?: stylex.StyleXArray<stylex.StyleXStyles | null | false>;
  ref?: Ref<HTMLDivElement>;
}) {
  const wrapped = useCodeWrap();
  const Source = useCodeSource();
  const selectionContentRef = useRef<Element | null>(null);
  const viewport = useRef<HTMLDivElement>(null);
  const attachViewport = useCallback(
    (node: HTMLDivElement | null) => {
      viewport.current = node;
      if (typeof ref === "function") {
        const cleanup = ref(node);
        if (cleanup)
          return () => {
            viewport.current = null;
            cleanup();
          };
      } else if (ref) {
        ref.current = node;
      }
    },
    [ref],
  );
  useLayoutEffect(() => {
    const body = viewport.current;
    if (wrapped || !body) return;
    return trackHorizontalScroll(body).disconnect;
  }, [children, language, wrapped]);
  return (
    <div
      ref={attachViewport}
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
        type.code,
        wrapped && literalSourceStyles.wrapped,
        extra,
      )}
    >
      {typeof children === "string" ? (
        <Source
          source={children}
          language={language}
          wrapped={wrapped}
          selectionContentRef={selectionContentRef}
          onContentRendered={presentCodeContent}
        />
      ) : (
        children
      )}
    </div>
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
  labels?: CodeActionLabels;
  sourceBodyRef?: Ref<HTMLDivElement>;
}) {
  return (
    <CodeFrame bounded data-slot="code-block" data-focus-unit="">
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
