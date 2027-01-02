import * as stylex from "@stylexjs/stylex";
import { clsx } from "clsx";
import { useId } from "react";
import { Image } from "@flame/icons/react";
import { Icon } from "./font-scale";
import { color, radius, space, surface, type } from "../tokens.stylex";

const styles = stylex.create({
  frame: {
    display: "inline-flex",
    alignItems: "center",
    gap: space.s2,
    minWidth: 0,
    maxWidth: "100%",
    paddingInline: space.s3,
    paddingBlock: space.s2,
    borderRadius: radius.card,
    backgroundColor: surface.surfaceTertiary,
    color: color.foregroundSoft,
    verticalAlign: "top",
  },
  // A name alone sits among the words around it.
  named: {
    paddingInline: space.s2,
    paddingBlock: space.s1,
    verticalAlign: "middle",
  },
  copy: {
    display: "grid",
    gap: space.s0_5,
    minWidth: 0,
    overflowWrap: "anywhere",
  },
  detail: { color: color.muted },
  link: {
    color: {
      default: color.foregroundSoft,
      ":hover": { default: null, "@media (hover: hover)": color.foreground },
    },
    textDecorationLine: "none",
  },
});

/** Stands where an image is not shown. */
export function ImageNotice({
  label,
  detail,
  title,
  href,
  className,
}: {
  label?: string;
  detail?: string;
  title?: string;
  /** Where the image can be seen. */
  href?: string;
  className?: string;
}) {
  const labelId = useId();
  const detailId = useId();
  const copy = (
    <>
      <Icon glyph={Image} size="md" aria-hidden />
      <span {...stylex.props(styles.copy)}>
        {label && <span id={labelId}>{label}</span>}
        {label && detail && " "}
        {detail && (
          <span id={detailId} {...stylex.props(styles.detail, type.uiSm)}>
            {detail}
          </span>
        )}
      </span>
    </>
  );
  if (href) {
    return (
      <a
        href={href}
        target="_blank"
        rel="noopener noreferrer"
        title={title ?? href}
        className={clsx(
          stylex.props(styles.frame, styles.link, !detail && styles.named)
            .className,
          className,
        )}
      >
        {copy}
      </a>
    );
  }
  return (
    <span
      role="img"
      aria-labelledby={label ? labelId : detailId}
      aria-describedby={label && detail ? detailId : undefined}
      title={title}
      className={clsx(
        stylex.props(styles.frame, !detail && styles.named).className,
        className,
      )}
    >
      {copy}
    </span>
  );
}
