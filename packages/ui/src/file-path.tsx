import * as stylex from "@stylexjs/stylex";
import { clsx } from "clsx";
import { Fragment, useRef, type Ref } from "react";
import { splitPath } from "./file-name";
import { useSharedRef } from "./shared-ref";
import { color, font, type, weight } from "./tokens.stylex";
import { Tooltip, useClampedText } from "./tooltip";
import { vocab } from "./vocabulary";

const styles = stylex.create({
  root: { display: "flex", minWidth: 0, alignItems: "baseline" },
  wrapped: { minWidth: 0, whiteSpace: "pre-wrap", overflowWrap: "anywhere" },
  code: {
    fontFamily: font.mono,
    fontVariantLigatures: "none",
    fontWeight: weight.regular,
  },
  muted: { color: `var(--path-folder, ${color.muted})` },
  folder: {
    minWidth: "min(1em, 20%)",
    maxWidth: "max-content",
    flex: 1,
    textAlign: "left",
  },
  slash: { flexShrink: 0 },
  name: { minWidth: 0, flexShrink: 1 },
});

export function pathClips(element: Element) {
  return [...element.querySelectorAll("[data-file-path-part]")].some(
    (part) => part.scrollWidth > part.clientWidth,
  );
}

export function useClippedPath(path: string | undefined) {
  const pathRef = useRef<HTMLSpanElement>(null);
  const clipped = useClampedText(pathRef, path, undefined, pathClips);
  return { pathRef, expandedPath: clipped ? path : undefined };
}

export interface FilePathProps {
  path: string;
  variant?: "compact" | "inspect" | "wrap" | "code";
  ref?: Ref<HTMLSpanElement>;
  className?: string;
}

export function pathText(path: string) {
  return path.split(/(?<=[/\\])/).map((part, index) => (
    <Fragment key={index}>
      {part}
      {part.endsWith("/") || part.endsWith("\\") ? <wbr /> : null}
    </Fragment>
  ));
}

function WrappedPath({ path, variant, ref, className }: FilePathProps) {
  const cut = path.lastIndexOf("/") + 1;
  return (
    <span
      ref={ref}
      dir="ltr"
      className={clsx(
        stylex.props(
          styles.wrapped,
          variant === "code" && [type.uiSm, styles.code, styles.muted],
        ).className,
        className,
      )}
    >
      {cut > 0 && (
        <span {...stylex.props(styles.muted)}>
          {pathText(path.slice(0, cut))}
        </span>
      )}
      {pathText(path.slice(cut))}
    </span>
  );
}

function CompactPath({ path }: { path: string }) {
  const { folder, name } = splitPath(path);
  return (
    <>
      {folder && (
        <span
          dir="rtl"
          data-file-path-part=""
          {...stylex.props(styles.folder, styles.muted, vocab.truncate)}
        >
          <bdi dir="ltr">{folder}</bdi>
        </span>
      )}
      {path.includes("/") && (
        <span {...stylex.props(styles.slash, styles.muted)}>/</span>
      )}
      <bdi
        dir="ltr"
        data-file-path-part=""
        {...stylex.props(styles.name, vocab.truncate)}
      >
        {name}
      </bdi>
    </>
  );
}

function InspectablePath({ path, ref, className }: FilePathProps) {
  const { pathRef, expandedPath } = useClippedPath(path);
  const clipped = expandedPath !== undefined;
  return (
    <Tooltip disabled={!clipped}>
      <span
        dir="ltr"
        ref={useSharedRef(pathRef, ref)}
        role={clipped ? "group" : undefined}
        aria-label={expandedPath}
        tabIndex={clipped ? 0 : undefined}
        className={className}
      >
        <CompactPath path={path} />
      </span>
      <Tooltip.Content placement="bottom start">
        <WrappedPath path={path} />
      </Tooltip.Content>
    </Tooltip>
  );
}

export function FilePath(props: FilePathProps) {
  const { path, variant, ref } = props;
  if (variant === "wrap" || variant === "code") {
    return <WrappedPath {...props} />;
  }
  const className = clsx(stylex.props(styles.root).className, props.className);
  if (variant === "inspect") {
    return <InspectablePath path={path} ref={ref} className={className} />;
  }
  return (
    <span dir="ltr" ref={ref} className={className}>
      <CompactPath path={path} />
    </span>
  );
}
