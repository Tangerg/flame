import * as stylex from "@stylexjs/stylex";
import { clsx } from "clsx";
import type { ComponentPropsWithRef } from "react";
import { Icon, type IconGlyph } from "../basic/font-scale";
import { color, space, surface, type, weight } from "../tokens.stylex";

const styles = stylex.create({
  surface: { position: "relative", minWidth: 0 },
  cue: {
    position: "absolute",
    inset: 0,
    zIndex: 1,
    display: "flex",
    alignItems: "center",
    justifyContent: "center",
    gap: space.s2,
    paddingInline: space.s4,
    borderRadius: "inherit",
    backgroundColor: surface.default,
    color: color.accentSoftForeground,
    pointerEvents: "none",
  },
  refused: { color: color.warningSoftForeground },
  label: {
    color: color.foreground,
    fontWeight: weight.medium,
    overflowWrap: "anywhere",
  },
});

export interface FileDropCue {
  label: string;
  icon: IconGlyph;
  refused?: boolean;
}

export interface FileDropProps extends ComponentPropsWithRef<"div"> {
  drop?: FileDropCue;
}

export function FileDrop({
  drop,
  children,
  className,
  ...props
}: FileDropProps) {
  return (
    <div
      data-slot="file-drop"
      {...props}
      className={clsx(stylex.props(styles.surface).className, className)}
    >
      {drop && (
        <div
          data-slot="file-drop-cue"
          role="status"
          {...stylex.props(styles.cue, drop.refused && styles.refused)}
        >
          <Icon glyph={drop.icon} size="lg" />
          <span {...stylex.props(styles.label, type.uiMd)}>{drop.label}</span>
        </div>
      )}
      {children}
    </div>
  );
}
